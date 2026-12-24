package gorf_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

type caller string

func (n caller) ID() string { return string(n) }

// bearer knows one token, "good", and refuses any other.
type bearer struct{}

func (bearer) Authenticate(c *gin.Context) (gorf.User, error) {
	switch c.GetHeader("Authorization") {
	case "":
		return nil, nil
	case "Bearer good":
		return caller("maria"), nil
	}
	return nil, gorf.Unauthorized("invalid or expired token")
}

// whoami builds a project with one route that says who is asking, and
// one that only someone signed in may change.
func whoami(t *testing.T, settings gorf.Settings) *gorf.Project {
	t.Helper()
	gin.SetMode(gin.TestMode)
	settings.Authenticators = []gorf.Authenticator{bearer{}}
	who := func(c *gin.Context) {
		name := ""
		if user, ok := gorf.CurrentUser(c); ok {
			name = user.ID()
		}
		c.String(http.StatusOK, name)
	}
	app := &gorf.BaseApp{Title: "who", RoutesFunc: func(r *gorf.Router) {
		r.GET("/who", who)
		r.POST("/who", who)
	}}
	p, err := gorf.New(settings, app)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func asked(p *gorf.Project, method string, headers map[string]string) (int, string) {
	req := httptest.NewRequest(method, "/who", nil)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func TestTheSignInCookieIsReadAsAToken(t *testing.T) {
	p := whoami(t, gorf.Settings{})
	cookie := gorf.SessionCookie + "=good"

	for name, c := range map[string]struct {
		method  string
		headers map[string]string
		status  int
		user    string
	}{
		"a link in the browser":             {"GET", map[string]string{"Cookie": cookie}, 200, "maria"},
		"a change from the project's pages": {"POST", map[string]string{"Cookie": cookie, "Sec-Fetch-Site": "same-origin"}, 200, "maria"},
		// Another site can have the browser send the cookie; it is not believed.
		"a change another site asks for": {"POST", map[string]string{"Cookie": cookie, "Sec-Fetch-Site": "cross-site"}, 200, ""},
		// A cookie that has run out is sent with every request, the
		// sign-in page's too: it is nobody, not an error.
		"a cookie that has run out": {"GET", map[string]string{"Cookie": gorf.SessionCookie + "=old"}, 200, ""},
		// A header is what the client chose to send, and is answered as before.
		"a wrong header":              {"GET", map[string]string{"Authorization": "Bearer old"}, 401, ""},
		"a header beside a cookie":    {"GET", map[string]string{"Authorization": "Bearer old", "Cookie": cookie}, 401, ""},
		"nothing at all":              {"GET", nil, 200, ""},
		"a good header and no cookie": {"GET", map[string]string{"Authorization": "Bearer good"}, 200, "maria"},
	} {
		status, user := asked(p, c.method, c.headers)
		if status != c.status || (status == 200 && user != c.user) {
			t.Errorf("%s: got %d %q, want %d %q", name, status, user, c.status, c.user)
		}
	}
}

func TestTheSignInCookieCanBeSwitchedOff(t *testing.T) {
	p := whoami(t, gorf.Settings{DisableSessionCookie: true})
	if status, user := asked(p, "GET", map[string]string{"Cookie": gorf.SessionCookie + "=good"}); status != 200 || user != "" {
		t.Errorf("the cookie was read: %d %q", status, user)
	}
}
