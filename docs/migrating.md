# Migrating from v0.0.x

Version 0.1 is a rewrite. Nothing of the v0.0.x API is left, so this is a
list of where each thing went.

## Imports

| v0.0.x | v0.1 |
| --- | --- |
| `github.com/go-gorf/gorf` | the same |
| `github.com/go-gorf/gorf/backends/gormi` | `github.com/go-gorf/gorf/gormi` |
| `github.com/go-gorf/gorf/backends/dynamodbi` | removed: it stored nothing |
| `github.com/go-gorf/gorf/common` | removed |
| `github.com/go-gorf/auth` | `github.com/go-gorf/gorf/auth` and `.../auth/cognito` |
| `github.com/go-gorf/admin` | `github.com/go-gorf/gorf/admin` |
| `github.com/go-gorf/gorf-cli` | `github.com/go-gorf/gorf/cmd/gorf` |

## Bootstrapping

Before:

```go
gorf.Apps = append(apps)
gorf.Settings.SecretKey = "..."
gorf.Settings.DbBackends = gormi.NewSqliteBackend("db.sqlite")
gorf.InitializeDatabase()
gorf.SetupApps()
r := gin.Default()
gorf.RegisterApps(r)
r.Run()
```

Now:

```go
project, err := gorf.New(gorf.Settings{}, apps...)
if err != nil {
	log.Fatal(err)
}
log.Fatal(project.Run())
```

## What changed

| v0.0.x | v0.1 |
| --- | --- |
| `gorf.Apps`, `gorf.Settings`, `gorf.DB` (package variables) | A `*gorf.Project` built with `gorf.New` |
| `gorf.BaseApp{RouteHandler, SetUpHandler}` | `gorf.BaseApp{RoutesFunc, SetupFunc}`; routes take a `*gorf.Router` |
| `gorf.Db` and `gorf.DbBackend` | `gorf.Repository[T]`; open the database with GORM yourself |
| `gorf.Settings.SecretKey` | `auth.NewHMAC(secret)` |
| `gorf.Response`, `gorf.BadRequest(ctx, ...)`, `gorf.ErrorResponse` | `c.JSON` and `gorf.Fail(c, gorf.BadRequest("..."))` |
| Error replies `{"Message", "Error", "StatusCode"}` | `{"status", "message", "fields"}` |
| `gorf.User` with names and email | `gorf.User` with `ID()` only; add what you need to your own type |
| `auth.AuthenticationRequiredMiddleware` | `gorf.IsAuthenticated` as a permission |
| `auth.Settings` (package variable) | `cognito.NewJWT` and `cognito.NewApp` |
| A failed setup ended the process | `gorf.New` returns the error |
