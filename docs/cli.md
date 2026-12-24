# The gorf command

The commands are named as Django's are, for the fingers of people who
come from it.

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
```

## gorf startproject

```bash
gorf startproject shop
gorf startproject shop --module github.com/acme/shop
gorf startproject shop --store dynamodb
```

Writes a project into a new directory of that name: `main.go`,
`project.go` with [users](auth.md#local-users) and the [admin](admin.md)
set up, a first test, `go.mod`, and one app, `apps/notes`, to start from. It then runs `go mod tidy` there;
`--no-tidy` leaves that to you.

The project keeps its data in SQLite through GORM. With `--store dynamodb`
it keeps it in DynamoDB instead, users included: it runs against DynamoDB
Local when `DYNAMODB_ENDPOINT` is set, and against AWS otherwise. See
[choosing a store](stores.md).

## gorf startapp

```bash
cd apps
gorf startapp orders
gorf startapp blog_posts --model Post
gorf startapp orders --store dynamodb
```

Writes a new app into a directory of that name: a model and an app that
serves it. The model is named from the app, `orders` gives `Order`, unless
`--model` says otherwise. In a project for DynamoDB, say `--store dynamodb`
and the app keeps its model in a table. Add the app to `newProject` in `project.go`, and its
model to the admin:

```go
ordersApp, err := orders.New(db)
// ...
admin.Register(site, ordersApp.Repo)

project, err := gorf.New(settings, users, notesApp, ordersApp, site)
```

## gorf createuser

```bash
gorf createuser maria@example.com
gorf createuser admin@example.com --staff --name "Site admin"
```

Adds a user to the project in the current directory. The password is
asked for twice and not shown. With `--staff` the user may use the
[admin](admin.md).

## gorf createsuperuser

```bash
gorf createsuperuser admin@example.com
```

As Django's command of that name: adds a staff user who is a superuser,
the one who runs the project. The user a project makes on its first run
is one too.

## gorf changepassword

```bash
gorf changepassword maria@example.com
```

Gives a user a new password, for one who has forgotten theirs or was
added in the admin, which sets none.

## gorf creategroup

```bash
gorf creategroup editors view_note add_note change_note
```

Adds a group with those [permissions](auth.md#groups-and-permissions). A
group can also be made, and changed, in the admin.

## gorf addtogroup

```bash
gorf addtogroup maria@example.com editors
```

Puts a user in a group.

## Passwords and where the commands run

None of the commands takes a password as an argument, where the shell's history
would keep it. A script pipes it in as one line:

```bash
printf '%s\n' "$PASSWORD" | gorf createuser ci@example.com
```

All of the user and group commands run the project itself (`go run . createuser ...`), since only the
project knows its database; the [users app](auth.md#local-users) does the
work, through the `users.Manage` call in `main.go`. On a server, where
there is no Go, the project's own program takes the same commands:

```bash
./shop createuser maria@example.com
```

## gorf runserver

```bash
gorf runserver
```

Runs the project in the current directory, as `go run .` does. Where it
listens is the project's own setting: a project from `gorf startproject`
reads `ADDR`, so `ADDR=localhost:9000 gorf runserver`.
