# The browsable API

Package `browse` makes a project's API browsable, as Django REST
framework's is. Open a route in a browser and you get a page that shows
what the route answers and lets you try its other methods.

![A todo's page in the browsable API](img/browse-light.png#only-light)
![A todo's page in the browsable API](img/browse-dark.png#only-dark)

```go
api := browse.New(browse.Options{LoginPath: "/auth/login"})

project, err := gorf.New(settings, users, todosApp, api)
```

That is all there is to set up. The page is one file compiled into your
program: there is nothing to build, and no static files to deploy.

## What a client sees

Nothing new. Only a `GET` that asks for HTML, which is what a browser's
address bar does, gets the page. Every other request gets JSON as before:
`curl`, `fetch`, another service. A browser gets the JSON too with
`?format=json`.

The page then asks for the same address as JSON, as you, and shows it.

## What is on a page

- **The reply**: the status, the methods the route allows, and the JSON.
  An `id` in a list leads to that object, and `next` and `previous` to
  the other pages.
- **Search, order and filter**, for a list: a field for each query
  parameter the ViewSet takes.
- **Try it**: a form for each of the route's other methods, drawn from the
  model's fields. `POST` sends what was filled in, `PUT` every field and
  `PATCH` only what was changed; "Write JSON" takes the body as you type
  it. A field that is wrong is said beside it. A [serializer](viewsets.md#serializers)
  is followed: read-only and computed fields are shown and not asked for.
- **API root**, at `/browse`: every route the project describes.

It shows the routes that are in the project's OpenAPI document, which are
those of its ViewSets. A plain Gin route is left as it is.

## Signing in

The page asks nothing of the server that you could not ask yourself, so
permissions are what they always are: a route anyone may read is shown at
once, and one that wants a user answers 401 until you sign in.

"Sign in" takes a username and a password and sends them to `LoginPath`,
a route of your project that answers `{"token": ...}`; the users app's
`/auth/login` is one. Without a `LoginPath`, and for tokens that come from
somewhere else (OpenID Connect, Cognito), it takes a token. The token is
sent as `Authorization: Bearer` and kept until the tab is closed.

## Switching it off

```go
browse.New(browse.Options{Disabled: os.Getenv("BROWSE") == "off"})
```

leaves the pages out: every request gets JSON, and `/browse` is a 404.
Nothing about the API changes either way; the pages only show what the
API already gives to whoever is asking.

## Options

| `browse.Options` | |
| --- | --- |
| `Path` | Where the API root is served; `/browse` unless set |
| `LoginPath` | A route that signs in with a username and password; without it the page takes a token |
| `Disabled` | Leaves the pages out |
