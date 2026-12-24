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
--8<-- "examples/todo/todos/app.go:36:45"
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
| `gorf:"text"` | The field holds long text: the admin and the browsable API draw a text area for it |
| `gorf:"unique"` | No two objects share the value, in a store that holds fields unique itself ([DynamoDB](stores.md)); with GORM use its own `uniqueIndex` |

Whatever a client sends for a read-only field is dropped, on create and on
update. Validation failures are a 400 that names each field:

```json
{"status": 400, "message": "validation failed", "fields": {"title": "is required"}}
```

## Serializers

The tags say most of what a Django REST framework serializer class would.
For the rest there is `gorf.Serializer`, which a ViewSet takes when it
needs one:

```go title="todos/serializer.go"
--8<-- "examples/todo/todos/serializer.go:10:"
```

| `gorf.Serializer` | Django REST framework | |
| --- | --- | --- |
| `Fields` | `Meta.fields` | The only fields shown and taken; all unless set |
| `Exclude` | `Meta.exclude` | Fields neither shown nor taken |
| `ReadOnly` | `read_only_fields` | Shown, never taken from a request |
| `WriteOnly` | `write_only=True` | Taken, never shown: a password |
| `Computed` | `SerializerMethodField` | Fields worked out for each object, shown after the model's own |
| `Validate` | `validate()` | Checks the whole object, after each field's own rules |

`Validate` is where a rule about two fields at once goes, and it may fill
fields in: the example gives a new todo to whoever is signed in. It runs
on create and on every update, on the object as it would be stored, so a
`PATCH` of one field is checked against the rest. Return `gorf.Invalid` to
say which fields are wrong; the client gets the same 400 as for a tag.

A reply keeps the model's order of fields, with the computed ones after
them, and the OpenAPI document follows the serializer: excluded fields are
left out, and read-only and write-only ones are marked.

Two things to know. A field the serializer does not take keeps its stored
value through every update, a `PUT` included. And a field that is excluded
or read-only cannot also be `binding:"required"`, since a client has no
way to send it.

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

## Scope

`Permissions` say what a user may do; `Scope` says to which objects, as
`get_queryset` does in Django REST framework. The filters it returns are
added to every list, and an object that does not pass them is not found,
whether it is read, changed or deleted:

```go
&gorf.ViewSet[List]{
	Repo:        lists,
	Permissions: []gorf.Permission{gorf.IsAuthenticated},
	Scope: func(c *gin.Context) ([]gorf.Filter, error) {
		user, _ := gorf.CurrentUser(c)
		return []gorf.Filter{{Field: "owner", Value: user.ID()}}, nil
	},
}
```

Fields are named by their JSON names. A request it returns no filters for
sees everything, which is how staff are let through; an error it returns
is the answer. The [example](tutorial.md#4-a-second-app-with-permissions)
uses it with model permissions.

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

A ViewSet keeps its data in a `gorf.Repository[T]`. `gormi.NewRepository[T](db)`
is one for GORM, and so for SQLite, PostgreSQL, MySQL and the other
databases GORM has drivers for; `dynamo.NewRepository[T](client, table)` is
one for DynamoDB. [Choosing a store](stores.md) compares them and says how
to write another.

A repository is also the place to change what a resource does, whatever
the store. Wrap one to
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

A wrapper has the five methods and no others. Over a store that says what
it can do, pass that on, or the wrapper is taken for a SQL database:

```go
func (r announcing) Abilities() gorf.Abilities { return gorf.AbilitiesOf(r.Repository) }
```

## OpenAPI

Every ViewSet registered through a project's router is described in
`/openapi.json`, with its model's schema, its read-only and required
fields, and the list's parameters. `/docs` shows the document with Swagger
UI, which is loaded from unpkg.com.
