# The gorf command

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
```

## gorf init

```bash
gorf init shop
gorf init shop --module github.com/acme/shop
```

Writes a project into a new directory of that name: `main.go`,
`project.go` with [users](auth.md#local-users) and the [admin](admin.md)
set up, a first test, `go.mod`, and one app, `apps/notes`, to start from. It then runs `go mod tidy` there;
`--no-tidy` leaves that to you.

## gorf app

```bash
cd apps
gorf app orders
gorf app blog_posts --model Post
```

Writes a new app into a directory of that name: a model and an app that
serves it. The model is named from the app, `orders` gives `Order`, unless
`--model` says otherwise. Add the app to `newProject` in `project.go`, and its
model to the admin:

```go
ordersApp, err := orders.New(db)
// ...
admin.Register(site, ordersApp.Repo)

project, err := gorf.New(settings, users, notesApp, ordersApp, site)
```

## gorf run

```bash
gorf run
```

Runs the project in the current directory, as `go run .` does.
