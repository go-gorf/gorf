# Architecture

![The architecture of a gorf project](img/architecture-light.svg#only-light)
![The architecture of a gorf project](img/architecture-dark.svg#only-dark)

A request goes through the Gin engine, which logs it and turns a panic
into a JSON error, and then through the project's authenticators, which
find out who sent it. It then reaches a route one of the apps registered.

A `ViewSet` handles a resource's routes: it asks the permissions whether
the action is allowed, reads and validates the body, keeps the read-only
fields as they were, and asks a `Repository` for the data. A `Serializer`,
where a ViewSet has one, says which fields are shown and taken and checks
the object as a whole. Who may do what is asked of the user: the users
app answers from their groups and permissions, read for each request. `gormi` is the
repository for GORM and `dynamo` the one for DynamoDB; a store says what it
can do, and the ViewSet and the admin ask it for no more. Each ViewSet registered on the project's router is
also described in the OpenAPI document.

The [admin](admin.md) serves pages from inside the program: a React app
for managing the models, and with it the [browsable API](browse.md), which
answers a browser's request for an API route with a page and leaves every
other request alone.

## Decisions

- **One module.** The framework, its apps and its command are released
  together, so they cannot fall out of step. They were five modules in
  nine repositories, and the examples stopped building.
- **No global state.** A project is a value. Tests build their own, and
  two can run in one program.
- **Gin underneath.** Handlers, middleware and routers are Gin's own, so
  what you know and what is written for Gin still works.
- **Generics, not reflection, at the edges.** `ViewSet[T]` and
  `Repository[T]` are typed. Reflection is used once per model, at
  startup, to read its tags.
- **No ORM of its own.** GORM does that well; gorf's part is what sits on
  top of it.
- **Mistakes in setup fail at startup.** A ViewSet that names a field its
  model does not have panics when it is registered, not on a request.

## The diagram

The images above, one for light pages and one for dark, are exported from `docs/architecture.drawio`. To change it,
edit that file in [Draw.io](https://www.drawio.com), then:

```bash
just diagram
```

and commit all three files. The export keeps a copy of the diagram inside
each image, and a test compares that copy with the file, so an image that
was not exported again fails the build. CI also exports the file itself, to
prove that it still exports.
