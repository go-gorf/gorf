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

### JWT

Package `auth` checks the bearer token of a request.

With a secret this server shares with whoever signs the tokens:

```go
tokens, err := auth.NewHMAC([]byte(os.Getenv("SECRET_KEY")))
```

With the keys an identity provider publishes (JWKS), which are fetched once
and kept:

```go
tokens, err := auth.NewJWKS(ctx, "https://issuer.example.com/.well-known/jwks.json")
tokens.Issuer = "https://issuer.example.com/"
tokens.Audience = "my-api"
```

A token must be signed with a method the authenticator expects and must
have an expiry. Set `Issuer` and `Audience` to check those as well.

The user is a `*auth.TokenUser`, known by the token's subject. To use your
own users, set `LoadUser`:

```go
tokens.LoadUser = func(ctx context.Context, claims jwt.MapClaims) (gorf.User, error) {
	subject, _ := claims.GetSubject()
	return users.Find(ctx, subject) // gorf.ErrNotFound is answered 401
}
```

### Amazon Cognito

```go
tokens, err := cognito.NewJWT(ctx, "eu-north-1", userPoolID)
login, err := cognito.NewApp(ctx, "eu-north-1", clientID)

project, err := gorf.New(gorf.Settings{
	Authenticators: []gorf.Authenticator{tokens},
}, login)
```

The app serves `POST /auth/login`, which takes `email` and `password` and
answers with the user pool's tokens. A wrong password and an unknown email
are answered alike.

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
