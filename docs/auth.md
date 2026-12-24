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
Django does. This is what `gorf startproject` sets up.

```go
tokens, err := auth.NewHMAC(auth.Secret()) // GORF_SECRET: at least 32 bytes, kept out of the repository
users, err := local.New(db, tokens)

project, err := gorf.New(gorf.Settings{
	Authenticators: []gorf.Authenticator{tokens},
	Apps:           []gorf.App{users},
})
```

`db` is a GORM database. To keep the users in DynamoDB, or in a store of
your own, give the app two repositories with `local.NewWith`; see
[choosing a store](stores.md#users-in-either).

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

`auth.Secret()` returns the secret in `GORF_SECRET` or, if there is none,
one made up for this run, and says so in the log. That is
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
	Apps:           []gorf.App{login},
})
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
client certificate, a signature of your own. This one signs a script in by an
API key:

```go
// apiKeys signs a request in by the key in its X-API-Key header.
type apiKeys map[string]gorf.User

// machine is the user behind an API key: a script or another service.
type machine string

func (m machine) ID() string { return string(m) }

// Authenticate implements gorf.Authenticator. The three answers are the
// whole contract:
//
//   - nil, nil: the request carries nothing for this authenticator, so
//     the next one is tried;
//   - nil and an error: it carries a key and the key is wrong, so the
//     request is refused;
//   - a user: the request is theirs.
func (keys apiKeys) Authenticate(c *gin.Context) (gorf.User, error) {
	sent := c.GetHeader("X-API-Key")
	if sent == "" {
		return nil, nil
	}
	var found gorf.User
	for key, user := range keys {
		// Compared in constant time, and against every key, so that how
		// long an answer takes says nothing about the keys.
		if subtle.ConstantTimeCompare([]byte(sent), []byte(key)) == 1 {
			found = user
		}
	}
	if found == nil {
		return nil, gorf.Unauthorized("unknown API key")
	}
	return found, nil
}
```

```go
gorf.Settings{Authenticators: []gorf.Authenticator{tokens, apiKeys{key: machine("script")}}}
```

A user is anything with an `ID() string`. Give yours a `Username() string`
too and that is what people are shown, in the admin's greeting for one;
`gorf.Username(user)` returns it, or the ID where there is none. Local
users are shown by their email, and a token's user by its `email` or
`preferred_username` claim.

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
| `gorf.ModelPermissions("todo")` | Users who hold `view_todo`, `add_todo`, `change_todo` or `delete_todo`, whichever the action needs |
| `gorf.HasPerm("publish_todo")` | Users who hold that one permission |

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

## Groups and permissions

For deciding who may do what by name, as Django does, the
[users app](#local-users) gives every user permissions and groups.

A permission is a name. Each model has four, named as Django names them:
`view_todo`, `add_todo`, `change_todo` and `delete_todo`. A group is a set
of permissions with a name, such as "editors": a role. A user holds the
permissions given to them alone and those of every group they are in.

| On a user | Means |
| --- | --- |
| `Active` | May sign in at all. Without it nothing else counts |
| `Staff` | May sign in to the admin |
| `Superuser` | Holds every permission |
| `Groups` | The groups they are in, by name |
| `Permissions` | Permissions of their own, on top of the groups' |

`gorf.ModelPermissions` guards a resource with them, like Django REST
framework's `DjangoModelPermissions`:

```go
&gorf.ViewSet[Todo]{
	Repo:        repo,
	Permissions: []gorf.Permission{gorf.ModelPermissions("todo")},
}
```

Listing and retrieving then need `view_todo`, creating `add_todo`,
updating `change_todo` and deleting `delete_todo`. Someone not signed in
gets a 401, and someone without the permission a 403 that names it.

A permission need not belong to a model. Make up a name, give it to a
group, and ask for it:

```go
r.POST("/todos/:id/publish", gorf.Require(gorf.ActionUpdate, gorf.HasPerm("publish_todo")), publish)
```

In your own code, ask the user:

```go
if user, ok := gorf.CurrentUser(c); ok {
	if holder, ok := user.(gorf.PermissionHolder); ok && holder.HasPerm("change_todo") {
		// ...
	}
}
```

Groups are made and filled [in the admin](admin.md#groups-and-permissions),
from the [command line](cli.md#gorf-creategroup), or in Go:

```go
users.CreateGroup(ctx, "editors", "view_todo", "add_todo", "change_todo")
users.AddToGroup(ctx, "maria@example.com", "editors")
```

A change holds from the next request on: what a user may do is read from
the database each time, not from their token, so nobody has to sign in
again and a permission taken away is gone at once.

Two things differ from Django. The names carry no app label (`view_todo`,
not `todos.view_todo`), and they are not rows in a table of their own: a
group simply lists the names it gives.

### Users who sign in somewhere else

Who someone is and what they may do are separate questions. A provider
such as Cognito or Google answers the first; the second is still answered
here. `Accept` gives everyone who signs in with a provider's tokens a user
in your database, so that groups and permissions work for them exactly as
for users with a password:

```go
google, err := oidc.New(ctx, "https://accounts.google.com", clientID)
// ...
users.Accept(google, local.External{})

gorf.Settings{Authenticators: []gorf.Authenticator{tokens, google}}
```

The first time someone signs in, a user is made for them, known by the
token's issuer and subject. It has no password, is not staff and is in no
group until someone says otherwise in the admin. From then on:

- Making the user inactive here shuts them out, whatever the provider says.
- They are never joined to an existing user who has the same email. If
  they were, signing up at a provider with someone else's address would
  be a way into that person's account.
- With both authenticators in the settings, people with a password and
  people from the provider use the same API side by side.

A provider that says which groups a user is in can keep them in step. Name
the claim, and at each request the user is put in the groups here that
have those names and taken out of the others:

```go
cognitoTokens, err := cognito.NewJWT(ctx, region, userPool, clientID)
// ...
users.Accept(cognitoTokens, local.External{GroupsClaim: "cognito:groups"})
```

Only groups that already exist here are used; what each may do is still
decided here. Leave `GroupsClaim` out to manage the groups in the admin
instead. Use one or the other: with the claim set, a change made by hand
lasts until that user's next request.
