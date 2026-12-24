# Tutorial

This walks through a to-do API that uses most of gorf: two apps, a
serializer, users with groups and permissions, an admin, a browsable API
and a choice of store. The finished project is
[examples/todo](https://github.com/go-gorf/gorf/tree/main/examples/todo);
every listing on this page is read from it, and it is built and tested with
gorf itself, so what you read here compiles.

## 1. Start a project

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
gorf startproject todo
cd todo
```

`gorf startproject` writes a project with one app, `notes`, to start from. Here we
write the apps by hand to see each part.

## 2. A model

An app is a Go package. Its model is a struct, and its tags say how clients
see it.

```go title="todos/models.go"
--8<-- "examples/todo/todos/models.go"
```

- `json` names the field in requests and replies.
- `binding` validates it, with the rules of Gin's
  [validator](https://pkg.go.dev/github.com/go-playground/validator/v10).
- `gormi.Model` adds `id`, `created_at` and `updated_at`, which are tagged
  `gorf:"readonly"`: clients see them and can never set them.

## 3. An app

An app has a name, sets itself up, and registers its routes.

```go title="todos/app.go"
--8<-- "examples/todo/todos/app.go"
```

`Routes` registers a `ViewSet`, which is the whole REST resource: anyone
may read the todos, and only a signed-in user may change them. The app is
given a `gorf.Repository` and never learns which database is behind it; it
asks what the store can do before it offers sorting.

The last route is not a ViewSet. It is a plain Gin handler, guarded by
`gorf.Require` with the same permissions a ViewSet takes, and its errors
are gorf's own, so a client is answered there as everywhere else.

The ViewSet's serializer says what the tags cannot: who owns a todo, which
clients see and never set; whether it is overdue, which is worked out; a
rule about two fields at once; and that a todo goes in no list but one of
its maker's. It is optional, and [ViewSets](viewsets.md#serializers) has
the whole of it.

```go title="todos/serializer.go"
--8<-- "examples/todo/todos/serializer.go:10:"
```

## 4. A second app, with permissions

Todos are public. Lists are not: a list is seen by its owner alone, and
only by users whose groups allow it.

```go title="lists/app.go"
--8<-- "examples/todo/lists/app.go:12:"
```

Four things are shown here:

- **Permissions** say which actions a user may take at all.
  `gorf.ModelPermissions("list")` asks for `view_list`, `add_list`,
  `change_list` and `delete_list`, which a user holds through their
  [groups](auth.md#groups-and-permissions).
- **Scope** says which objects those actions reach, as `get_queryset` does
  in Django REST framework: the filters it returns are added to every
  list, and an object outside them is not found.
- **Settings of the app's own** are a type of its own. The project puts a
  value in `gorf.Settings.Custom` and the app asks for it by type.
- **A wrapped repository** adds a rule about storing: here, how many lists
  a user may have.

## 5. The stores

The project decides where everything is kept, and hands each app its
repository. The same models go in a SQLite file through GORM or in
DynamoDB tables; [choosing a store](stores.md) says how they differ.

```go title="stores.go"
--8<-- "examples/todo/stores.go:20:"
```

## 6. The project

```go title="project.go"
--8<-- "examples/todo/project.go:13:"
```

`gorf.New` takes the settings and the apps. Users are kept by the
[`local`](auth.md#local-users) app, whose tokens the first authenticator
reads; users of an [outside provider](auth.md) are let in by the second;
a script can use an [API key](auth.md#your-own-authenticator) instead. The
[admin](admin.md) manages every model, and [`browse`](browse.md) makes the
API browsable.

`main.go` reads the environment, picks the store and starts the project.
On a first run it also gives the project something to look at:

```go title="seed.go"
--8<-- "examples/todo/seed.go:12:"
```

```go title="main.go"
--8<-- "examples/todo/main.go:35:"
```

## 7. Try it

```bash
go run .
```

The first run makes a superuser, `admin@example.com`, and prints its
password. Reading the todos is open to anyone:

```bash
curl localhost:8080/api/todos
```

```json
{"count": 4, "next": null, "previous": null, "results": [...]}
```

Open <http://localhost:8080/api/todos> in a browser and the same route is
a page: the reply, its filters and a form to add a todo. That is the
[browsable API](browse.md).

Changing needs a user, so sign in for a token:

```bash
curl -X POST localhost:8080/auth/login \
  -d '{"email": "admin@example.com", "password": "<the printed password>"}'
```

```bash
curl -X POST localhost:8080/api/todos \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"title": "Write the docs", "priority": 2}'
```

A mistake is answered by field:

```bash
curl -X POST localhost:8080/api/todos -H "Authorization: Bearer $TOKEN" -d '{"priority": 9}'
```

```json
{"status": 400, "message": "validation failed",
 "fields": {"title": "is required", "priority": "must be at most 5"}}
```

And the list can be filtered, searched, sorted and paged:

```bash
curl 'localhost:8080/api/todos?done=false&search=docs&ordering=-priority&page_size=10'
```

### Groups and lists

A new user is in no group, and so may not use lists at all:

```bash
gorf createuser maria@example.com
gorf addtogroup maria@example.com members
```

Maria, signed in, now keeps lists of her own, puts todos in them and asks
how one stands. Nobody else's request finds her list:

```bash
curl -X POST localhost:8080/api/lists -H "Authorization: Bearer $MARIA" -d '{"name": "Home"}'
curl -X POST localhost:8080/api/todos -H "Authorization: Bearer $MARIA" -d '{"title": "Water the plants", "list": 1}'
curl localhost:8080/api/lists/1/summary -H "Authorization: Bearer $MARIA"
```

```json
{"list": "Home", "open": 1, "done": 0, "overdue": 0}
```

Open <http://localhost:8080/docs> for the whole API, and
<http://localhost:8080/admin> for the [admin](admin.md): sign in with the
superuser's email and password to manage the todos, lists, users and
groups.

### Another store, another sign-in

Both are settings, and the apps are the same code:

```bash
docker run -p 8000:8000 amazon/dynamodb-local
```

```bash
TODO_STORE=dynamodb DYNAMODB_ENDPOINT=http://localhost:8000 go run .
```

```bash
TODO_OIDC_ISSUER=https://accounts.google.com TODO_OIDC_AUDIENCE=<your client id> go run .
```

With the first, lists are paged by cursor and are not sorted. With the
second, someone who signs in with Google gets a user here on their first
request, to put in a group like any other.
