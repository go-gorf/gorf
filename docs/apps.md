# Projects and apps

## A project

A project is built once, from settings and apps, and is then an
`http.Handler`.

```go
project, err := gorf.New(gorf.Settings{
	Title:          "Shop API",
	Version:        "1.0.0",
	Addr:           ":8080",
	Authenticators: []gorf.Authenticator{tokens},
}, catalogue.New(db), orders.New(db))
if err != nil {
	log.Fatal(err)
}
log.Fatal(project.Run())
```

| Setting | What it does |
| --- | --- |
| `Title`, `Version` | Name the API in its OpenAPI document |
| `Addr` | Where `Run` listens; `:8080` unless set |
| `Authenticators` | Find out who sent each request; see [authentication](auth.md) |
| `Middleware` | Gin middleware for every request |
| `DisableDocs` | Leaves out `/openapi.json` and `/docs` |

Nothing is global: two projects can live in one program, and a test builds
its own. `project.ServeHTTP` takes a request directly, so tests need no
server:

```go
w := httptest.NewRecorder()
project.ServeHTTP(w, httptest.NewRequest("GET", "/api/todos", nil))
```

Every project serves `GET /health`, which answers `{"status": "ok"}`.

## An app

An app is anything with these three methods:

```go
type App interface {
	Name() string
	Setup(p *Project) error
	Routes(r *Router)
}
```

Apps are set up in the order they are given. An app whose `Setup` fails
stops `gorf.New` with that error, and two apps cannot share a name.

For an app that needs no type of its own there is `gorf.BaseApp`:

```go
var Hello = &gorf.BaseApp{
	Title: "hello",
	RoutesFunc: func(r *gorf.Router) {
		r.GET("/hello", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"message": "Hello, world"})
		})
	},
}
```

## Routes

`gorf.Router` has every method of Gin's router, so plain Gin handlers work
as they are. `Group` returns a router for the routes under a path, and a
`ViewSet` registered on it is added to the OpenAPI document.

## Errors

Handlers answer errors with `gorf.Fail`:

```go
gorf.Fail(c, gorf.NotFound("no such order"))
gorf.Fail(c, gorf.Forbidden("this order is not yours"))
gorf.Fail(c, err) // anything unexpected
```

Every error has the same shape:

```json
{"status": 403, "message": "this order is not yours"}
```

An error gorf does not know is logged and answered as a plain 500: what it
says may not be for clients to read.

## Sharing an app

An app is a Go package, so sharing one is publishing a module. Take what
the app needs as arguments of its constructor, a database or a repository,
and it can be registered in any project:

```go
gorf.New(settings, billing.New(db), reviews.New(db))
```
