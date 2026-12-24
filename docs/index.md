# Gorf

A Django inspired REST framework for Go, built on [Gin](https://github.com/gin-gonic/gin).

Describe a model once, and gorf serves it as a REST resource: list, create,
retrieve, update and delete, with validation, permissions, pagination,
filtering, search, ordering and an OpenAPI document.

```go title="A model"
--8<-- "examples/todo/todos/models.go:9:"
```

```go title="Its resource"
--8<-- "examples/todo/todos/app.go:35:"
```

## What you get

- **Apps, as in Django.** A project is a list of apps. Each owns its models
  and routes, and can be registered in any project.
- **ViewSets.** One generic type turns a model into six routes, typed from
  end to end: no `interface{}` and no code generation.
- **Validation where the model is.** Struct tags say what is required and
  what clients may not set; mistakes come back by field.
- **Authentication and permissions.** JWT out of the box, and one line to
  say who may do what.
- **An admin.** Register a model and manage its objects from the browser.
- **OpenAPI.** `/openapi.json` describes the API and `/docs` lets you try it.
- **Any store.** GORM is supported out of the box; anything else fits
  behind a five-method interface.

## Install

Gorf needs Go 1.26 or later.

```bash
go install github.com/go-gorf/gorf/cmd/gorf@latest
gorf init shop
cd shop && gorf run
```

Then open <http://localhost:8080/docs>, or go through the [tutorial](tutorial.md).
