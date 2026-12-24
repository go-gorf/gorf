package gorf

import (
	"github.com/gin-gonic/gin"
)

// User is whoever sent a request.
type User interface {
	ID() string
}

// Named is a user with a name to show people, such as an email address.
// It is optional: a user without one is shown by ID.
type Named interface {
	Username() string
}

// Username is the name to show for a user: its Username if it has one
// that is not empty, and its ID otherwise.
func Username(user User) string {
	if named, ok := user.(Named); ok {
		if name := named.Username(); name != "" {
			return name
		}
	}
	return user.ID()
}

// Authenticator finds out who sent a request. It returns nil and no error
// when the request carries nothing it understands, so that another
// authenticator can try, and an error when it carries credentials that
// are wrong.
type Authenticator interface {
	Authenticate(c *gin.Context) (User, error)
}

const userKey = "gorf.user"

// SetUser records who sent the request.
func SetUser(c *gin.Context, user User) { c.Set(userKey, user) }

// CurrentUser returns who sent the request, and false if nobody is signed in.
func CurrentUser(c *gin.Context) (User, bool) {
	value, ok := c.Get(userKey)
	if !ok {
		return nil, false
	}
	user, ok := value.(User)
	return user, ok && user != nil
}

// Authentication is middleware that tries each authenticator in turn and
// records the first user found. A request whose credentials every
// authenticator that understood them refused ends with a 401, with the
// first one's reason, unless they came from the sign-in cookie, which is
// then left unread. A request with no credentials goes on without a
// user: whether that is allowed is for a Permission to say.
//
// One authenticator refusing does not end the request, because two may
// read the same header: a project's own tokens and an outside provider's
// are both bearer tokens, and each refuses the other's.
//
// Everything about one request is kept in its own gin.Context, never on
// the authenticator, which is shared by all requests.
func Authentication(authenticators ...Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		var refused error
		for _, a := range authenticators {
			user, err := a.Authenticate(c)
			if err != nil {
				if refused == nil {
					refused = err
				}
				continue
			}
			if user != nil {
				SetUser(c, user)
				c.Next()
				return
			}
		}
		if refused != nil && !forgetCookie(c) {
			Fail(c, refused)
			return
		}
		c.Next()
	}
}

// Action is what a request does to a resource.
type Action string

// The actions of a ViewSet.
const (
	ActionList     Action = "list"
	ActionCreate   Action = "create"
	ActionRetrieve Action = "retrieve"
	ActionUpdate   Action = "update"
	ActionDelete   Action = "delete"
)

// ReadOnly reports whether the action changes nothing.
func (a Action) ReadOnly() bool { return a == ActionList || a == ActionRetrieve }

// Permission decides whether a request may do an action. It returns nil
// to allow it, and otherwise the error to answer with, usually
// Unauthorized or Forbidden.
type Permission func(c *gin.Context, action Action) error

// AllowAny lets every request through.
func AllowAny(*gin.Context, Action) error { return nil }

// IsAuthenticated lets a request through only if someone is signed in.
func IsAuthenticated(c *gin.Context, _ Action) error {
	if _, ok := CurrentUser(c); !ok {
		return Unauthorized("authentication required")
	}
	return nil
}

// IsAuthenticatedOrReadOnly lets anyone read and only the signed-in change.
func IsAuthenticatedOrReadOnly(c *gin.Context, action Action) error {
	if action.ReadOnly() {
		return nil
	}
	return IsAuthenticated(c, action)
}

// Require is middleware that applies permissions to plain Gin routes, the
// ones that are not part of a ViewSet.
func Require(action Action, permissions ...Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, permission := range permissions {
			if err := permission(c, action); err != nil {
				Fail(c, err)
				return
			}
		}
		c.Next()
	}
}
