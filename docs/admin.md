# The admin

Package `admin` is an app that gives every model you register pages to
list, search, sort, create, edit and delete its objects. It comes with
gorf and is switched on in every project `gorf init` writes.

![The admin's list of todos](img/admin-list-light.png#only-light)
![The admin's list of todos](img/admin-list-dark.png#only-dark)

```go
site := admin.New(admin.Options{Title: "Shop admin", Login: users.Login})
admin.Register(site, productRepo)
admin.Register(site, orderRepo, admin.ModelOptions{
	ListFields: []string{"id", "customer", "total", "created_at"},
})

project, err := gorf.New(settings, users, catalogue, orders, site)
```

The pages are at `/admin`. Forms are drawn from the model's own fields:
a switch for a `bool`, a number for an `int`, read-only fields shown and
not editable, and validation errors beside the field they are about.
A field tagged `json:"-"`, such as a password's hash, is neither shown
nor changed.

The pages are light or dark as the system is, and a switch at the foot of
the sidebar (and on the sign-in page) chooses one; the choice is kept in
the browser.

## Nothing to deploy

The pages are a React app, and its built files are inside the `admin`
package (`go:embed`). They are compiled into your program with the rest:
there is no folder of HTML to ship, no Node at build time, and no CDN at
run time. One build is served at any `Path`.

## Signing in

![The admin's sign-in page](img/admin-login-light.png#only-light)
![The admin's sign-in page](img/admin-login-dark.png#only-dark)

`Options.Login` is a function that checks a username and a password and
returns an access token:

```go
type Login func(ctx context.Context, username, password string) (token string, err error)
```

- With [local users](auth.md#local-users) it is `users.Login`.
- With Cognito it is a few lines around the user pool's login.
- Your own returns `gorf.ErrNotFound` for a wrong name or password.

A wrong name and a wrong password are answered alike, and after five
failures in a minute an address has to wait. That count is kept in the
program's memory: behind several servers, or a proxy that hides the
client's address, put a rate limit in front as well.

Without a `Login` the page asks for an access token made somewhere else,
which suits a provider with a sign-in page of its own.

Either way the token is sent as a bearer token, so the project needs an
authenticator that understands it, and it is kept for the browser tab
only.

## Who may use it

Only staff: users with an `IsStaff` method that says yes.

```go
func (u *Account) IsStaff() bool { return u.Staff }
```

A user type without that method is never staff. `local.User` has it, and
an `auth.TokenUser` is staff when its token has the claim `"staff": true`.
To decide another way, set `Options.Permissions`.

The page itself holds no data; everything it shows comes from its API at
`/admin/api`, which the permissions guard and which is left out of the
project's OpenAPI document.

## Options

| `admin.Options` | |
| --- | --- |
| `Title` | Shown on the pages; "Admin" unless set |
| `Path` | Where the site is served; `/admin` unless set |
| `Login` | Signs in with a username and password; without it the page asks for a token |
| `Permissions` | Who may use it; staff unless set |

| `admin.ModelOptions` | |
| --- | --- |
| `Name` | The model's name on the pages; its type name unless set |
| `ListFields` | The columns of the list; the first plain fields unless set |
| `SearchFields` | What the search box looks through; the text fields unless set |
| `PageSize` | Objects on a page of the list; 25 unless set |

## Working on the pages

The source is in `admin/ui` (React, TypeScript, Vite). `just admin` builds
it into `admin/dist`, which is committed; CI builds it again and fails if
the two differ. `just admin-dev` serves the pages with hot reload against
a project running on `localhost:8080`.
