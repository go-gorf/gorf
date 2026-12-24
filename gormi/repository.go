// Package gormi stores gorf models with GORM, in any database GORM has a
// driver for.
package gormi

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/go-gorf/gorf"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// Model is a base for models, like gorm.Model with JSON names and with its
// fields read-only to clients. Embed it:
//
//	type Todo struct {
//		gormi.Model
//		Title string `json:"title" binding:"required"`
//	}
type Model struct {
	ID        uint      `json:"id" gorm:"primarykey" gorf:"readonly"`
	CreatedAt time.Time `json:"created_at" gorf:"readonly"`
	UpdatedAt time.Time `json:"updated_at" gorf:"readonly"`
}

// Repository is a gorf.Repository kept in a GORM database.
type Repository[T any] struct {
	db     *gorm.DB
	schema *schema.Schema
	key    *schema.Field
	// kept are the columns an update leaves alone: the key and the time
	// of creation.
	kept []string
	// scopes shape every query that reads or picks objects; see With.
	scopes []func(*gorm.DB) *gorm.DB
}

var _ gorf.Repository[Model] = (*Repository[Model])(nil)

// NewRepository returns a repository of T in db. T needs one primary key.
func NewRepository[T any](db *gorm.DB) (*Repository[T], error) {
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(new(T)); err != nil {
		return nil, fmt.Errorf("gormi: reading the model: %w", err)
	}
	key := stmt.Schema.PrioritizedPrimaryField
	if key == nil {
		return nil, fmt.Errorf("gormi: %s needs exactly one primary key", stmt.Schema.Name)
	}
	kept := []string{key.DBName}
	for _, f := range stmt.Schema.Fields {
		if f.AutoCreateTime != 0 && f.DBName != "" {
			kept = append(kept, f.DBName)
		}
	}
	return &Repository[T]{db: db, schema: stmt.Schema, key: key, kept: kept}, nil
}

// MustRepository is NewRepository for program start: it panics on a model
// that cannot be stored.
func MustRepository[T any](db *gorm.DB) *Repository[T] {
	repo, err := NewRepository[T](db)
	if err != nil {
		panic(err)
	}
	return repo
}

// DB returns the GORM database the repository keeps its objects in, for
// whatever the repository does not do itself: a join, a report, a
// transaction, raw SQL. It is set to the model and carries the
// repository's scopes, so it starts where the repository's own queries do.
// For work on several models at once, start from the *gorm.DB the
// repository was made with, which is set to none.
//
//	var late []Todo
//	err := todos.DB(ctx).Where("due < ?", time.Now()).Order("due").Find(&late).Error
func (r *Repository[T]) DB(ctx context.Context) *gorm.DB {
	return r.query(ctx).Model(new(T))
}

// With returns a repository whose queries are shaped by GORM scopes: the
// lists it returns and the objects it gets, updates and deletes are those
// the scopes leave. Anything GORM can add to a query fits, a Where, a
// Joins, a Preload, so a ViewSet and the admin work over a query of your
// own. Create is not affected.
//
//	open := todos.With(func(db *gorm.DB) *gorm.DB {
//		return db.Where("done = ?", false).Preload("Tags")
//	})
//
// A scope is the same for every request; to narrow by who is asking, use
// a ViewSet's Scope. The repository it is called on is left as it was.
func (r *Repository[T]) With(scopes ...func(*gorm.DB) *gorm.DB) *Repository[T] {
	shaped := *r
	shaped.scopes = append(append([]func(*gorm.DB) *gorm.DB(nil), r.scopes...), scopes...)
	return &shaped
}

// query starts a query of the repository's own.
func (r *Repository[T]) query(ctx context.Context) *gorm.DB {
	tx := r.db.WithContext(ctx)
	if len(r.scopes) > 0 {
		tx = tx.Scopes(r.scopes...)
	}
	return tx
}

// column returns the database column of a struct field, quoted by GORM
// when it is used, and named with its table, so that it is still the
// model's own column in a query that joins others.
func (r *Repository[T]) column(field string) (clause.Column, error) {
	f := r.schema.LookUpField(field)
	if f == nil || f.DBName == "" {
		return clause.Column{}, fmt.Errorf("gormi: %s has no column for %q", r.schema.Name, field)
	}
	return clause.Column{Table: clause.CurrentTable, Name: f.DBName}, nil
}

// byID is the condition that picks the object with that id. An id that
// cannot be a key of this model matches nothing.
func (r *Repository[T]) byID(id string) (clause.Expression, error) {
	var value any = id
	switch r.key.FieldType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return nil, gorf.ErrNotFound
		}
		value = n
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(id, 10, 64)
		if err != nil {
			return nil, gorf.ErrNotFound
		}
		value = n
	}
	return clause.Eq{Column: clause.Column{Table: clause.CurrentTable, Name: r.key.DBName}, Value: value}, nil
}

// List implements gorf.Repository.
func (r *Repository[T]) List(ctx context.Context, q gorf.Query) (gorf.Listing[T], error) {
	var none gorf.Listing[T]
	tx := r.query(ctx).Model(new(T))
	for _, f := range q.Filters {
		col, err := r.column(f.Field)
		if err != nil {
			return none, err
		}
		tx = tx.Where(clause.Eq{Column: col, Value: f.Value})
	}
	if q.Search != "" && len(q.SearchFields) > 0 {
		pattern := "%" + likeEscaper.Replace(q.Search) + "%"
		var found []clause.Expression
		for _, field := range q.SearchFields {
			col, err := r.column(field)
			if err != nil {
				return none, err
			}
			found = append(found, clause.Expr{SQL: "? LIKE ? ESCAPE '\\'", Vars: []any{col, pattern}})
		}
		tx = tx.Where(clause.Or(found...))
	}
	tx = tx.Session(&gorm.Session{})

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return none, err
	}

	order := q.Order
	if len(order) == 0 {
		order = []gorf.Order{{Field: r.key.Name}}
	}
	for _, o := range order {
		col, err := r.column(o.Field)
		if err != nil {
			return none, err
		}
		tx = tx.Order(clause.OrderByColumn{Column: col, Desc: o.Desc})
	}
	if q.Limit > 0 {
		tx = tx.Limit(q.Limit)
	}
	var items []T
	if err := tx.Offset(q.Offset).Find(&items).Error; err != nil {
		return none, err
	}
	return gorf.Listing[T]{Items: items, Total: total}, nil
}

// likeEscaper makes the characters LIKE gives a meaning to plain text.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Get implements gorf.Repository.
func (r *Repository[T]) Get(ctx context.Context, id string) (*T, error) {
	where, err := r.byID(id)
	if err != nil {
		return nil, err
	}
	obj := new(T)
	err = r.query(ctx).Where(where).Take(obj).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorf.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return obj, nil
}

// Create implements gorf.Repository.
func (r *Repository[T]) Create(ctx context.Context, obj *T) error {
	return r.db.WithContext(ctx).Create(obj).Error
}

// Update implements gorf.Repository. Every column is written, also the
// ones that are now empty, except the key and the time of creation.
func (r *Repository[T]) Update(ctx context.Context, id string, obj *T) error {
	where, err := r.byID(id)
	if err != nil {
		return err
	}
	// Only an object the scopes leave can be changed.
	if _, err := r.Get(ctx, id); err != nil {
		return err
	}
	res := r.db.WithContext(ctx).Model(new(T)).Where(where).Select("*").Omit(r.kept...).Updates(obj)
	if res.Error != nil {
		return res.Error
	}
	stored, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	*obj = *stored
	return nil
}

// Delete implements gorf.Repository.
func (r *Repository[T]) Delete(ctx context.Context, id string) error {
	where, err := r.byID(id)
	if err != nil {
		return err
	}
	if len(r.scopes) > 0 {
		// Only an object the scopes leave can be deleted.
		if _, err := r.Get(ctx, id); err != nil {
			return err
		}
	}
	res := r.db.WithContext(ctx).Where(where).Delete(new(T))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorf.ErrNotFound
	}
	return nil
}
