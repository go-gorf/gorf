package gorf

import "context"

// Repository stores the objects of one model. A ViewSet needs nothing else
// from a database, so any store can be put behind it; package gormi has
// one for GORM.
//
// Get, Update and Delete return ErrNotFound when there is no object with
// that id.
type Repository[T any] interface {
	// List returns the objects the query asks for, and how many there are
	// before its Limit and Offset are applied.
	List(ctx context.Context, query Query) (items []T, total int64, err error)
	Get(ctx context.Context, id string) (*T, error)
	// Create stores obj and fills in what the store decides, such as its id.
	Create(ctx context.Context, obj *T) error
	// Update replaces the object with that id by obj, and leaves obj as
	// it is now stored.
	Update(ctx context.Context, id string, obj *T) error
	Delete(ctx context.Context, id string) error
}

// Query is what a list request asks for. Fields are named as in the Go
// struct; the ViewSet has already checked them against what it allows.
type Query struct {
	// Limit is the most objects to return; zero means no limit.
	Limit  int
	Offset int
	// Filters must all hold.
	Filters []Filter
	// Search, if not empty, must be found in one of SearchFields.
	Search       string
	SearchFields []string
	Order        []Order
}

// Filter keeps the objects whose Field equals Value.
type Filter struct {
	Field string
	Value any
}

// Order sorts by one field.
type Order struct {
	Field string
	Desc  bool
}
