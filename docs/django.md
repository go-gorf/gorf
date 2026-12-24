# Coming from Django

gorf is written for people who know Django and Django REST framework and
want the same way of working in Go. The ideas and, where they fit, the
names are Django's. This page says where to find each thing.

## Commands

| Django | gorf |
| --- | --- |
| `django-admin startproject shop` | `gorf startproject shop` |
| `manage.py startapp orders` | `gorf startapp orders` |
| `manage.py runserver` | `gorf runserver` |
| `manage.py createsuperuser` | `gorf createsuperuser tom@example.com` |
| `manage.py changepassword` | `gorf changepassword tom@example.com` |
| `manage.py test` | `go test ./...` |
| `manage.py migrate` | Nothing to run: each app brings its tables up to date when the project starts |

The names are Django's on purpose. There are also `gorf createuser`,
`gorf creategroup` and `gorf addtogroup`; see [The gorf command](cli.md).

## Projects and apps

| Django | gorf |
| --- | --- |
| `settings.py` | `gorf.Settings`, in `settings.go` |
| A project | `gorf.New(settings)` |
| `INSTALLED_APPS` | `Apps` in the settings |
| `SECRET_KEY` | `GORF_SECRET` in the environment, read by `auth.Secret()` |
| An app | A package with a type that has `Name`, `Setup` and `Routes` |
| `urls.py` | The app's `Routes` method |
| `settings.py` | `gorf.Settings`, and [settings of your own](apps.md#your-own-settings) read with `gorf.LoadEnv` |
| `MIDDLEWARE` | `Settings.Middleware` |
| `AUTHENTICATION_BACKENDS`, `DEFAULT_AUTHENTICATION_CLASSES` | `Settings.Authenticators` |

## Models and the API

| Django and REST framework | gorf |
| --- | --- |
| A model in `models.py` | A Go struct that embeds `gormi.Model` |
| The ORM | [GORM](https://gorm.io), behind `gorf.Repository[T]`; or [DynamoDB](stores.md) behind the same |
| A `ModelSerializer` | The struct's own tags: `json` names a field, `binding:"required"` validates it, `gorf:"readonly"` keeps clients from setting it |
| `Meta.fields`, `exclude`, `read_only_fields`, `write_only` | `Fields`, `Exclude`, `ReadOnly`, `WriteOnly` on a [`gorf.Serializer`](viewsets.md#serializers) |
| `SerializerMethodField`, `validate()` | The serializer's `Computed` and `Validate` |
| `get_queryset()` | [`Scope`](viewsets.md#scope) on a ViewSet |
| A custom queryset or manager, `select_related`, `prefetch_related` | [`With`](control.md#a-repository-over-your-own-query) on a GORM repository |
| `Model.objects` for anything else, `transaction.atomic`, raw SQL | [`DB`](control.md#gorm-itself) on a GORM repository: GORM itself |
| `ModelViewSet` | `gorf.ViewSet[T]` |
| The browsable API | [Comes with the admin](browse.md) |
| A router's `register` | `viewset.Register(r, "/todos")` |
| `pagination_class`, `search_fields`, `ordering_fields`, `filterset_fields` | `PageSize`, `SearchFields`, `OrderFields`, `FilterFields` on the ViewSet |
| `ValidationError`, `NotFound`, `PermissionDenied` | `gorf.Invalid`, `gorf.ErrNotFound`, `gorf.Forbidden` |
| drf-spectacular | Built in: `/openapi.json` and `/docs` |

## Users and permissions

| Django | gorf |
| --- | --- |
| `django.contrib.auth` | The package `auth/local` |
| `User` | `local.User` |
| `is_active`, `is_staff`, `is_superuser` | `Active`, `Staff`, `Superuser` |
| `Group` | `local.Group` |
| `view_todo`, `add_todo`, `change_todo`, `delete_todo` | The same names |
| `user.has_perm("todos.change_todo")` | `user.HasPerm("change_todo")` |
| `permission_classes` | `ViewSet.Permissions` |
| `AllowAny`, `IsAuthenticated`, `IsAuthenticatedOrReadOnly` | `gorf.AllowAny`, `gorf.IsAuthenticated`, `gorf.IsAuthenticatedOrReadOnly` |
| `DjangoModelPermissions` | `gorf.ModelPermissions("todo")` |
| `IsAdminUser` | `admin.IsStaff` |
| `request.user` | `gorf.CurrentUser(c)` |
| Sign-in with Google and the like (django-allauth) | `auth/oidc` and `auth/cognito`, with `users.Accept` to give those people a user here |

## The admin

| Django | gorf |
| --- | --- |
| `admin.site.register(Todo)` | `admin.Register(site, todoRepo)` |
| A `ModelAdmin` | `admin.ModelOptions` |
| `list_display`, `search_fields`, `list_per_page` | `ListFields`, `SearchFields`, `PageSize` |
| `site_header` | `Options.Title` |
| Users and groups in the admin | `users.Admin(site)` |
| Staff see what their permissions allow | The same |

## What is different

- **No global state.** There is no settings module that everything
  imports and no registry of apps. A project is a value; two can live in
  one program, which is what makes tests simple.
- **No migration files.** GORM adds missing tables and columns when the
  project starts. It never drops or rewrites a column: for that, use a
  migration tool of your choice.
- **No templates and no sessions.** gorf serves an API. Users sign in for
  a token and send it with each request.
- **Permissions have no app label**: `view_todo`, not `todos.view_todo`.
  And they are not rows of their own; a group lists the names it gives.
- **A serializer is optional.** The struct and its tags say what a
  serializer class usually would, checked by the compiler. A
  `gorf.Serializer` is added only where they are not enough. There are no
  nested serializers: a model that holds another is shown as its JSON is.
- **The admin is a React app** compiled into your program, laid out as
  Django's is: the site's name and who is signed in across the top, the
  way back under it, the models down the left, "Select todo to change",
  "Delete selected", filters on a list and the three Save buttons.
  It does not yet have actions of your own, inlines, a date hierarchy or
  a history of changes.
