package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Book struct {
	gormi.Model
	Title string `json:"title" binding:"required"`
}

// project has books at /api/books, a plain route beside them, and the
// browsable API, which is listed last: its middleware has to reach the
// routes of the apps before it all the same.
func library(t *testing.T, options admin.Options, settings gorf.Settings) *gorf.Project {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "books.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Book{}); err != nil {
		t.Fatal(err)
	}
	books := &gorf.BaseApp{Title: "books", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Book]{Repo: gormi.MustRepository[Book](db)}).Register(r, "/api/books")
		r.GET("/plain", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"plain": true}) })
	}}
	settings.Title = "Library </script>"
	p, err := gorf.New(settings, books, admin.New(options))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ask(p *gorf.Project, path, accept string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	return w
}

const browser = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

func isPage(w *httptest.ResponseRecorder) bool {
	return w.Code == http.StatusOK && strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") && strings.Contains(w.Body.String(), `<div id="root">`)
}

func TestABrowserGetsThePageAndAClientGetsJSON(t *testing.T) {
	p := library(t, admin.Options{}, gorf.Settings{})
	for _, path := range []string{"/api/books", "/api/books/1", "/api/books?page=2"} {
		if w := ask(p, path, browser); !isPage(w) {
			t.Errorf("%s for a browser: got %d %s", path, w.Code, w.Header().Get("Content-Type"))
		} else if w.Header().Get("Vary") != "Accept" || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: the page may be kept and given to a client: %v", path, w.Header())
		}
	}
	for name, accept := range map[string]string{"nothing": "", "anything": "*/*", "JSON": "application/json"} {
		w := ask(p, "/api/books", accept)
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Errorf("a client that accepts %s: got %d %s", name, w.Code, w.Header().Get("Content-Type"))
		}
	}
	// A browser can ask for the JSON all the same.
	if w := ask(p, "/api/books?format=json", browser); !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("?format=json: got %s", w.Header().Get("Content-Type"))
	}
}

func TestOnlyDescribedRoutesAndOnlyGETGetThePage(t *testing.T) {
	p := library(t, admin.Options{}, gorf.Settings{})
	for _, path := range []string{"/plain", "/health", "/openapi.json", "/nothing"} {
		if w := ask(p, path, browser); isPage(w) {
			t.Errorf("%s is not in the OpenAPI document and got the page", path)
		}
	}
	req := httptest.NewRequest("POST", "/api/books", strings.NewReader(`{"title":"Dune"}`))
	req.Header.Set("Accept", browser)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Errorf("a POST from a browser: got %d %s", w.Code, w.Body.String())
	}
}

func TestTheRootListsTheRoutesFromItsOwnCopyOfTheDocument(t *testing.T) {
	// The page works where the project has switched /openapi.json off.
	p := library(t, admin.Options{Login: nobody, Browse: admin.BrowseOptions{Path: "api-root/"}}, gorf.Settings{DisableDocs: true})
	root := ask(p, "/api-root", browser)
	if !isPage(root) {
		t.Fatalf("the root: got %d", root.Code)
	}
	body := root.Body.String()
	// What the page is told is JSON inside a script: a title cannot end it.
	if !strings.Contains(body, `"login":"/api-root/login"`) || !strings.Contains(body, `"root":"/api-root"`) {
		t.Errorf("the page is not told where things are:\n%s", body[strings.Index(body, `id="config"`):][:200])
	}
	if strings.Contains(body, "{{") {
		t.Error("something on the page was not filled in")
	}
	if strings.Contains(body, "Library </script>") || !strings.Contains(body, "Library &lt;/script&gt;") {
		t.Error("the project's title is not escaped on the page")
	}
	doc := ask(p, "/api-root/openapi.json", "")
	if doc.Code != http.StatusOK || !strings.Contains(doc.Body.String(), `"/api/books/{id}"`) {
		t.Errorf("the document: got %d", doc.Code)
	}
	if w := ask(p, "/openapi.json", ""); w.Code != http.StatusNotFound {
		t.Errorf("the project's own document was switched off: got %d", w.Code)
	}
}

// nobody is a sign-in that lets no one in.
func nobody(context.Context, string, string) (string, error) { return "", gorf.ErrNotFound }

// A project has the admin, the browsable API, both or neither.
func TestTheAdminAndTheBrowsableAPIAreSwitchedApart(t *testing.T) {
	for name, c := range map[string]struct {
		options       admin.Options
		admin, browse bool
	}{
		"both, as it comes":      {admin.Options{}, true, true},
		"the admin only":         {admin.Options{Browse: admin.BrowseOptions{Disabled: true}}, true, false},
		"the browsable API only": {admin.Options{Disabled: true}, false, true},
		"neither":                {admin.Options{Disabled: true, Browse: admin.BrowseOptions{Disabled: true}}, false, false},
	} {
		p := library(t, c.options, gorf.Settings{})
		if got := ask(p, "/admin", browser).Code == http.StatusOK; got != c.admin {
			t.Errorf("%s: the admin is served: %v", name, got)
		}
		if got := ask(p, "/admin/api/config", "").Code == http.StatusOK; got != c.admin {
			t.Errorf("%s: the admin's API is served: %v", name, got)
		}
		if got := isPage(ask(p, "/browse", browser)); got != c.browse {
			t.Errorf("%s: the API root is served: %v", name, got)
		}
		books := ask(p, "/api/books", browser)
		if got := isPage(books); got != c.browse {
			t.Errorf("%s: a route is a page for a browser: %v", name, got)
		}
		if !c.browse && !strings.HasPrefix(books.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s: a browser got %s", name, books.Header().Get("Content-Type"))
		}
	}
}

// The browsable API signs in with the admin's Login, at a route of its
// own, so it works where the admin's pages are switched off.
func TestTheBrowsableAPISignsInWithTheAdminsLogin(t *testing.T) {
	login := func(_ context.Context, username, password string) (string, error) {
		if username == "maria" && password == "right" {
			return "a-token", nil
		}
		return "", gorf.ErrNotFound
	}
	p := library(t, admin.Options{Login: login, Disabled: true}, gorf.Settings{})
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest("POST", "/browse/login", strings.NewReader(body)))
		return w
	}
	if w := post(`{"username":"maria","password":"right"}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "a-token") {
		t.Errorf("the right password: got %d %s", w.Code, w.Body.String())
	}
	if w := post(`{"username":"maria","password":"wrong"}`); w.Code != http.StatusUnauthorized {
		t.Errorf("a wrong password: got %d", w.Code)
	}

	// Without a Login the page is told to ask for a token.
	p = library(t, admin.Options{}, gorf.Settings{})
	if body := ask(p, "/browse", browser).Body.String(); !strings.Contains(body, `"login":""`) {
		t.Error("a project with no Login still names a sign-in route")
	}
	if w := httptest.NewRecorder(); true {
		p.ServeHTTP(w, httptest.NewRequest("POST", "/browse/login", strings.NewReader(`{}`)))
		if w.Code != http.StatusNotFound {
			t.Errorf("a sign-in route without a Login: got %d", w.Code)
		}
	}
}

// The page is told where its files are, since it is served at every
// route, and the files are there.
func TestThePageFindsItsFiles(t *testing.T) {
	p := library(t, admin.Options{Browse: admin.BrowseOptions{Path: "/api-root"}}, gorf.Settings{})
	body := ask(p, "/api/books/1", browser).Body.String()
	if !strings.Contains(body, `<base href="/api-root/">`) {
		t.Fatalf("the page is not told where its files are: %s", body)
	}
	if !strings.Contains(body, `"sessionCookie":true`) {
		t.Errorf("the page is not told that sign-ins are shared: %s", body)
	}
	at := strings.Index(body, `src="./assets/`)
	if at < 0 {
		t.Fatalf("the page names no script: %s", body)
	}
	name := body[at+len(`src="./`):]
	name = name[:strings.Index(name, `"`)]
	script := ask(p, "/api-root/"+name, "")
	if script.Code != http.StatusOK || !strings.Contains(script.Header().Get("Content-Type"), "javascript") {
		t.Errorf("%s: got %d %s", name, script.Code, script.Header().Get("Content-Type"))
	}

	off := library(t, admin.Options{}, gorf.Settings{DisableSessionCookie: true})
	if !strings.Contains(ask(off, "/browse", browser).Body.String(), `"sessionCookie":false`) {
		t.Error("a project that shares no sign-in still tells the page it does")
	}
}

// Where a project runs, the environment switches either off, by names
// that are gorf's own and the same in every project.
func TestTheEnvironmentSwitchesThemOff(t *testing.T) {
	served := func() (adminOn, browseOn bool) {
		p := library(t, admin.Options{}, gorf.Settings{})
		return ask(p, "/admin", browser).Code == http.StatusOK, isPage(ask(p, "/api/books", browser))
	}
	t.Setenv(admin.EnvAdmin, "false")
	if a, b := served(); a || !b {
		t.Errorf("GORF_ADMIN=false: admin %v, browsable API %v", a, b)
	}
	t.Setenv(admin.EnvAdmin, "true")
	t.Setenv(admin.EnvBrowsableAPI, "0")
	if a, b := served(); !a || b {
		t.Errorf("GORF_BROWSABLE_API=0: admin %v, browsable API %v", a, b)
	}
	// The environment cannot switch on what the code switched off.
	t.Setenv(admin.EnvBrowsableAPI, "true")
	p := library(t, admin.Options{Browse: admin.BrowseOptions{Disabled: true}}, gorf.Settings{})
	if isPage(ask(p, "/api/books", browser)) {
		t.Error("the environment switched on what the options switched off")
	}
	// A value that is no boolean stops the project, and says why.
	t.Setenv(admin.EnvAdmin, "off")
	_, err := gorf.New(gorf.Settings{}, admin.New(admin.Options{}))
	if err == nil || !strings.Contains(err.Error(), `GORF_ADMIN is "off": use true or false`) {
		t.Errorf("GORF_ADMIN=off: %v", err)
	}
}
