# Taking control

gorf decides a great deal: how a model is listed, paged, filtered and
stored. That is the point of it. But no framework's decisions fit every
query, and a developer who knows the database should never have to fight
gorf to use it. So there is a way down at every level, and each one
leaves the rest of gorf working:

All of it is put to work in a second example,
[examples/todo_database](https://github.com/go-gorf/gorf/tree/main/examples/todo_database):
the to-do API of the [tutorial](tutorial.md) again, with tags, written
with the database in hand. [The end of this page](#the-example) goes
through it.

| You want | Use |
| --- | --- |
| A ViewSet and the admin over a query of your own: a join, a preload, a condition | [`With`](#a-repository-over-your-own-query) on a GORM repository |
| Anything GORM can do: a report, a transaction, raw SQL | [`DB`](#gorm-itself) on a GORM repository, or your own `*gorm.DB` |
| Anything DynamoDB can do: a query on an index, a conditional write | [The SDK](#dynamodbs-sdk-itself), with the repository's table, keys and items |
| To change what one operation of a store does | [Wrap the repository](#wrapping-a-repository) |
| Another database altogether | [A store of your own](stores.md#a-store-of-your-own) |
| No store at all for a route | [A plain handler](#a-plain-handler) |

## A repository over your own query

`With` returns a GORM repository whose queries are shaped by
[GORM scopes](https://gorm.io/docs/scopes.html). It is still a
`gorf.Repository`, so a ViewSet, the admin and the browsable API work
over it as over any other, with their paging, filters, search and
ordering added to yours:

```go
todos := gormi.MustRepository[Todo](db)

open := todos.With(func(db *gorm.DB) *gorm.DB {
	return db.Where("done = ?", false).Preload("Tags")
})

(&gorf.ViewSet[Todo]{Repo: open}).Register(r, "/todos/open")
```

Whatever the scopes leave out is not there: it is not listed, and getting,
changing or deleting it answers 404. A join is fine; the ViewSet's own
filters and ordering stay on the model's columns:

```go
byTeam := todos.With(func(db *gorm.DB) *gorm.DB {
	return db.Joins("JOIN members ON members.user = todos.owner").
		Where("members.team = ?", "platform")
})
```

A scope is the same for every request. To narrow by who is asking, to
the objects that belong to the user say, use
[`Scope`](viewsets.md#scope) on the ViewSet, which sees the request and
works with every store. A scope does have the request's context, as
`db.Statement.Context`, with whatever your own middleware put in it.

## GORM itself

`DB` gives the `*gorm.DB` behind a repository, set to the model and
carrying the repository's scopes, so it starts where the repository's own
queries do. From there it is GORM, all of it:

```go
// A report
var perOwner []struct {
	Owner string
	Open  int
}
err := todos.DB(ctx).Select("owner, count(*) AS open").
	Where("done = ?", false).Group("owner").Scan(&perOwner).Error

// A transaction over more than one model: from the database itself
err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
	if err := tx.Where("done = ?", true).Delete(&Todo{}).Error; err != nil {
		return err
	}
	return tx.Create(&Audit{What: "cleared the done todos"}).Error
})

// Raw SQL
err = todos.DB(ctx).Raw("SELECT * FROM todos WHERE due < now()").Scan(&late).Error
```

`DB` is set to the repository's model, which is what makes a count or an
aggregate one line. For work on several models at once, start from the
database you opened in `main.go`. It is yours as well: gorf holds no lock
on it and keeps nothing in memory about it, so what you write with GORM
is what the repository reads next.

## DynamoDB's SDK itself

A `dynamo.Repository` does what every table can: get, put, delete and
scan. What depends on how *your* table is laid out, a sort key, a global
secondary index, a conditional update, is the SDK's own, and the
repository gives you what you need to use it on the same table:

| | |
| --- | --- |
| `Table()` | The table's name |
| `Client()` | The client the repository uses |
| `Key(id)` | An object's key, as the SDK takes it |
| `Item(obj)` | An object as the table keeps it, for a write of your own |
| `Objects(items)` | The SDK's items as objects, without the rows the repository keeps for itself |

```go
client := dynamodb.NewFromConfig(cfg)
todos := dynamo.MustRepository[Todo](client, "todos")

// A query on an index of your own
out, err := client.Query(ctx, &dynamodb.QueryInput{
	TableName:              aws.String(todos.Table()),
	IndexName:              aws.String("by-owner"),
	KeyConditionExpression: aws.String("#o = :owner"),
	ExpressionAttributeNames:  map[string]string{"#o": "Owner"},
	ExpressionAttributeValues: map[string]types.AttributeValue{
		":owner": &types.AttributeValueMemberS{Value: "maria"},
	},
})
mine, err := todos.Objects(out.Items)

// A conditional update of one attribute
_, err = client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
	TableName:           aws.String(todos.Table()),
	Key:                 todos.Key(id),
	UpdateExpression:    aws.String("SET Done = :yes"),
	ConditionExpression: aws.String("attribute_exists(pk)"),
	ExpressionAttributeValues: map[string]types.AttributeValue{
		":yes": &types.AttributeValueMemberBOOL{Value: true},
	},
})
```

Attributes are named as the Go fields are, and the key is `pk`. Two
things to keep to when writing yourself: keys that start with `#` are the
repository's own rows, and a field tagged `gorf:"unique"` is only held
unique by the repository's `Create` and `Update`.

`Client()` is the handful of calls the repository itself makes, which is
what lets `dynamo.NewMemory()` stand in for DynamoDB in tests. For the
rest of the SDK, use the `*dynamodb.Client` you made the repository with,
as above.

## Wrapping a repository

A repository is an interface, so one can stand in front of another. Embed
the one you have and write only the method that differs; the ViewSet and
the admin take the result as they take any repository:

```go
// byOwner lists a user's todos with a query on an index, not a scan.
type byOwner struct {
	*dynamo.Repository[Todo]
	client *dynamodb.Client
}

func (r byOwner) List(ctx context.Context, q gorf.Query) (gorf.Listing[Todo], error) {
	out, err := r.client.Query(ctx, /* as above, from q.Filters */)
	if err != nil {
		return gorf.Listing[Todo]{}, err
	}
	items, err := r.Objects(out.Items)
	return gorf.Listing[Todo]{Items: items, Total: -1}, err
}
```

The same works over GORM, for a list that comes from a view, say, or a
delete that only marks a row.

## A plain handler

A ViewSet is one way to serve a route, not the only one. An app's
`Routes` gets a Gin router, and a handler there can do anything, with no
repository in sight. It still has gorf's sign-in, permissions and errors:

```go
func (a *App) Routes(r *gorf.Router) {
	api := r.Group("/api")
	(&gorf.ViewSet[Todo]{Repo: a.Repo}).Register(api, "/todos")

	api.GET("/todos/summary", func(c *gin.Context) {
		if _, ok := gorf.CurrentUser(c); !ok {
			gorf.Fail(c, gorf.Unauthorized("sign in first"))
			return
		}
		var open int64
		err := a.Repo.DB(c.Request.Context()).Where("done = ?", false).Count(&open).Error
		if err != nil {
			gorf.Fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"open": open})
	})
}
```

## The example

```bash
go run ./examples/todo_database
```

The todos have tags, kept in a table of their own and tied to the todos
through a third. Everything is in its `todos` package:

| Route | How it is made |
| --- | --- |
| `/api/todos` | A ViewSet over `With(Preload("Tags"))`: each todo comes with its tags |
| `/api/inbox` | A ViewSet over one more scope, `Where("done = ?", false)`, to read only |
| `DELETE /api/todos/{id}` | A wrapped repository: the todo and its links to tags go in one transaction |
| `/api/summary` | A plain handler with `DB`: aggregates, and a join with a group |
| `PUT /api/todos/{id}/tags` | A plain handler: a transaction over three tables |
| `POST /api/todos/clear-done` | A plain handler: raw SQL and a delete by condition, together |

```go title="todos/app.go"
--8<-- "examples/todo_database/todos/app.go:25:48"
```

```go title="todos/clearing.go"
--8<-- "examples/todo_database/todos/clearing.go:10:"
```

```go title="todos/handlers.go"
--8<-- "examples/todo_database/todos/handlers.go:21:54"
```

The admin and the browsable API serve the shaped repositories as they
serve any other.
