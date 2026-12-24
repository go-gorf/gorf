package browse_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/browse"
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
func project(t *testing.T, options browse.Options, settings gorf.Settings) *gorf.Project {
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
	p, err := gorf.New(settings, books, browse.New(options))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func get(p *gorf.Project, path, accept string) *httptest.ResponseRecorder {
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
	p := project(t, browse.Options{}, gorf.Settings{})
	for _, path := range []string{"/api/books", "/api/books/1", "/api/books?page=2"} {
		if w := get(p, path, browser); !isPage(w) {
			t.Errorf("%s for a browser: got %d %s", path, w.Code, w.Header().Get("Content-Type"))
		} else if w.Header().Get("Vary") != "Accept" || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: the page may be kept and given to a client: %v", path, w.Header())
		}
	}
	for name, accept := range map[string]string{"nothing": "", "anything": "*/*", "JSON": "application/json"} {
		w := get(p, "/api/books", accept)
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Errorf("a client that accepts %s: got %d %s", name, w.Code, w.Header().Get("Content-Type"))
		}
	}
	// A browser can ask for the JSON all the same.
	if w := get(p, "/api/books?format=json", browser); !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("?format=json: got %s", w.Header().Get("Content-Type"))
	}
}

func TestOnlyDescribedRoutesAndOnlyGETGetThePage(t *testing.T) {
	p := project(t, browse.Options{}, gorf.Settings{})
	for _, path := range []string{"/plain", "/health", "/openapi.json", "/nothing"} {
		if w := get(p, path, browser); isPage(w) {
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
	p := project(t, browse.Options{Path: "api-root/", LoginPath: "/auth/login"}, gorf.Settings{DisableDocs: true})
	root := get(p, "/api-root", browser)
	if !isPage(root) {
		t.Fatalf("the root: got %d", root.Code)
	}
	body := root.Body.String()
	// What the page is told is JSON inside a script: a title cannot end it.
	if !strings.Contains(body, `"login":"/auth/login"`) || !strings.Contains(body, `"root":"/api-root"`) {
		t.Errorf("the page is not told where things are:\n%s", body[strings.Index(body, `id="config"`):][:200])
	}
	if strings.Contains(body, "{{") {
		t.Error("something on the page was not filled in")
	}
	if strings.Contains(body, "Library </script>") || !strings.Contains(body, "Library &lt;/script&gt;") {
		t.Error("the project's title is not escaped on the page")
	}
	doc := get(p, "/api-root/openapi.json", "")
	if doc.Code != http.StatusOK || !strings.Contains(doc.Body.String(), `"/api/books/{id}"`) {
		t.Errorf("the document: got %d", doc.Code)
	}
	if w := get(p, "/openapi.json", ""); w.Code != http.StatusNotFound {
		t.Errorf("the project's own document was switched off: got %d", w.Code)
	}
}

func TestDisabledLeavesEverythingAsItWas(t *testing.T) {
	p := project(t, browse.Options{Disabled: true}, gorf.Settings{})
	if w := get(p, "/api/books", browser); !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Errorf("a browser got %s", w.Header().Get("Content-Type"))
	}
	if w := get(p, "/browse", browser); w.Code != http.StatusNotFound {
		t.Errorf("the root: got %d", w.Code)
	}
}

// The page is told where its files are, since it is served at every
// route, and the files are there.
func TestThePageFindsItsFiles(t *testing.T) {
	p := project(t, browse.Options{Path: "/api-root"}, gorf.Settings{})
	body := get(p, "/api/books/1", browser).Body.String()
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
	script := get(p, "/api-root/"+name, "")
	if script.Code != http.StatusOK || !strings.Contains(script.Header().Get("Content-Type"), "javascript") {
		t.Errorf("%s: got %d %s", name, script.Code, script.Header().Get("Content-Type"))
	}

	off := project(t, browse.Options{}, gorf.Settings{DisableSessionCookie: true})
	if !strings.Contains(get(off, "/browse", browser).Body.String(), `"sessionCookie":false`) {
		t.Error("a project that shares no sign-in still tells the page it does")
	}
}
