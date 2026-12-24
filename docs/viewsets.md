# ViewSets

A `ViewSet[T]` serves the model `T` as a REST resource. Registered at
`/todos` it serves:

| Request | Does | Action |
| --- | --- | --- |
| `GET /todos` | A page of the list | `gorf.ActionList` |
| `POST /todos` | Create | `gorf.ActionCreate` |
| `GET /todos/:id` | Retrieve | `gorf.ActionRetrieve` |
| `PUT /todos/:id` | Replace every field a client may set | `gorf.ActionUpdate` |
| `PATCH /todos/:id` | Change only the fields that are sent | `gorf.ActionUpdate` |
| `DELETE /todos/:id` | Delete | `gorf.ActionDelete` |

```go
--8<-- "examples/todo/todos/app.go:38:46"
```

Fields are always named by their JSON names. A name the model does not
have is a mistake `Register` panics on, at startup, as Gin does for a route
registered twice.

## The model's tags

| Tag | Meaning |
| --- | --- |
| `json:"title"` | The field's name for clients; `json:"-"` hides it |
| `binding:"required,max=200"` | Validation, checked on create and on every update |
| `gorf:"readonly"` | Clients see the field and never set it |

Whatever a client sends for a read-only field is dropped, on create and on
update. Validation failures are a 400 that names each field:

```json
{"status": 400, "message": "validation failed", "fields": {"title": "is required"}}
```

## Lists

A list is a page:

```json
{
  "count": 42,
  "next": "/api/todos?page=3",
  "previous": "/api/todos?page=1",
  "results": []
}
```

| Parameter | Setting | Meaning |
| --- | --- | --- |
| `page` | | The page, from 1 |
| `page_size` | `PageSize`, `MaxPageSize` | How many results; 20 unless set, 100 at most unless set |
| a field's name | `FilterFields` | Keep the results where the field equals the value: `?done=true` |
| `search` | `SearchFields` | Keep the results that hold the text in one of the fields |
| `ordering` | `OrderFields`, `Ordering` | Sort: `?ordering=-priority,title` |

A filter's value is read as the field's own type, so `?done=maybe` is a
400. Ordering by a field that is not in `OrderFields` is a 400 too.

## Fewer actions

```go
&gorf.ViewSet[Country]{
	Repo:    countries,
	Actions: []gorf.Action{gorf.ActionList, gorf.ActionRetrieve},
}
```

The routes that are left out are not registered and not in the OpenAPI
document.

## Repositories

A ViewSet keeps its data in a `Repository`:

```go
type Repository[T any] interface {
	List(ctx context.Context, query Query) (items []T, total int64, err error)
	Get(ctx context.Context, id string) (*T, error)
	Create(ctx context.Context, obj *T) error
	Update(ctx context.Context, id string, obj *T) error
	Delete(ctx context.Context, id string) error
}
```

`gormi.NewRepository[T](db)` is one for GORM, and so for SQLite, PostgreSQL,
MySQL and the other databases GORM has drivers for. For another store,
implement the five methods, returning `gorf.ErrNotFound` when there is no
object with that id.

A repository is also the place to change what a resource does. Wrap one to
scope a list to its owner, or to send an email when something is created:

```go
type announcing struct {
	gorf.Repository[Post]
}

func (r announcing) Create(ctx context.Context, post *Post) error {
	if err := r.Repository.Create(ctx, post); err != nil {
		return err
	}
	return announce(ctx, post)
}
```

## OpenAPI

Every ViewSet registered through a project's router is described in
`/openapi.json`, with its model's schema, its read-only and required
fields, and the list's parameters. `/docs` shows the document with Swagger
UI, which is loaded from unpkg.com.
