# Changelog

Notable changes to gorf. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/).

## Unreleased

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
