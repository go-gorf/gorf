// Package dynamo stores gorf models in Amazon DynamoDB.
//
// Each model has a table of its own, with one key: a string named "pk".
// The table is made by whatever makes the project's infrastructure;
// CreateTable makes one for DynamoDB Local.
//
//	client := dynamodb.NewFromConfig(cfg)
//	todos := dynamo.MustRepository[Todo](client, "todos")
//	(&gorf.ViewSet[Todo]{Repo: todos}).Register(r, "/todos")
//
// A model embeds Model, or has a field named ID of its own: a string, which
// is given a random value, or a whole number, which is counted up.
//
// DynamoDB is not a SQL database, and the repository says so (Abilities):
// a list is paged by cursor and has no count, and it cannot be sorted.
// Filters and search are worked out here from a scan of the table, which
// reads all of it: fine for the small and the middling, and a reason to
// keep a large table's list plain.
package dynamo

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/go-gorf/gorf"
)

// Model is a base for models kept in DynamoDB, as gormi.Model is for GORM:
// an id the store makes up, and when the object was made and changed.
type Model struct {
	ID        string    `json:"id" gorf:"readonly"`
	CreatedAt time.Time `json:"created_at" gorf:"readonly"`
	UpdatedAt time.Time `json:"updated_at" gorf:"readonly"`
}

// Client is what the repository needs of DynamoDB. A *dynamodb.Client is
// one, and so is Memory, for tests.
type Client interface {
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	Scan(ctx context.Context, in *dynamodb.ScanInput, opts ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error)
	UpdateItem(ctx context.Context, in *dynamodb.UpdateItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
	TransactWriteItems(ctx context.Context, in *dynamodb.TransactWriteItemsInput, opts ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

// What the repository writes beside the objects. Their keys start with a
// character no id has.
const (
	keyName     = "pk"
	internal    = "#"
	counterKey  = internal + "next"
	uniqueKey   = internal + "unique" + internal
	counterAttr = "n"

	// The only expressions the repository sends, which is what lets
	// Memory stand in for DynamoDB.
	ifAbsent    = "attribute_not_exists(pk)"
	ifPresent   = "attribute_exists(pk)"
	countUpExpr = "ADD n :one"
)

// Repository is a gorf.Repository kept in a DynamoDB table.
type Repository[T any] struct {
	client Client
	table  string
	model  string
	key    reflect.StructField
	// created and updated are the model's fields for those times, if it
	// has them.
	created, updated []int
	unique           []reflect.StructField
}

var (
	_ gorf.Repository[Model] = (*Repository[Model])(nil)
	_ gorf.Able              = (*Repository[Model])(nil)
)

// NewRepository returns a repository of T in the table. T needs an ID.
func NewRepository[T any](client Client, table string) (*Repository[T], error) {
	t := reflect.TypeFor[T]()
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("dynamo: %s is not a struct", t)
	}
	r := &Repository[T]{client: client, table: table, model: t.Name()}
	found := false
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		switch {
		case f.Name == "ID":
			r.key, found = f, true
		case f.Name == "CreatedAt" && f.Type == reflect.TypeFor[time.Time]():
			r.created = f.Index
		case f.Name == "UpdatedAt" && f.Type == reflect.TypeFor[time.Time]():
			r.updated = f.Index
		}
		if hasOption(f.Tag.Get("gorf"), "unique") {
			r.unique = append(r.unique, f)
		}
	}
	if !found {
		return nil, fmt.Errorf("dynamo: %s needs a field named ID; embed dynamo.Model", r.model)
	}
	if !isText(r.key.Type) && !isWhole(r.key.Type) {
		return nil, fmt.Errorf("dynamo: the ID of %s must be a string or a whole number", r.model)
	}
	return r, nil
}

// MustRepository is NewRepository for program start: it panics on a model
// that cannot be stored.
func MustRepository[T any](client Client, table string) *Repository[T] {
	repo, err := NewRepository[T](client, table)
	if err != nil {
		panic(err)
	}
	return repo
}

// Client returns the DynamoDB client the repository uses, and Table the
// name of its table, for what the repository does not do itself. Client
// is the few calls the repository needs; for the rest of the SDK, a Query
// on an index say, keep the *dynamodb.Client the repository was made
// with and use it beside this one.
func (r *Repository[T]) Client() Client { return r.client }

// Table returns the name of the repository's table.
func (r *Repository[T]) Table() string { return r.table }

// Key returns the key of the object with that id, as the SDK takes it in
// a GetItem, an UpdateItem or a ConditionCheck.
func (r *Repository[T]) Key(id string) map[string]types.AttributeValue { return keyOf(id) }

// Item returns an object as the table keeps it, key included, for a
// write of your own.
func (r *Repository[T]) Item(obj *T) (map[string]types.AttributeValue, error) { return r.item(obj) }

// Objects turns items the SDK returned, from a Query or a Scan of your
// own, into the model's objects. The rows the repository keeps for
// itself, its counter and its unique values, are left out.
func (r *Repository[T]) Objects(items []map[string]types.AttributeValue) ([]T, error) {
	objects := make([]T, 0, len(items))
	for _, item := range items {
		if pk, _ := item[keyName].(*types.AttributeValueMemberS); pk != nil && !usable(pk.Value) {
			continue
		}
		obj, err := r.object(item)
		if err != nil {
			return nil, err
		}
		objects = append(objects, *obj)
	}
	return objects, nil
}

// Abilities implements gorf.Able.
func (r *Repository[T]) Abilities() gorf.Abilities {
	return gorf.Abilities{Search: true}
}

func isText(t reflect.Type) bool { return t.Kind() == reflect.String }

func isWhole(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

func hasOption(tag, option string) bool {
	for _, part := range strings.Split(tag, ",") {
		if strings.TrimSpace(part) == option {
			return true
		}
	}
	return false
}

// keyOf is the table key of the object with that id.
func keyOf(pk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{keyName: &types.AttributeValueMemberS{Value: pk}}
}

// usable reports whether id can be an object's: the keys the repository
// keeps for itself are nobody's id.
func usable(id string) bool { return id != "" && !strings.HasPrefix(id, internal) }

// idOf reads the object's id as text; "" when it has none yet.
func (r *Repository[T]) idOf(obj *T) string {
	v := reflect.ValueOf(obj).Elem().FieldByIndex(r.key.Index)
	if v.IsZero() {
		return ""
	}
	return fmt.Sprint(v.Interface())
}

// setID writes id into the object. An id that cannot be this model's
// is not found.
func (r *Repository[T]) setID(obj *T, id string) error {
	v := reflect.ValueOf(obj).Elem().FieldByIndex(r.key.Index)
	switch {
	case isText(r.key.Type):
		v.SetString(id)
	case v.CanInt():
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 || v.OverflowInt(n) {
			return gorf.ErrNotFound
		}
		v.SetInt(n)
	default:
		n, err := strconv.ParseUint(id, 10, 64)
		if err != nil || n == 0 || v.OverflowUint(n) {
			return gorf.ErrNotFound
		}
		v.SetUint(n)
	}
	return nil
}

// newID makes up the id of a new object: the next number for a model
// whose ID is one, and otherwise text that starts with the time, so that
// ids made later sort later.
func (r *Repository[T]) newID(ctx context.Context) (string, error) {
	if isText(r.key.Type) {
		var b [16]byte
		binary.BigEndian.PutUint64(b[:8], uint64(time.Now().UnixMilli())<<16)
		if _, err := rand.Read(b[6:]); err != nil {
			return "", err
		}
		return hex.EncodeToString(b[:]), nil
	}
	out, err := r.client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 &r.table,
		Key:                       keyOf(counterKey),
		UpdateExpression:          aws.String(countUpExpr),
		ExpressionAttributeValues: map[string]types.AttributeValue{":one": &types.AttributeValueMemberN{Value: "1"}},
		ReturnValues:              types.ReturnValueUpdatedNew,
	})
	if err != nil {
		return "", err
	}
	n, ok := out.Attributes[counterAttr].(*types.AttributeValueMemberN)
	if !ok {
		return "", errors.New("dynamo: the table's counter is not a number")
	}
	return n.Value, nil
}

// item is the object as the table keeps it.
func (r *Repository[T]) item(obj *T) (map[string]types.AttributeValue, error) {
	item, err := attributevalue.MarshalMap(obj)
	if err != nil {
		return nil, fmt.Errorf("dynamo: writing %s: %w", r.model, err)
	}
	item[keyName] = &types.AttributeValueMemberS{Value: r.idOf(obj)}
	return item, nil
}

func (r *Repository[T]) object(item map[string]types.AttributeValue) (*T, error) {
	obj := new(T)
	if err := attributevalue.UnmarshalMap(item, obj); err != nil {
		return nil, fmt.Errorf("dynamo: reading %s: %w", r.model, err)
	}
	return obj, nil
}

// setTime writes a time into one of the model's fields, if it has it.
func setTime[T any](obj *T, index []int, at time.Time) {
	if index != nil {
		reflect.ValueOf(obj).Elem().FieldByIndex(index).Set(reflect.ValueOf(at))
	}
}

// Get implements gorf.Repository.
func (r *Repository[T]) Get(ctx context.Context, id string) (*T, error) {
	if !usable(id) {
		return nil, gorf.ErrNotFound
	}
	out, err := r.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: &r.table, Key: keyOf(id), ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, err
	}
	if len(out.Item) == 0 {
		return nil, gorf.ErrNotFound
	}
	return r.object(out.Item)
}

// Create implements gorf.Repository. The object gets an id unless it
// came with one.
func (r *Repository[T]) Create(ctx context.Context, obj *T) error {
	if r.idOf(obj) == "" {
		id, err := r.newID(ctx)
		if err != nil {
			return err
		}
		if err := r.setID(obj, id); err != nil {
			return err
		}
	}
	if !usable(r.idOf(obj)) {
		return gorf.Invalid(map[string]string{jsonName(r.key): "cannot start with " + internal})
	}
	now := time.Now().UTC()
	setTime(obj, r.created, now)
	setTime(obj, r.updated, now)

	item, err := r.item(obj)
	if err != nil {
		return err
	}
	writes := []types.TransactWriteItem{{Put: &types.Put{
		TableName: &r.table, Item: item, ConditionExpression: aws.String(ifAbsent),
	}}}
	claims := r.claims(obj)
	for _, c := range claims {
		writes = append(writes, r.claim(c, r.idOf(obj)))
	}
	return r.write(ctx, writes, append([]reflect.StructField{r.key}, fieldsOf(claims)...))
}

// Update implements gorf.Repository. Every field is written, except the
// id and the time of creation.
func (r *Repository[T]) Update(ctx context.Context, id string, obj *T) error {
	stored, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := r.setID(obj, id); err != nil {
		return err
	}
	if r.created != nil {
		setTime(obj, r.created, reflect.ValueOf(stored).Elem().FieldByIndex(r.created).Interface().(time.Time))
	}
	setTime(obj, r.updated, time.Now().UTC())

	item, err := r.item(obj)
	if err != nil {
		return err
	}
	writes := []types.TransactWriteItem{{Put: &types.Put{
		TableName: &r.table, Item: item, ConditionExpression: aws.String(ifPresent),
	}}}
	blame := []reflect.StructField{{}}
	// A unique value that changed is let go of and the new one taken.
	had := map[string]string{}
	for _, c := range r.claims(stored) {
		had[c.field.Name] = c.key
	}
	for _, c := range r.claims(obj) {
		if had[c.field.Name] == c.key {
			delete(had, c.field.Name)
			continue
		}
		writes = append(writes, r.claim(c, id))
		blame = append(blame, c.field)
	}
	for _, key := range had {
		writes = append(writes, types.TransactWriteItem{Delete: &types.Delete{TableName: &r.table, Key: keyOf(key)}})
	}
	return r.write(ctx, writes, blame)
}

// Delete implements gorf.Repository.
func (r *Repository[T]) Delete(ctx context.Context, id string) error {
	stored, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	writes := []types.TransactWriteItem{{Delete: &types.Delete{
		TableName: &r.table, Key: keyOf(id), ConditionExpression: aws.String(ifPresent),
	}}}
	for _, c := range r.claims(stored) {
		writes = append(writes, types.TransactWriteItem{Delete: &types.Delete{TableName: &r.table, Key: keyOf(c.key)}})
	}
	return r.write(ctx, writes, []reflect.StructField{{}})
}

// claimed is a unique field's value in one object, and the key of the
// row that holds it for that object: nobody else can write that row.
type claimed struct {
	field reflect.StructField
	key   string
}

// claims lists the unique values the object has. An empty one is not a
// value: any number of users may have no subject.
func (r *Repository[T]) claims(obj *T) []claimed {
	var out []claimed
	for _, f := range r.unique {
		v := reflect.ValueOf(obj).Elem().FieldByIndex(f.Index)
		for v.Kind() == reflect.Pointer && !v.IsNil() {
			v = v.Elem()
		}
		if v.IsZero() {
			continue
		}
		out = append(out, claimed{field: f, key: uniqueKey + f.Name + internal + fmt.Sprint(v.Interface())})
	}
	return out
}

func fieldsOf(claims []claimed) []reflect.StructField {
	out := make([]reflect.StructField, len(claims))
	for i, c := range claims {
		out[i] = c.field
	}
	return out
}

func (r *Repository[T]) claim(c claimed, id string) types.TransactWriteItem {
	item := keyOf(c.key)
	item["id"] = &types.AttributeValueMemberS{Value: id}
	return types.TransactWriteItem{Put: &types.Put{TableName: &r.table, Item: item, ConditionExpression: aws.String(ifAbsent)}}
}

// write does the writes together or not at all. blame[i] is the field a
// refusal of write i is about; the first write is the object itself.
func (r *Repository[T]) write(ctx context.Context, writes []types.TransactWriteItem, blame []reflect.StructField) error {
	_, err := r.client.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: writes})
	var cancelled *types.TransactionCanceledException
	if !errors.As(err, &cancelled) {
		return err
	}
	for i, reason := range cancelled.CancellationReasons {
		if aws.ToString(reason.Code) != "ConditionalCheckFailed" || i >= len(blame) {
			continue
		}
		if i == 0 {
			if writes[0].Put != nil && aws.ToString(writes[0].Put.ConditionExpression) == ifAbsent {
				return gorf.Invalid(map[string]string{jsonName(r.key): "is already taken"})
			}
			return gorf.ErrNotFound
		}
		return gorf.Invalid(map[string]string{jsonName(blame[i]): "is already taken"})
	}
	return err
}

// jsonName is the name clients know a field by.
func jsonName(f reflect.StructField) string {
	if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
		return name
	}
	return f.Name
}

// List implements gorf.Repository. It pages by cursor: a query's After is
// the Next of the listing before it.
func (r *Repository[T]) List(ctx context.Context, q gorf.Query) (gorf.Listing[T], error) {
	out := gorf.Listing[T]{Total: -1}
	if len(q.Order) > 0 {
		return out, errors.New("dynamo: a table cannot be sorted")
	}
	keep, err := r.matcher(q)
	if err != nil {
		return out, err
	}
	in := &dynamodb.ScanInput{TableName: &r.table, ConsistentRead: aws.Bool(true)}
	if q.After != "" {
		after, err := base64.RawURLEncoding.DecodeString(q.After)
		if err != nil || !usable(string(after)) {
			return out, gorf.Invalid(map[string]string{"cursor": "is not a cursor of this list"})
		}
		in.ExclusiveStartKey = keyOf(string(after))
	}
	for {
		if q.Limit > 0 {
			// A little more than is wanted: rows are skipped, and one
			// more tells whether there is a next page.
			in.Limit = aws.Int32(int32(min((q.Limit-len(out.Items))*4+8, 1000)))
		}
		page, err := r.client.Scan(ctx, in)
		if err != nil {
			return out, err
		}
		for i, item := range page.Items {
			pk, _ := item[keyName].(*types.AttributeValueMemberS)
			if pk == nil || !usable(pk.Value) {
				continue
			}
			obj, err := r.object(item)
			if err != nil {
				return out, err
			}
			if !keep(obj) {
				continue
			}
			out.Items = append(out.Items, *obj)
			if q.Limit > 0 && len(out.Items) == q.Limit {
				if i < len(page.Items)-1 || len(page.LastEvaluatedKey) > 0 {
					out.Next = base64.RawURLEncoding.EncodeToString([]byte(pk.Value))
				}
				return out, nil
			}
		}
		if len(page.LastEvaluatedKey) == 0 {
			return out, nil
		}
		in.ExclusiveStartKey = page.LastEvaluatedKey
	}
}

// matcher returns the test an object must pass to be in the list.
func (r *Repository[T]) matcher(q gorf.Query) (func(*T) bool, error) {
	t := reflect.TypeFor[T]()
	index := func(name string) ([]int, error) {
		f, ok := t.FieldByName(name)
		if !ok {
			return nil, fmt.Errorf("dynamo: %s has no field %q", r.model, name)
		}
		return f.Index, nil
	}
	type filter struct {
		index []int
		want  string
	}
	var filters []filter
	for _, f := range q.Filters {
		at, err := index(f.Field)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter{at, text(reflect.ValueOf(f.Value))})
	}
	var searched [][]int
	needle := strings.ToLower(q.Search)
	if needle != "" {
		for _, name := range q.SearchFields {
			at, err := index(name)
			if err != nil {
				return nil, err
			}
			searched = append(searched, at)
		}
	}
	return func(obj *T) bool {
		v := reflect.ValueOf(obj).Elem()
		for _, f := range filters {
			if text(v.FieldByIndex(f.index)) != f.want {
				return false
			}
		}
		if len(searched) == 0 {
			return true
		}
		for _, at := range searched {
			if strings.Contains(strings.ToLower(text(v.FieldByIndex(at))), needle) {
				return true
			}
		}
		return false
	}, nil
}

// text is a value as it is compared: what it points to, written out.
func text(v reflect.Value) string {
	for v.IsValid() && v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	if !v.IsValid() {
		return ""
	}
	if at, ok := v.Interface().(time.Time); ok {
		return at.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprint(v.Interface())
}
