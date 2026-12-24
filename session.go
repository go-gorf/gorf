package gorf

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// SessionCookie is the name of the cookie that carries a sign-in from
// one of gorf's pages to another: sign in to the admin, and the browsable
// API knows you, as Django REST framework's does. The pages set it, with
// the token they were given, for as long as the browser is open.
const SessionCookie = "gorf_token"

const fromCookieKey = "gorf.from-cookie"

// crossOrigin tells a request another site had the browser make from one
// the user made here. Such a request carries the cookie too, so the
// cookie is not believed on it.
var crossOrigin = http.NewCrossOriginProtection()

// sessionCookie is middleware that reads the sign-in cookie: a request
// with no Authorization header of its own is given the cookie's token as
// one, so every authenticator reads it as it reads any other token. The
// cookie is left unread on a request that changes something and comes
// from another site.
func sessionCookie() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") != "" {
			return
		}
		cookie, err := c.Request.Cookie(SessionCookie)
		if err != nil || cookie.Value == "" || crossOrigin.Check(c.Request) != nil {
			return
		}
		c.Request.Header.Set("Authorization", "Bearer "+cookie.Value)
		c.Set(fromCookieKey, true)
	}
}

// forgetCookie undoes sessionCookie for a token that was refused. A
// browser sends a cookie with every request, the sign-in page's too, so a
// token that has run out must not be answered with 401 as a wrong header
// is: nobody could sign in again. The request goes on as nobody's, and
// the page that set the cookie clears it. It reports whether the
// request's token came from the cookie.
func forgetCookie(c *gin.Context) bool {
	if !c.GetBool(fromCookieKey) {
		return false
	}
	c.Request.Header.Del("Authorization")
	return true
}
