# Changelog

Notable changes to gorf. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/).

## Unreleased

## 0.5.0

- A way past the stores for those who want the database itself. A GORM
  repository gives its `*gorm.DB` with `DB(ctx)`, and `With(scopes...)`
  returns a repository over a query of your own, a join, a preload, a
  condition, which a ViewSet and the admin serve like any other. A
  DynamoDB repository gives its `Client()` and `Table()`, an object's
  `Key(id)` and `Item(obj)`, and turns the SDK's items into `Objects`,
  so a query on an index of your own runs beside it. The guide has a
  page for it, "Taking control".
- A second example, `examples/todo_database`, is the to-do API written
  with those: todos with tags, an inbox over a query of its own, a
  report, and transactions. The first example is now
  `examples/todo_simple`.
- One sign-in for gorf's pages, as in Django REST framework: whoever is
  signed in to the admin is signed in to the browsable API, and a plain
  link to the API knows them too. The pages keep the token in a cookie,
  `gorf_token`, which is believed only on requests from the project's own
  pages. `gorf.Settings.DisableSessionCookie` switches it off.
- Changed: the browsable API comes with the admin. Package `browse` is
  gone: a project with the admin has the browsable API, which signs in
  with the admin's `Login`. Each has a switch of its own,
  `GORF_ADMIN` and `GORF_BROWSABLE_API` in the environment or
  `admin.Options.Disabled` and `admin.Options.Browse.Disabled` in the
  code, so a project can have either one or both.
- Changed: the browsable API's page is a React app, part of the admin's
  and with its looks, and has the admin's switch for light and dark. It
  is still compiled into the program.
- Changed: a project's apps are in its settings, `gorf.Settings.Apps`,
  as `INSTALLED_APPS` are in Django, and a project keeps its settings in
  `settings.go`: `gorf startproject` writes that in place of
  `project.go`. Apps given to `gorf.New` beside the settings come after
  them.
- Changed: the settings that differ from one machine to the next have
  names that are gorf's own, and gorf reads them itself: `GORF_ADDR`,
  `GORF_SECRET` (through `auth.Secret()`, which replaces
  `auth.SecretOr`), and the booleans `GORF_ADMIN` and
  `GORF_BROWSABLE_API`. A new project no longer reads `ADDR`, `SECRET`
  or `ADMIN=off`.
- Changed: the example is a to-do API and no more: one app, kept in
  SQLite, with users, the admin and the browsable API. Its lists app,
  its DynamoDB and outside sign-in switches, its API key and its own
  environment variables are gone.
- The admin and the browsable API have a footer.

## 0.4.0

- A string tagged `gorf:"text"` holds long text: the admin and the
  browsable API draw a text area for it from the start
  (`admin.ModelOptions.TextFields` does the same for a model that cannot
  be tagged). To a client it is still a string.
- `ViewSet.Scope` narrows what a request can see, as `get_queryset` does
  in Django REST framework: its filters are added to every list, and an
  object outside them is not found.
- The example shows most of gorf: a second app whose lists are for their
  owners, model permissions from groups, a route that is no ViewSet,
  settings of an app's own, seed data, sign-in at an outside provider,
  and SQLite or DynamoDB behind the same apps. The tutorial walks
  through it.
- A project chooses its store: package `dynamo` keeps models in Amazon
  DynamoDB, beside `gormi` for GORM. It has ids of its own, fields held
  unique (`gorf:"unique"`), a helper that makes a table for DynamoDB
  Local, and `dynamo.NewMemory()` for tests.
- Changed: `Repository.List` returns a `gorf.Listing`: the objects, their total, or
  -1 from a store that does not count, and the cursor of the next page.
  A store says what it can do with `Abilities`; a ViewSet over one that
  pages by cursor takes `?cursor=` and leaves `count` out, and one that
  asks for search or sorting the store lacks stops the program at start.
  `gorf.Page.Count` is a pointer for that reason.
- `gorf startproject --store dynamodb` and `gorf startapp --store dynamodb`
  write a project and an app that keep their data in DynamoDB.
- The users app keeps its users in any store: `local.NewWith(local.Stores{...}, tokens)`.
  `local.New(db, tokens)` is as before.
- The admin follows the store: no count and no sortable columns where the
  store has none, and "Next" by cursor.
- A browsable API, as Django REST framework has: package `browse`. A
  route opened in a browser is a page that shows its reply and has a form
  for each of its other methods; clients still get JSON. The todo example
  has it.
- An app can bring middleware of its own, with a `Middleware` method
  (`gorf.WithMiddleware`).
- The admin sets and changes users' passwords: a user's page has a
  Password field, kept only as a hash. A model of your own can take such
  values with `admin.ModelOptions.Secrets`.
- Changed: the admin's pages have addresses of their own, `/admin/todo/3`
  in place of `/admin#/todo/3`. A model cannot be named `api` or `assets`.
- Fixed: every click on a link in the admin loaded the whole page again.
- `Router.Fallback` answers the GET requests under a path that no route
  takes, for single-page apps.
- Changed: the admin's list of models is always shown beside the page;
  the button that folded it away is gone. On a narrow screen the list is
  left out and the models are reached from the first page.
- Fixed: the admin greeted a signed-in user by their number ("Welcome,
  1"). It now shows their email. A user type of your own can say what to
  show with a `Username() string` method (`gorf.Named`); without one it
  is shown by ID.
- The admin's pages are tested in a browser with Playwright
  (`just admin-e2e`), in CI too.
- `just install` installs the `gorf` command from a checkout, and
  `just manage` runs a command of the example's.

- The admin's list has one toolbar, with the search box and a switch for
  each filter; "Delete selected" is in a bar that appears once rows are
  ticked, in place of Django's action menu; and the number of objects is
  under the title.
- The admin's forms keep their Save buttons in view while a long form is
  scrolled, show a yes-or-no field in line with the others, and show
  placeholders while a page loads.

## 0.3.0

- Changed: the `gorf` command uses Django's names. `gorf init`, `gorf app`
  and `gorf run` are now `gorf startproject`, `gorf startapp` and
  `gorf runserver`.
- `gorf.Serializer`, an optional say over what a ViewSet shows and takes:
  `Fields`, `Exclude`, `ReadOnly`, `WriteOnly`, `Computed` and `Validate`.
  The example's todos use one.
- The admin's lists can be narrowed by any yes-or-no field; a time is set
  with a date-and-time picker; what just happened is said at the top of
  the page; and the browser tab is titled after the page.

- The admin is laid out as Django's: a bar across the top with the site's
  name, who is signed in and Log out; breadcrumbs; the models down the
  left, with a box to filter them and a way to fold them away; and a
  first page that lists every model with Add and Change.
- A list can delete the rows that are ticked, after asking.
- A form has Save, "Save and add another" and "Save and continue editing".
- Fixed: after the server's secret changed, as when a project without a
  configured secret restarts, the admin showed "invalid or expired token"
  and could not be signed in to again until the browser tab was closed.
- Fixed: a group made in the admin could not be ticked on a user until the
  pages were loaded again.

## 0.2.0

- Groups and permissions in Django's manner. Users hold permissions named
  `view_todo`, `add_todo`, `change_todo` and `delete_todo`, their own and
  those of their groups; `gorf.ModelPermissions`, `gorf.HasPerm` and
  `gorf.PermissionHolder` ask for them.
- `users.Accept` gives everyone who signs in through an outside provider a
  user in the project's database, so groups and permissions work for them
  too, and can follow the provider's own groups.
- The admin shows each member of staff the models and buttons their
  permissions allow, and manages groups, with boxes to tick for
  permissions. `users.Admin(site)` registers users and groups.
  `admin.ModelOptions.Choices` gives any field a fixed set of values.
- `admin.Options.Disabled` leaves the admin out.
- `gorf creategroup` and `gorf addtogroup`.
- Changed: when one authenticator refuses a request the next is still
  asked, so that two kinds of bearer token can be used side by side. A
  request all of them refuse is a 401 as before.
- Changed: `local.User` has `Groups`, `Permissions` and `Subject`. Staff
  who are not superusers now need permissions to see anything in the
  admin.
- The admin is built with Vite 8 and TypeScript 7.
- Fixed: a time written wrongly in a request's body is said to be that,
  where the reply used to call the body invalid JSON.
- More tests: they now run 92% of the code.

## 0.1.0

The first release.

- `gorf.ViewSet[T]`: a REST resource from a model, with validation,
  read-only fields, permissions, pagination, filtering, search and ordering.
- Projects made of apps: `gorf.New(settings, apps...)`, with no global
  state.
- `gorf.Repository[T]`, the interface a store implements, and
  `gormi.Repository[T]` for GORM.
- An OpenAPI 3 document at `/openapi.json` and Swagger UI at `/docs`.
- Authentication and permissions as separate steps: `gorf.Authenticator`,
  `gorf.Permission`, `gorf.IsAuthenticated`, `gorf.IsAuthenticatedOrReadOnly`.
- `auth.JWT`, for tokens signed with a shared secret or with keys published
  as a JWKS.
- `auth/local`: users kept in the project's database with hashed
  passwords, a login, and a route to change one's password.
- `auth/oidc`: sign-in with any OpenID Connect provider; `auth/cognito`
  is built on it.
- `admin`: pages to manage every registered model, with a sign-in page
  and light and dark colours. A React app that is compiled into the
  program.
- `gorf createuser`, `gorf createsuperuser` and `gorf changepassword`, which a project's own
  program takes too.
- `gorf init`, `gorf app` and `gorf run`, with the templates built in. A
  new project has users, the admin and a first test.
- Settings of your own: `Settings.Custom`, read back by type with
  `gorf.SettingsOf[T]`, and `gorf.LoadEnv` to fill a struct from the
  environment.
- Errors are answered as `{"status", "message", "fields"}`.
- A guide at https://go-gorf.github.io/gorf/.

Go 1.26 or later is needed.
