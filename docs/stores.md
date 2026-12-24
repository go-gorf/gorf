# Choosing a store

A ViewSet, the admin and the users app keep their data in a
`gorf.Repository[T]`, and gorf comes with two: `gormi` for a SQL database
and `dynamo` for Amazon DynamoDB. A project picks one, or uses both for
different models.

| | `gormi` | `dynamo` |
| --- | --- | --- |
| Kept in | SQLite, PostgreSQL, MySQL and whatever else [GORM](https://gorm.io) has a driver for | A DynamoDB table for each model |
| A model embeds | `gormi.Model`: a number for its id | `dynamo.Model`: text for its id |
| Pages | By number, with a count | By cursor, with no count |
| Search | Yes | Yes, worked out from a scan |
| Filters | Yes | Yes, worked out from a scan |
| Sorting | By any field | No |
| Unique fields | GORM's `uniqueIndex` | `gorf:"unique"` |
| Tables | Made and updated when the program starts | Made with your infrastructure |

`gorf startproject shop` writes a project on GORM and SQLite, and
`gorf startproject shop --store dynamodb` one on DynamoDB.

Neither store is a wall around its database. For a query the repository
does not do, GORM and DynamoDB's SDK are there to use directly, on the
same data: see [taking control](control.md).

## GORM

```go
db, err := gorm.Open(sqlite.Open("app.sqlite"), &gorm.Config{})

type Todo struct {
	gormi.Model
	Title string `json:"title" binding:"required"`
}

todos := gormi.MustRepository[Todo](db)
```

## DynamoDB

```go
cfg, err := config.LoadDefaultConfig(ctx)
client := dynamodb.NewFromConfig(cfg)

type Todo struct {
	dynamo.Model
	Title string `json:"title" binding:"required"`
	Slug  string `json:"slug" gorf:"unique"`
}

todos := dynamo.MustRepository[Todo](client, "todos")
```

Each model has a table of its own, with one key: a string named `pk`. Make
it where the rest of your infrastructure is made (CDK, Terraform,
CloudFormation). For [DynamoDB Local](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/DynamoDBLocal.html)
and for trying things out, `dynamo.CreateTable(ctx, client, "todos")`
makes one.

What to know about it:

- **Ids.** A new object's id is 32 characters that start with the time,
  so ids made later sort later. A model whose `ID` is a whole number, as
  one written for GORM has, gets the next number instead, counted in the
  table.
- **Unique fields.** A field tagged `gorf:"unique"` is held to one object:
  a second with the same value is refused as a 400 that names the field.
  It is done with a row of its own for each value, written in the same
  transaction as the object.
- **Lists.** A list is a scan of the table. Filters and search are applied
  to what the scan reads, so they read the whole table: fine for a small
  or middling one, and a reason to keep the list of a large one plain.
- **No sorting.** A ViewSet with `Ordering` or `OrderFields` over a table
  stops the program at its start, as a misnamed field does.

### Pages by cursor

A list from a store that does not count has no `count` and takes no
`page`. Its `next` holds a `cursor`:

```json
{
  "next": "/api/todos?cursor=MDFhMmE4M2Iz&page_size=20",
  "previous": null,
  "results": []
}
```

Follow `next` until it is `null`. The OpenAPI document, the
[browsable API](browse.md) and the [admin](admin.md) all follow the store:
the admin shows no count and no sortable columns for such a model, and
pages forward.

### Tests

`dynamo.NewMemory()` is a stand-in that keeps its tables in memory, so a
project's tests need no DynamoDB:

```go
todos := dynamo.MustRepository[Todo](dynamo.NewMemory(), "todos")
```

## Users in either

[The users app](auth.md) keeps its users and groups with GORM when given a
database, and anywhere else when given two repositories:

```go
users, err := local.New(db, tokens) // GORM

users, err := local.NewWith(local.Stores{ // DynamoDB
	Users:  dynamo.MustRepository[local.User](client, "users"),
	Groups: dynamo.MustRepository[local.Group](client, "groups"),
}, tokens)
```

## A store of your own

Implement the five methods of `gorf.Repository[T]`, returning
`gorf.ErrNotFound` when there is no object with that id:

```go
type Repository[T any] interface {
	List(ctx context.Context, query Query) (Listing[T], error)
	Get(ctx context.Context, id string) (*T, error)
	Create(ctx context.Context, obj *T) error
	Update(ctx context.Context, id string, obj *T) error
	Delete(ctx context.Context, id string) error
}
```

A `Listing` is the objects, their `Total` (or -1 from a store that does
not count) and, from one that pages by cursor, where the `Next` page
starts.

A store that cannot do everything a SQL database can says so, and gorf
then asks it for no more:

```go
func (r *MyRepository[T]) Abilities() gorf.Abilities {
	return gorf.Abilities{Numbered: false, Search: true, Order: false}
}
```

| `gorf.Abilities` | |
| --- | --- |
| `Numbered` | Counts what a query matches and starts a page anywhere (`Query.Offset`). Without it, pages go by cursor (`Query.After`) |
| `Search` | Looks for text in fields |
| `Order` | Sorts by a field |
