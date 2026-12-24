# Changelog

Notable changes to gorf. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/).

## Unreleased

## 0.1.0

A rewrite. See [Migrating from v0.0.x](https://go-gorf.github.io/gorf/migrating/).

### Added

- `gorf.ViewSet[T]`: a REST resource from a model, with validation,
  read-only fields, permissions, pagination, filtering, search and ordering.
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
- `admin`: pages to manage every registered model, with a sign-in page.
  A React app that is compiled into the program.
- `gorf init`, `gorf app` and `gorf run`, with the templates built in. A
  new project has users, the admin and a first test.
- A logo.
- A guide at https://go-gorf.github.io/gorf/.

### Changed

- A project is a value built with `gorf.New`; the package variables `Apps`,
  `Settings` and `DB` are gone.
- One module instead of five, and one repository instead of nine: `auth`,
  `admin`, `gorf-cli` and the templates are packages here.
- Errors are answered as `{"status", "message", "fields"}`.
- Go 1.26 or later is needed.

### Fixed

- The auth middleware kept the token of a request on a value shared by all
  requests, so two at once could be answered as each other.
- An invalid token could reach a nil pointer instead of a 401.
- `First` in the GORM backend passed its conditions as one value.
- A user that was not found was treated as found.

### Removed

- The DynamoDB backend, which stored nothing.

## 0.0.14 (2023-06-18)

- Database interface: add `GetUser`.
- Update the auth example.
