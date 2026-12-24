# Gorf

A Django inspired REST framework for Go, built on [Gin](https://github.com/gin-gonic/gin).

Describe a model once, and gorf serves it as a REST resource: list, create,
retrieve, update and delete, with validation, permissions, pagination,
filtering, search, ordering and an OpenAPI document.

```go title="A model"
--8<-- "examples/todo_simple/todos/models.go:13:"
```

```go title="Its resource"
--8<-- "examples/todo_simple/todos/app.go:33:46"
```

## What you get

- **Apps, as in Django.** A project is a list of apps. Each owns its models
  and routes, and can be registered in any project.
- **ViewSets.** One generic type turns a model into six routes, typed from
  end to end: no `interface{}` and no code generation.
- **Validation where the model is.** Struct tags say what is required and
  what clients may not set; mistakes come back by field.
- **Authentication and permissions.** Users in your own database, or at
  Google, Auth0, Keycloak or Cognito, or an authenticator of your own; and
  one line to say who may do what.
- **An admin.** Register a model and manage its objects from the browser.
  It is compiled into your program: nothing else to deploy.
- **OpenAPI.** `/openapi.json` describes the API and `/docs` lets you try it.
- **A browsable API.** Open a route in a browser and it is a [page](browse.md)
  with its reply and a form for each method, as in Django REST framework.
  It comes with the admin.
- **A store of your choice.** A SQL database through GORM, or DynamoDB;
  anything else fits behind a five-method interface. See [choosing a store](stores.md).

## Install

Gorf needs Go 1.26 or later.

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
gorf startproject shop
cd shop && gorf runserver
```

Then open <http://localhost:8080/docs> and <http://localhost:8080/admin>, or go through the [tutorial](tutorial.md).
