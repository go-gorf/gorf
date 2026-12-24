# Tutorial

This walks through a to-do API: one model with its REST resource, a
serializer, users who sign in, an admin and a browsable API, kept in a
SQLite file. The finished project is
[examples/todo_simple](https://github.com/go-gorf/gorf/tree/main/examples/todo_simple);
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
--8<-- "examples/todo_simple/todos/models.go"
```

- `json` names the field in requests and replies.
- `binding` validates it, with the rules of Gin's
  [validator](https://pkg.go.dev/github.com/go-playground/validator/v10).
- `gormi.Model` adds `id`, `created_at` and `updated_at`, which are tagged
  `gorf:"readonly"`: clients see them and can never set them.

## 3. An app

An app has a name, sets itself up, and registers its routes.

```go title="todos/app.go"
--8<-- "examples/todo_simple/todos/app.go"
```

`Routes` registers a `ViewSet`, which is the whole REST resource: anyone
may read the todos, and only a signed-in user may change them. `Setup`
makes the table. The todos are kept through `gormi`, the store for GORM;
[choosing a store](stores.md) has the others.

The ViewSet's serializer says what the tags cannot: who owns a todo, which
clients see and never set; whether it is overdue, which is worked out;
and a rule about two fields at once. It is optional, and [ViewSets](viewsets.md#serializers) has
the whole of it.

```go title="todos/serializer.go"
--8<-- "examples/todo_simple/todos/serializer.go:10:"
```

## 4. The settings

What the project is made of is in `settings.go`, as it is in
`settings.py` in Django: its name, who signs its requests in, and its
installed apps.

```go title="settings.go"
--8<-- "examples/todo_simple/settings.go:12:"
```

Users are kept by the [`local`](auth.md#local-users) app, whose tokens
the authenticator reads. The [admin](admin.md) manages every model, and
comes with the [browsable API](browse.md).

`main.go` opens the database and starts the project. It reads nothing
from the environment: [gorf does](apps.md#what-the-environment-decides).
On a first run it also gives the project something to look at:

```go title="seed.go"
--8<-- "examples/todo_simple/seed.go:11:"
```

```go title="main.go"
--8<-- "examples/todo_simple/main.go:28:"
```

## 5. Try it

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

Open <http://localhost:8080/docs> for the whole API, and
<http://localhost:8080/admin> for the [admin](admin.md): sign in with the
superuser's email and password to manage the todos, users and groups.
Signed in there, you are signed in to the browsable API too.

To let people sign in with Google, Auth0, Keycloak or Cognito instead,
see [authentication](auth.md).

## When this is not enough

A ViewSet over a table goes a long way. For the query it does not do, a
join, a report, a transaction, the database is there to use directly:
[taking control](control.md) says how, with this same API as its
example.
