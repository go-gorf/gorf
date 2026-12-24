<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/logo-dark.svg">
    <img src="docs/img/logo-light.svg" alt="GORF" width="190">
  </picture>
</p>

[![CI](https://github.com/go-gorf/gorf/actions/workflows/ci.yml/badge.svg)](https://github.com/go-gorf/gorf/actions/workflows/ci.yml)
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
`/api/todos/:id`, described at `/openapi.json` and browsable at `/docs`.

## Start a project

It needs Go 1.26 or later.

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
```

```bash
gorf init shop
```

```bash
cd shop && gorf run
```

Then open http://localhost:8080/docs. To add gorf to a project you already
have, `go get github.com/go-gorf/gorf`.

## What is in it

| Package | What it does |
| --- | --- |
| `gorf` | Projects, apps, `ViewSet[T]`, permissions, errors, the OpenAPI document |
| `gorf/gormi` | Stores models with [GORM](https://gorm.io), in any database it has a driver for |
| `gorf/auth` | Signs requests in by their JWT, with a shared secret or published keys (JWKS) |
| `gorf/auth/local` | Users kept in the project's database, with a login |
| `gorf/auth/oidc` | Sign-in with any OpenID Connect provider |
| `gorf/auth/cognito` | A login app and JWT settings for Amazon Cognito |
| `gorf/admin` | An admin site: pages to manage every model you register |
| `gorf/cmd/gorf` | The command that writes new projects and apps |

## How it fits together

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/architecture-dark.svg">
  <img alt="The architecture of a gorf project" src="docs/img/architecture-light.svg">
</picture>

A request goes through the Gin engine and the authenticators to the routes
your apps registered. A `ViewSet` checks permissions, reads and validates
the body, and asks a `Repository` for the data; `gormi` is the repository
for GORM, and any other store can be put behind the same interface.

The images, one for light pages and one for dark, are exported from [docs/architecture.drawio](docs/architecture.drawio);
edit that file in [Draw.io](https://www.drawio.com), run `just diagram`, and
commit all three. The tests fail if an image is not of the file as it stands.

## The admin

Every project gets an admin: register a model and manage its objects from
the browser. It is a React app compiled into your program, so there is
nothing else to deploy.

```go
site := admin.New(admin.Options{Login: users.Login})
admin.Register(site, todoRepo)
project, err := gorf.New(settings, users, todosApp, site)
```

Staff sign in:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/admin-login-dark.png">
  <img src="docs/img/admin-login-light.png" alt="The admin's sign-in page">
</picture>

And manage each model from a list that can be searched and sorted, in
light or dark:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/admin-list-dark.png">
  <img src="docs/img/admin-list-light.png" alt="The admin's list of todos">
</picture>

## Signing in

| | |
| --- | --- |
| `auth/local` | Users in your own database with hashed passwords, as in Django |
| `auth/oidc` | Google, Auth0, Keycloak, Okta, Entra: any OpenID Connect provider |
| `auth/cognito` | Amazon Cognito, with a login route |
| Your own | Any type with an `Authenticate` method; [an API key in 40 lines](examples/todo/apikey.go) |

## Documentation

The guide is at https://go-gorf.github.io/gorf/ and the API reference at
[pkg.go.dev](https://pkg.go.dev/github.com/go-gorf/gorf). A complete project
is in [examples/todo](examples/todo):

```bash
go run ./examples/todo
```

## Coming from v0.0.x

Version 0.1 is a rewrite and nothing of the old API is left; see
[Migrating from v0.0.x](https://go-gorf.github.io/gorf/migrating/). The
`auth`, `admin`, `gorf-cli` and template repositories are now packages of
this one.

## Contributing

Issues and pull requests are welcome; [CONTRIBUTING.md](CONTRIBUTING.md) says
how to build, test and send a change. Gorf is released under the
[MIT licence](LICENSE).
