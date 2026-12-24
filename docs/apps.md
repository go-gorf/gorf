# Projects and apps

## A project

A project is built once, from its settings, and is then an
`http.Handler`. The settings are to a gorf project what `settings.py` is
to a Django project, and by convention they are in `settings.go`: what
the project is called, who signs its requests in, and its installed apps.

```go
project, err := gorf.New(gorf.Settings{
	Title:          "Shop API",
	Version:        "1.0.0",
	Authenticators: []gorf.Authenticator{tokens},
	Apps:           []gorf.App{users, catalogue.New(db), orders.New(db), site},
})
if err != nil {
	log.Fatal(err)
}
log.Fatal(project.Run())
```

| Setting | What it does |
| --- | --- |
| `Title`, `Version` | Name the API in its OpenAPI document |
| `Apps` | The installed apps, set up in this order |
| `Addr` | Where `Run` listens; what `GORF_ADDR` says unless set, and `:8080` without either |
| `Authenticators` | Find out who sent each request; see [authentication](auth.md) |
| `Middleware` | Gin middleware for every request |
| `DisableDocs` | Leaves out `/openapi.json` and `/docs` |
| `DisableSessionCookie` | Takes a sign-in from the `Authorization` header only; without it the admin and the browsable API [share one sign-in](browse.md#one-sign-in-for-every-page) |
| `Custom` | The project's [own settings](#your-own-settings), one value of each type |

Nothing is global: two projects can live in one program, and a test builds
its own. `project.ServeHTTP` takes a request directly, so tests need no
server:

```go
w := httptest.NewRecorder()
project.ServeHTTP(w, httptest.NewRequest("GET", "/api/todos", nil))
```

Every project serves `GET /health`, which answers `{"status": "ok"}`.

## What the environment decides

gorf decides the names of the settings that differ from one machine to
the next, so they are the same in every project and no project has to
read them:

| Variable | |
| --- | --- |
| `GORF_ADDR` | Where the project listens, such as `localhost:9000`; `:8080` without it |
| `GORF_SECRET` | Signs the tokens of users who sign in, through [`auth.Secret()`](auth.md#local-users) |
| `GORF_ADMIN` | `false` leaves the [admin](admin.md#switching-it-off) out |
| `GORF_BROWSABLE_API` | `false` leaves the [browsable API](browse.md) out |

The last two are booleans: `true`, `false`, `1` or `0`. Anything else
stops the project when it starts, with the variable's name.

## Your own settings

`gorf.Settings` has what gorf itself needs. What your apps need goes in
structs of your own, one for each app that wants one. Give them to the
project in `Custom`, and an app reads its own back by its type:

```go
type ShopSettings struct {
	Currency string        `env:"SHOP_CURRENCY" default:"EUR"`
	APIKey   string        `env:"SHOP_API_KEY,required"`
	Timeout  time.Duration `env:"SHOP_TIMEOUT" default:"5s"`
}

var shop ShopSettings
if err := gorf.LoadEnv(&shop); err != nil {
	log.Fatal(err) // names every variable that is missing or wrong
}

project, err := gorf.New(gorf.Settings{
	Custom: []any{shop},
	Apps:   []gorf.App{catalogue.New(db)},
})
```

```go
func (a *App) Setup(p *gorf.Project) error {
	a.settings = gorf.MustSettingsOf[ShopSettings](p)
	return nil
}
```

There are no names to misspell: a wrong type does not compile, and
`MustSettingsOf` stops the program as it starts if the project was built
without them. `gorf.SettingsOf[T](p)` returns the value and whether it is
there, for settings an app can do without.

`gorf.LoadEnv` is optional; the struct can be filled any way you like. It
reads strings, booleans, numbers and durations, and never repeats a
variable's value in an error, since it may be a secret.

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

## Middleware of an app's own

An app that has a `Middleware() []gin.HandlerFunc` method (`gorf.WithMiddleware`)
brings middleware that runs on every request of the project, after the
authenticators and the settings' own, wherever the app is in the list.
The admin is such an app: that is how it makes the API
[browsable](browse.md).

## Routes

`gorf.Router` has every method of Gin's router, so plain Gin handlers work
as they are. `Group` returns a router for the routes under a path, and a
`ViewSet` registered on it is added to the OpenAPI document.

A single-page app finds its own way from the address, so the server has to
give the same page for every address under it. `Fallback` does that: it
answers each `GET` under the router's path that no route takes.

```go
site := r.Group("/app")
site.GET("/api/things", listThings)
site.Fallback(func(c *gin.Context) { c.Data(http.StatusOK, "text/html; charset=utf-8", page) })
```

The admin's pages are served this way.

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
gorf.Settings{Apps: []gorf.App{billing.New(db), reviews.New(db)}}
```
