<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/logo-dark.svg">
    <img src="docs/img/logo-light.svg" alt="GORF" width="200">
  </picture>
</p>

[![CI](https://github.com/go-gorf/gorf/actions/workflows/ci.yml/badge.svg)](https://github.com/go-gorf/gorf/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fgo-gorf.github.io%2Fgorf%2Fcoverage.json)](https://github.com/go-gorf/gorf/actions/workflows/docs.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/go-gorf/gorf.svg)](https://pkg.go.dev/github.com/go-gorf/gorf)
[![Docs](https://img.shields.io/badge/docs-go--gorf.github.io-0f766e)](https://go-gorf.github.io/gorf/)

A Django inspired REST framework for Go, built on [Gin](https://github.com/gin-gonic/gin).

Describe a model once, and gorf serves it as a REST resource: list, create,
retrieve, update and delete, with validation, permissions, pagination,
filtering, search, ordering and an OpenAPI document. A project is made of
apps, as in Django, and an app written for one project can be registered in
another: the admin in this repository is one.

```go
type Todo struct {
	gormi.Model
	Title string `json:"title" binding:"required,max=200"`
	Done  bool   `json:"done"`
}

func routes(r *gorf.Router) {
	todos := &gorf.ViewSet[Todo]{
		Repo:         gormi.MustRepository[Todo](db),
		Permissions:  []gorf.Permission{gorf.IsAuthenticatedOrReadOnly},
		FilterFields: []string{"done"},
		SearchFields: []string{"title"},
		OrderFields:  []string{"title", "created_at"},
	}
	todos.Register(r.Group("/api"), "/todos")
}
```

That is `GET /api/todos?done=false&search=milk&ordering=-created_at&page=2`,
`POST /api/todos`, and `GET`, `PUT`, `PATCH` and `DELETE` on
`/api/todos/:id`, described at `/openapi.json`, shown at `/docs`, and
[browsable](#the-browsable-api): open any of them in a browser.

## Start a project

It needs Go 1.26 or later.

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
```

```bash
gorf startproject shop
```

```bash
cd shop && gorf runserver
```

Then open http://localhost:8080/docs. To add gorf to a project you already
have, `go get github.com/go-gorf/gorf`.

## What is in it

| Package | What it does |
| --- | --- |
| `gorf` | Projects, apps, `ViewSet[T]`, permissions by name, errors, the OpenAPI document |
| `gorf/gormi` | Stores models with [GORM](https://gorm.io), in any database it has a driver for |
| `gorf/dynamo` | Stores models in Amazon DynamoDB |
| `gorf/auth` | Signs requests in by their JWT, with a shared secret or published keys (JWKS) |
| `gorf/auth/local` | Users, groups and permissions kept in the project's own store, with a login |
| `gorf/auth/oidc` | Sign-in with any OpenID Connect provider |
| `gorf/auth/cognito` | A login app and JWT settings for Amazon Cognito |
| `gorf/admin` | An admin site: pages to manage every model you register, and a browsable API |
| `gorf/cmd/gorf` | The command that writes new projects and apps |

## How it fits together

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/architecture-dark.svg">
  <img alt="The architecture of a gorf project" src="docs/img/architecture-light.svg">
</picture>

A request goes through the Gin engine and the authenticators to the routes
your apps registered. A `ViewSet` checks permissions, reads and validates
the body, and asks a `Repository` for the data: `gormi` is the repository
for GORM, `dynamo` the one for DynamoDB, and any other store can be put
behind the same interface. Neither is a wall around its database:
[GORM and DynamoDB's SDK](https://go-gorf.github.io/gorf/control/) are
there to use directly when a query calls for it.

The images, one for light pages and one for dark, are exported from [docs/architecture.drawio](docs/architecture.drawio);
edit that file in [Draw.io](https://www.drawio.com), run `just diagram`, and
commit all three. The tests fail if an image is not of the file as it stands.

## The browsable API

As in Django REST framework, a route opened in a browser is a page: what
it answers, its filters, and a form for each of its other methods.
Clients still get JSON.

It comes with the admin:

```go
site := admin.New(admin.Options{Login: users.Login})
settings.Apps = []gorf.App{users, todosApp, site}
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/browse-dark.png">
  <img src="docs/img/browse-light.png" alt="A todo's page in the browsable API">
</picture>

It is compiled into your program with the admin's pages and shows only
what the signed-in user may see. Whoever is signed in to the admin is
signed in here too. The admin and the browsable API each have a switch,
so a project can have either one or both.

## The admin

Every project gets an admin: register a model and manage its objects from
the browser. It is a React app compiled into your program, so there is
nothing else to deploy.

```go
site := admin.New(admin.Options{Login: users.Login})
admin.Register(site, todoRepo)
settings.Apps = []gorf.App{users, todosApp, site}
```

Staff sign in:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/admin-login-dark.png">
  <img src="docs/img/admin-login-light.png" alt="The admin's sign-in page">
</picture>

And manage each model from pages laid out as Django's admin is: a list to
search, sort, filter and delete from, and a form with Django's three Save
buttons, in light or dark:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/admin-list-dark.png">
  <img src="docs/img/admin-list-light.png" alt="The admin's list of todos">
</picture>

The admin can be left out where a project runs live, with one option:
`admin.Options{Disabled: os.Getenv("ADMIN") == "off"}`.

## Sign-in, groups and permissions

Who someone is and what they may do are kept apart, so either can change
without the other.

**Signing in** is done by authenticators, and a project can have several
side by side:

| | |
| --- | --- |
| `auth/local` | Users in your own database with hashed passwords, as in Django |
| `auth/oidc` | Google, Auth0, Keycloak, Okta, Entra: any OpenID Connect provider |
| `auth/cognito` | Amazon Cognito, with a login route |
| Your own | Any type with an `Authenticate` method; [an API key in 40 lines](https://go-gorf.github.io/gorf/auth/#your-own-authenticator) |

**Permissions** are Django's: every model has `view_`, `add_`, `change_`
and `delete_` permissions, groups collect them into roles, and a superuser
holds them all.

```go
&gorf.ViewSet[Todo]{
	Repo:        repo,
	Permissions: []gorf.Permission{gorf.ModelPermissions("todo")},
}
```

They work the same for people who sign in elsewhere. One line gives
everyone arriving from a provider a user in your database, to put in
groups like any other, and can follow the provider's own groups:

```go
users.Accept(cognitoTokens, local.External{GroupsClaim: "cognito:groups"})
```

Roles are made in the admin: add a group, tick what it may do, tick the
group on its users. Staff see only the models, and the buttons, their
permissions allow.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/admin-user-dark.png">
  <img src="docs/img/admin-user-light.png" alt="A user's page in the admin, with groups and permissions to tick">
</picture>

Or from the command line:

```bash
gorf createsuperuser tom@example.com
gorf creategroup editors view_todo add_todo change_todo
gorf createuser maria@example.com --staff
gorf addtogroup maria@example.com editors
```

More in [Authentication and permissions](https://go-gorf.github.io/gorf/auth/).

## Coming from Django

gorf is written for people who know Django and Django REST framework and
want the same way of working in Go. The names are kept wherever they fit:

| Django | gorf |
| --- | --- |
| `startproject`, `startapp`, `runserver` | `gorf startproject`, `gorf startapp`, `gorf runserver` |
| `createsuperuser`, `changepassword` | `gorf createsuperuser`, `gorf changepassword` |
| `settings.py`, `INSTALLED_APPS` | `gorf.Settings` in `settings.go`, with its `Apps` |
| `ModelViewSet` | `gorf.ViewSet[T]` |
| A serializer's `fields`, `read_only_fields`, `validate()` | `gorf.Serializer[T]`, where struct tags are not enough |
| `permission_classes` | `ViewSet.Permissions` |
| `IsAuthenticated`, `DjangoModelPermissions` | `gorf.IsAuthenticated`, `gorf.ModelPermissions` |
| `is_staff`, `is_superuser`, `is_active` | `Staff`, `Superuser`, `Active` |
| `Group`, `user.has_perm()` | `local.Group`, `user.HasPerm()` |
| `admin.site.register` | `admin.Register` |

[The whole list](https://go-gorf.github.io/gorf/django/), with what is
different.

## Documentation

The guide is at https://go-gorf.github.io/gorf/ and the API reference at
[pkg.go.dev](https://pkg.go.dev/github.com/go-gorf/gorf).

There are two examples. [examples/todo_database](examples/todo_database)
is the same API for those who want the database in hand: joins,
preloads, transactions and raw SQL with GORM,
[beside gorf's stores](https://go-gorf.github.io/gorf/control/).
A small project to read is in [examples/todo_simple](examples/todo_simple), and
the [tutorial](https://go-gorf.github.io/gorf/tutorial/) walks through it:
a model and its REST resource, a serializer, users who sign in, an admin,
a browsable API and seed data, kept in a SQLite file.

```bash
go run ./examples/todo_simple
```

## Contributing

Issues and pull requests are welcome; [CONTRIBUTING.md](CONTRIBUTING.md) says
how to build, test and send a change. Gorf is released under the
[MIT licence](LICENSE).
