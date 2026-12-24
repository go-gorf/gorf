# The admin

Package `admin` is an app that gives every model you register pages to
list, search, sort, filter, create, edit and delete its objects. It comes
with gorf and is switched on in every project `gorf startproject` writes.
It is laid out much as Django's admin is, so it should need no explaining
to anyone who has used that, and departs from it where something else
reads better.

![The admin's sign-in page](img/admin-login-light.png#only-light)
![The admin's sign-in page](img/admin-login-dark.png#only-dark)

![The admin's list of todos](img/admin-list-light.png#only-light)
![The admin's list of todos](img/admin-list-dark.png#only-dark)

```go
site := admin.New(admin.Options{Title: "Shop admin", Login: users.Login})
admin.Register(site, productRepo)
admin.Register(site, orderRepo, admin.ModelOptions{
	ListFields: []string{"id", "customer", "total", "created_at"},
})

settings.Apps = []gorf.App{users, catalogue, orders, site}
```

The pages are at `/admin`, and each has an address of its own, as in
Django: `/admin/todo` is the list of todos, `/admin/todo/3` is one of
them, and `/admin/todo/new` adds one. Moving between them loads no page:
the site is a single page that follows its own links.

- **Across the top** are the site's title, who is signed in and Log out;
  under it, the way back: Home › Todo › 3.
- **Down the left** are the models, each with a quick Add, and a box
  to filter them by name. On a narrow screen the list gives way to the
  page, and the models are on the first page.
- **The first page**, Site administration, lists every model with how
  many objects it has.
- **A list** ("Select todo to change") can be searched, sorted by a click
  on a column, and narrowed by any yes-or-no field with the switches
  beside the search box. Tick rows and a bar appears with "Delete
  selected"; it asks first. Search, order, filters and page are all in
  the address, so a list can be linked to.
- **A form** is drawn from the model's own fields: a switch for a `bool`,
  a number for an `int`, a date-and-time picker for a time, boxes to tick
  where a field has [choices](#options). Read-only fields are shown
  beside the form, and a validation error beside the field it is about.
  Save returns to the list; "Save and add another" and "Save and continue
  editing" do what they say.

A field tagged `json:"-"`, such as a password's hash, is neither shown
nor changed.

The pages are light or dark as the system is, and a switch in the bar at
the top (and on the sign-in page) chooses one; the choice is kept in the
browser.

The admin works on the models' repositories directly. A
[serializer](viewsets.md#serializers) belongs to a ViewSet of your API and
is not applied here: staff see and set every field the model's JSON has.

## Long text

A text field is one line in the form. One that holds long text says so in
the model, and gets a text area, on the add page as on the change page:

```go
type Todo struct {
	gormi.Model
	Title string `json:"title" binding:"required"`
	Notes string `json:"notes" gorf:"text"`
}
```

For a model whose struct is not yours to tag, name the fields instead:
`admin.ModelOptions{TextFields: []string{"notes"}}`.

## Any store

The admin manages whatever repository it is given, and offers what that
store can do. Over GORM a list is counted, sorted by a click on a column
and paged by number. Over [DynamoDB](stores.md) it has no count and no
sortable columns, and pages forward with "Next".

## Nothing to deploy

The pages are a React app, and its built files are inside the `admin`
package (`go:embed`). They are compiled into your program with the rest:
there is no folder of HTML to ship, no Node at build time, and no CDN at
run time. One build is served at any `Path`.

## Signing in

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

The sign-in is [shared with the browsable API](browse.md#one-sign-in-for-every-page),
unless the project has switched that off.

Either way the token is sent as a bearer token, so the project needs an
authenticator that understands it, and it is kept until the browser is
closed.

## Who may use it

Only staff: users with an `IsStaff` method that says yes.

```go
func (u *Account) IsStaff() bool { return u.Staff }
```

A user type without that method is never staff. `local.User` has it, and
an `auth.TokenUser` is staff when its token has the claim `"staff": true`.
To decide another way, set `Options.Permissions`.

Being staff opens the door, as in Django; what someone sees inside is
down to their permissions. A model is shown to those who hold its `view_`
permission, and the Add, Save and Delete buttons to those who hold `add_`,
`change_` and `delete_`. The API refuses the same things, so hiding a
button is never what keeps someone out. A superuser holds every
permission. Users of a type that has no permissions, such as
`auth.TokenUser`, may do everything once they are let in.

## Groups and permissions

`users.Admin(site)` registers the users and their groups, in place of
registering `users.Repo` yourself:

```go
site := admin.New(admin.Options{Login: users.Login})
admin.Register(site, todoRepo)
users.Admin(site)
```

A group's page then has a box to tick for every permission of every
registered model, and a user's page has the same, with their groups above:

![A user's page in the admin, with groups and permissions to tick](img/admin-user-light.png#only-light)
![A user's page in the admin, with groups and permissions to tick](img/admin-user-dark.png#only-dark)

So a role is made by adding a group, ticking what it may do and ticking
the group on its users. [Groups and permissions](auth.md#groups-and-permissions)
has the rules.

Whoever may change users may make one a superuser, themselves included,
just as in Django: give `change_user` and `change_group` only to people
you would trust with everything.

A user's page also has a Password field. Type one when adding a user, or
a new one to change it; left empty, the password stays as it is. It is
kept as a hash, so it is never shown and cannot be read back. Whoever
holds `change_user` may set anyone's password. From the command line it
is [`gorf changepassword`](cli.md#gorf-changepassword).

A password is a *secret* of the user model: something a form takes and
never shows, which is not a field of the model. A model of your own can
have them too:

```go
admin.Register(site, doorRepo, admin.ModelOptions{
	Secrets: []admin.Secret{{
		Name: "pin",
		Help: "Four digits.",
		Set: func(ctx context.Context, id, value string) error {
			return doors.SetPIN(ctx, id, value) // gorf.Invalid is shown beside the field
		},
	}},
})
```

`Set` is called once the object itself is saved, and only if something was
typed.

## Switching it off

Where a project runs live, the admin may be something to leave out: on
the machines that face the internet, say, while one behind a VPN keeps it.
The environment does that, with no change to the code:

```bash
GORF_ADMIN=false ./shop
```

A disabled admin has no pages, no API and no login: every address under
its path is a 404, as if it had never been added. The rest of the project
is untouched. The name is gorf's own, the same in every project, and the
value is a boolean; `admin.Options{Disabled: true}` does the same from
the code. The browsable API has a switch of its own,
[`GORF_BROWSABLE_API`](browse.md#the-admin-the-browsable-api-or-both).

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
| `Disabled` | Leaves the admin out; the browsable API has [its own switch](browse.md#the-admin-the-browsable-api-or-both) |
| `Browse` | The [browsable API](browse.md) the admin comes with: its `Path` and `Disabled` |

| `admin.ModelOptions` | |
| --- | --- |
| `Name` | The model's name on the pages; its type name unless set |
| `ListFields` | The columns of the list; the first plain fields unless set |
| `SearchFields` | What the search box looks through; the text fields unless set |
| `TextFields` | Fields drawn as text areas, as those tagged `gorf:"text"` are; for a model that cannot be tagged |
| `PageSize` | Objects on a page of the list; 25 unless set |
| `Permission` | The model's name in permissions; its name in lower case unless set |
| `Choices` | A fixed set of values for a field: boxes to tick for a list, a menu for a text |
| `Secrets` | Values the form takes and never shows, such as a [password](#groups-and-permissions) |

## Working on the pages

The source is in `admin/ui` (React, TypeScript, Vite), where the
browsable API's page is too, under `src/browse`. `just admin` builds both
into `admin/dist`, which is committed; CI builds it again and fails if
the two differ. `just admin-dev` serves the pages with hot reload against
a project running on `localhost:8080`.
