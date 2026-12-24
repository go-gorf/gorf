# The admin

Package `admin` is an app that gives every model you register pages to
list, search, sort, create, edit and delete its objects.

![The admin's list of todos](img/admin.png)

```go
site := admin.New(admin.Options{Title: "Shop admin"})
admin.Register(site, productRepo)
admin.Register(site, orderRepo, admin.ModelOptions{
	ListFields: []string{"id", "customer", "total", "created_at"},
})

project, err := gorf.New(settings, catalogue, orders, site)
```

The pages are at `/admin`. Forms are drawn from the model's own fields:
a checkbox for a `bool`, a number for an `int`, read-only fields shown and
not editable, and validation errors beside the field they are about.

## Who may use it

Only staff: users with an `IsStaff` method that says yes.

```go
func (u *Account) IsStaff() bool { return u.Staff }
```

A user type without that method is never staff. To decide another way, set
`Options.Permissions`.

The page asks for an access token and sends it as a bearer token, so the
project needs an authenticator that understands it, such as
[`auth.JWT`](auth.md#jwt). The token is kept for the browser tab only.

The page itself holds no data; everything it shows comes from its API at
`/admin/api`, which the permissions guard and which is left out of the
project's OpenAPI document.

## Options

| `admin.Options` | |
| --- | --- |
| `Title` | Shown at the top of the pages; "Admin" unless set |
| `Path` | Where the site is served; `/admin` unless set |
| `Permissions` | Who may use it; staff unless set |

| `admin.ModelOptions` | |
| --- | --- |
| `Name` | The model's name on the pages; its type name unless set |
| `ListFields` | The columns of the list; the first plain fields unless set |
| `SearchFields` | What the search box looks through; the text fields unless set |
| `PageSize` | Objects on a page of the list; 25 unless set |
