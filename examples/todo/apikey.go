package main

import (
	"crypto/subtle"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// apiKeys is a custom authenticator: it signs a request in by the key in
// its X-API-Key header. It is here to copy from. Anything with this one
// method is a gorf.Authenticator, so a session cookie, a client
// certificate or a signature of your own all fit the same way.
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
