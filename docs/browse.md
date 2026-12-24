# The browsable API

The [admin](admin.md) comes with a browsable API, as Django REST
framework has. Open a route of your API in a browser and you get a page
that shows what the route answers and lets you try its other methods.

![A todo's page in the browsable API](img/browse-light.png#only-light)
![A todo's page in the browsable API](img/browse-dark.png#only-dark)

```go
site := admin.New(admin.Options{Login: users.Login})

settings.Apps = []gorf.App{users, todosApp, site}
```

That is all there is to set up: a project with the admin has it. The page
is compiled into your program with the admin's, so there is nothing to
build and no static files to deploy. It is part of the same React app,
with the same looks, down to the switch for light, dark and auto at the
top.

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

"Sign in" takes a username and a password and checks them with the
admin's [`Login`](admin.md#signing-in), which anyone with an account can
use here, staff or not. Without a `Login`, and for tokens that come from
somewhere else (OpenID Connect, Cognito), it takes a token.

### One sign-in for every page

As in Django REST framework, whoever is signed in to the admin is signed
in here, and the other way round. The pages keep the token in a cookie,
`gorf_token`, until the browser is closed, and the project reads it as it
reads an `Authorization` header. So a plain link to the API, such as the
page's "as JSON", knows who you are too.

A cookie goes with every request the browser makes, also one that another
site has it make. So the cookie is believed only on a request that comes
from the project's own pages or changes nothing, and it is `SameSite=Strict`.
A cookie whose token has run out is left unread, not refused.

A project that wants sign-ins from the header only says so:

```go
gorf.Settings{DisableSessionCookie: true}
```

Each page then keeps its own token, for its own tab, and a plain link is
nobody's.

## The admin, the browsable API, or both

Both are there unless you say otherwise, and each has a switch of its
own, so a project can have either without the other. The switches are
environment variables whose names are gorf's own, the same in every
project, so no project has to read them:

| | |
| --- | --- |
| Both | nothing to set |
| The admin only | `GORF_BROWSABLE_API=false` |
| The browsable API only | `GORF_ADMIN=false` |
| Neither | both |

The values are booleans: `true`, `false`, `1` or `0`. Anything else stops
the project when it starts. A project that never wants one of them says
so in its code instead, with `admin.Options{Disabled: true}` or
`admin.Options{Browse: admin.BrowseOptions{Disabled: true}}`; what the
code switches off the environment cannot switch on.

With the browsable API off every request gets JSON, and `/browse` is a
404. Nothing about the API changes either way; the pages only show what
the API already gives to whoever is asking.

## Options

| `admin.BrowseOptions` | |
| --- | --- |
| `Path` | Where the API root is served; `/browse` unless set |
| `Disabled` | Leaves the browsable API out |
