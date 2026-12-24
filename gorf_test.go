package gorf

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

// call sends one request through the project and returns the reply.
func call(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("reply is not JSON: %v: %s", err, w.Body.String())
	}
	return out
}

func TestHealth(t *testing.T) {
	p, err := New(Settings{})
	if err != nil {
		t.Fatal(err)
	}
	w := call(t, p, "GET", "/health", "")
	if w.Code != http.StatusOK || decode(t, w)["status"] != "ok" {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestUnknownRouteIsJSON(t *testing.T) {
	p, _ := New(Settings{})
	w := call(t, p, "GET", "/nothing", "")
	if w.Code != http.StatusNotFound || decode(t, w)["message"] != "no such route" {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestAppsAreSetUpInOrderAndRouted(t *testing.T) {
	var order []string
	app := func(name string) App {
		return &BaseApp{
			Title:     name,
			SetupFunc: func(*Project) error { order = append(order, name); return nil },
			RoutesFunc: func(r *Router) {
				r.GET("/"+name, func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"app": name}) })
			},
		}
	}
	p, err := New(Settings{}, app("one"), app("two"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "one,two" {
		t.Fatalf("set up in order %v", order)
	}
	if w := call(t, p, "GET", "/two", ""); decode(t, w)["app"] != "two" {
		t.Fatalf("got %s", w.Body.String())
	}
	if len(p.Apps()) != 2 {
		t.Fatalf("got %d apps", len(p.Apps()))
	}
}

func TestAppThatCannotBeSetUpFailsTheProject(t *testing.T) {
	broken := &BaseApp{Title: "broken", SetupFunc: func(*Project) error { return errors.New("no database") }}
	_, err := New(Settings{}, broken)
	if err == nil || !strings.Contains(err.Error(), `"broken"`) || !strings.Contains(err.Error(), "no database") {
		t.Fatalf("got %v", err)
	}
}

func TestAppNamesAreUnique(t *testing.T) {
	if _, err := New(Settings{}, &BaseApp{Title: "a"}, &BaseApp{Title: "a"}); err == nil {
		t.Fatal("two apps with one name were accepted")
	}
	if _, err := New(Settings{}, &BaseApp{}); err == nil {
		t.Fatal("an app with no name was accepted")
	}
}

func TestFailHidesUnexpectedErrors(t *testing.T) {
	app := &BaseApp{Title: "a", RoutesFunc: func(r *Router) {
		r.GET("/secret", func(c *gin.Context) { Fail(c, errors.New("password=hunter2")) })
		r.GET("/missing", func(c *gin.Context) { Fail(c, ErrNotFound) })
		r.GET("/denied", func(c *gin.Context) { Fail(c, Forbidden("not yours")) })
		r.GET("/panic", func(c *gin.Context) { panic("boom") })
	}}
	p, _ := New(Settings{}, app)

	w := call(t, p, "GET", "/secret", "")
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "hunter2") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if w := call(t, p, "GET", "/missing", ""); w.Code != http.StatusNotFound {
		t.Fatalf("got %d", w.Code)
	}
	if w := call(t, p, "GET", "/denied", ""); w.Code != http.StatusForbidden || decode(t, w)["message"] != "not yours" {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if w := call(t, p, "GET", "/panic", ""); w.Code != http.StatusInternalServerError || decode(t, w)["status"] != float64(500) {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

type testUser string

func (u testUser) ID() string { return string(u) }

// headerAuth signs in whoever the X-User header names; "bad" is a wrong
// credential.
type headerAuth struct{}

func (headerAuth) Authenticate(c *gin.Context) (User, error) {
	switch name := c.GetHeader("X-User"); name {
	case "":
		return nil, nil
	case "bad":
		return nil, Unauthorized("invalid credentials")
	default:
		return testUser(name), nil
	}
}

func TestAuthenticationAndPermissions(t *testing.T) {
	app := &BaseApp{Title: "a", RoutesFunc: func(r *Router) {
		r.GET("/me", Require(ActionRetrieve, IsAuthenticated), func(c *gin.Context) {
			user, _ := CurrentUser(c)
			c.JSON(http.StatusOK, gin.H{"id": user.ID()})
		})
		r.GET("/open", Require(ActionRetrieve, IsAuthenticatedOrReadOnly), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		r.POST("/open", Require(ActionCreate, IsAuthenticatedOrReadOnly), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	}}
	p, _ := New(Settings{Authenticators: []Authenticator{headerAuth{}}}, app)

	as := func(method, path, user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-User", user)
		w := httptest.NewRecorder()
		p.ServeHTTP(w, req)
		return w
	}
	if w := as("GET", "/me", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("nobody signed in: got %d", w.Code)
	}
	if w := as("GET", "/me", "bad"); w.Code != http.StatusUnauthorized || decode(t, w)["message"] != "invalid credentials" {
		t.Fatalf("wrong credentials: got %d %s", w.Code, w.Body.String())
	}
	if w := as("GET", "/me", "tom"); w.Code != http.StatusOK || decode(t, w)["id"] != "tom" {
		t.Fatalf("signed in: got %d %s", w.Code, w.Body.String())
	}
	if w := as("GET", "/open", ""); w.Code != http.StatusNoContent {
		t.Fatalf("reading without sign-in: got %d", w.Code)
	}
	if w := as("POST", "/open", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("writing without sign-in: got %d", w.Code)
	}
	if w := as("POST", "/open", "tom"); w.Code != http.StatusNoContent {
		t.Fatalf("writing signed in: got %d", w.Code)
	}
}

func TestJoinPath(t *testing.T) {
	for _, tc := range [][3]string{
		{"", "/todos", "/todos"}, {"/api", "todos/", "/api/todos"}, {"/api/", "/v1", "/api/v1"}, {"", "/", "/"},
	} {
		if got := joinPath(tc[0], tc[1]); got != tc[2] {
			t.Errorf("joinPath(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

func TestAFallbackAnswersWhatNoRouteTakesUnderItsPath(t *testing.T) {
	said := func(text string) gin.HandlerFunc {
		return func(c *gin.Context) { c.String(http.StatusOK, text) }
	}
	pages := &BaseApp{Title: "pages", RoutesFunc: func(r *Router) {
		site := r.Group("/site")
		site.GET("/known", said("a route"))
		site.Fallback(said("the site"))
		site.Group("/inner").Undocumented().Fallback(said("the inner site"))
	}}
	p, err := New(Settings{}, pages)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/site/known", http.StatusOK, "a route"},
		{"GET", "/site", http.StatusOK, "the site"},
		{"GET", "/site/any/page", http.StatusOK, "the site"},
		{"GET", "/site/inner/page", http.StatusOK, "the inner site"},
		// Only what is under the path, and only GET.
		{"GET", "/sitemap", http.StatusNotFound, ""},
		{"GET", "/elsewhere", http.StatusNotFound, ""},
		{"POST", "/site/any/page", http.StatusNotFound, ""},
	} {
		w := call(t, p, c.method, c.path, "")
		if w.Code != c.status || (c.body != "" && w.Body.String() != c.body) {
			t.Errorf("%s %s: got %d %q, want %d %q", c.method, c.path, w.Code, w.Body.String(), c.status, c.body)
		}
	}
}

func TestAFallbackNeedsARouterOfAProject(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	(&Router{}).Fallback(func(*gin.Context) {})
}
