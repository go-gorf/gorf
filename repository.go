package gorf

import "context"

// Repository stores the objects of one model. A ViewSet needs nothing else
// from a database, so any store can be put behind it: package gormi has
// one for GORM and package dynamo one for DynamoDB.
//
// Get, Update and Delete return ErrNotFound when there is no object with
// that id.
type Repository[T any] interface {
	// List returns the objects the query asks for.
	List(ctx context.Context, query Query) (Listing[T], error)
	Get(ctx context.Context, id string) (*T, error)
	// Create stores obj and fills in what the store decides, such as its id.
	Create(ctx context.Context, obj *T) error
	// Update replaces the object with that id by obj, and leaves obj as
	// it is now stored.
	Update(ctx context.Context, id string, obj *T) error
	Delete(ctx context.Context, id string) error
}

// Listing is what List found.
type Listing[T any] struct {
	Items []T
	// Total is how many objects the query matches before its Limit and
	// Offset are applied, or -1 from a store that does not count.
	Total int64
	// Next is where the page after this one starts, from a store that
	// pages by cursor: the Query's After for the following request. It is
	// empty at the end.
	Next string
}

// Abilities are what a store can do for a list, beyond returning it.
type Abilities struct {
	// Numbered stores count what a query matches and can start a page
	// anywhere (Query.Offset). The others page by cursor (Query.After).
	Numbered bool
	// Search stores can look for text in fields.
	Search bool
	// Order stores can sort by a field.
	Order bool
}

// Able is a Repository that says what it can do. One that does not is
// taken to do everything, as a SQL database does.
type Able interface {
	Abilities() Abilities
}

// AbilitiesOf says what a repository can do.
func AbilitiesOf[T any](repo Repository[T]) Abilities {
	if able, ok := repo.(Able); ok {
		return able.Abilities()
	}
	return Abilities{Numbered: true, Search: true, Order: true}
}

// Query is what a list request asks for. Fields are named as in the Go
// struct; the ViewSet has already checked them against what it allows.
type Query struct {
	// Limit is the most objects to return; zero means no limit.
	Limit  int
	Offset int
	// After is the Next of the listing before this one, for a store that
	// pages by cursor; empty for the first page.
	After string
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
