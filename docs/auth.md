# Authentication and permissions

Gorf keeps two questions apart, as Django REST framework does:

- **Authentication** finds out who sent a request.
- **Permissions** decide whether they may do what they ask.

## Authentication

An `Authenticator` looks at a request and returns the user:

```go
type Authenticator interface {
	Authenticate(c *gin.Context) (User, error)
}
```

It returns `nil, nil` for a request that carries nothing it understands,
and an error for credentials that are wrong. The project tries each of
`Settings.Authenticators` in turn. A request with no credentials goes on
without a user; whether that is allowed is for a permission to say.

In a handler:

```go
user, signedIn := gorf.CurrentUser(c)
```

There are four ways to sign requests in, and they can be combined:

| | Users are kept | Package |
| --- | --- | --- |
| [Local users](#local-users) | In your own database, with hashed passwords | `auth/local` |
| [OpenID Connect](#openid-connect) | At Google, Auth0, Keycloak, Okta, Entra, ... | `auth/oidc` |
| [Amazon Cognito](#amazon-cognito) | In a Cognito user pool | `auth/cognito` |
| [Your own](#your-own-authenticator) | Wherever you like | a type with one method |

### Local users

Package `local` is an app that keeps users in the project's database, as
Django does. This is what `gorf init` sets up.

```go
tokens, err := auth.NewHMAC(secret) // at least 32 bytes, kept out of the repository
users, err := local.New(db, tokens)

project, err := gorf.New(gorf.Settings{
	Authenticators: []gorf.Authenticator{tokens},
}, users)
```

| Route | |
| --- | --- |
| `POST /auth/login` | Takes `email` and `password`, answers with a `token` |
| `GET /auth/me` | The signed-in user |
| `POST /auth/password` | Takes `current` and `new`; changes the user's own password |

In a handler the user is a `*local.User`, with `Email`, `Name`, `Staff`,
`Superuser` and `Active`. Staff may use the admin; a superuser is staff
who runs the project.

```go
user, err := users.CreateUser(ctx, "maria@example.com", password, false)
err = users.SetPassword(ctx, "maria@example.com", newPassword)
password, err := users.EnsureAdmin(ctx, "admin@example.com") // only if there are no users yet
```

From a terminal, `gorf createuser <email> [--staff]`,
`gorf createsuperuser <email>` and `gorf changepassword <email>` do the
same; see [the gorf command](cli.md#gorf-createuser).

- Passwords are hashed with bcrypt and never leave the server; they are 8
  to 72 bytes long.
- A wrong password and an unknown email are answered alike and take as
  long.
- An account that is made inactive is shut out at once, tokens it already
  has included.
- `users.Repo` can be registered with the [admin](admin.md), and
  `users.Login` is what the admin's sign-in page needs.

`auth.SecretOr(os.Getenv("SECRET"))` returns the configured secret or, if
there is none, one made up for this run, and says so in the log. That is
for development: with a made-up secret every sign-in ends when the
program stops.

### OpenID Connect

Package `oidc` accepts the tokens of any OpenID Connect provider. The
provider says where its keys are, so its address is all that is needed:

```go
tokens, err := oidc.New(ctx, "https://accounts.google.com", clientID)
```

Each token's signature, expiry, issuer and audience are checked. The
audience is who the token was made for, usually your application's client
id; leave it empty only for a provider whose tokens carry none, since
without it a token the provider signed for another application is
accepted too.

The user is a `*auth.TokenUser`, known by the token's subject. To use
your own users, set `LoadUser`:

```go
tokens.LoadUser = func(ctx context.Context, claims jwt.MapClaims) (gorf.User, error) {
	subject, _ := claims.GetSubject()
	return accounts.Find(ctx, subject) // gorf.ErrNotFound is answered 401
}
```

### Amazon Cognito

A user pool is an OpenID Connect provider, and `cognito.NewJWT` is
`oidc.New` with the pool's address:

```go
tokens, err := cognito.NewJWT(ctx, "eu-north-1", userPoolID, clientID)
login, err := cognito.NewApp(ctx, "eu-north-1", clientID)

project, err := gorf.New(gorf.Settings{
	Authenticators: []gorf.Authenticator{tokens},
}, login)
```

With a client id only the pool's id tokens for that client are accepted;
with an empty one, its access tokens, which name no audience. The app
serves `POST /auth/login`, which takes `email` and `password` and answers
with the pool's tokens.

### JWT

Underneath all three is `auth.JWT`, which checks a bearer token and can
be used alone.

```go
tokens, err := auth.NewHMAC(secret)                  // a secret shared with whoever signs
tokens, err := auth.NewJWKS(ctx, "https://issuer.example.com/.well-known/jwks.json")
tokens.Issuer = "https://issuer.example.com/"
tokens.Audience = "my-api"
```

A token must be signed with a method the authenticator expects and must
have an expiry. With a secret, `tokens.Sign(claims, validFor)` makes one.

### Your own authenticator

Anything with an `Authenticate` method will do: a session cookie, a
client certificate, a signature of your own. This one, from the example
project, signs a script in by an API key:

```go title="examples/todo/apikey.go"
--8<-- "examples/todo/apikey.go:10:"
```

```go
gorf.Settings{Authenticators: []gorf.Authenticator{tokens, apiKeys{key: machine("script")}}}
```

## Permissions

A permission is a function that allows an action or says why not:

```go
type Permission func(c *gin.Context, action Action) error
```

| Permission | Allows |
| --- | --- |
| `gorf.AllowAny` | Everyone |
| `gorf.IsAuthenticated` | Signed-in users |
| `gorf.IsAuthenticatedOrReadOnly` | Everyone to read, signed-in users to change |
| `admin.IsStaff` | Users whose `IsStaff()` says yes |

On a ViewSet:

```go
&gorf.ViewSet[Todo]{
	Repo:        repo,
	Permissions: []gorf.Permission{gorf.IsAuthenticatedOrReadOnly},
}
```

On a plain route:

```go
r.GET("/me", gorf.Require(gorf.ActionRetrieve, gorf.IsAuthenticated), me)
```

Your own is a few lines:

```go
func IsEditor(c *gin.Context, action gorf.Action) error {
	user, ok := gorf.CurrentUser(c)
	if !ok {
		return gorf.Unauthorized("authentication required")
	}
	if action.ReadOnly() || user.(*Account).Editor {
		return nil
	}
	return gorf.Forbidden("only editors may change this")
}
```
