package gorf_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Todo struct {
	gormi.Model
	Title    string `json:"title" binding:"required,max=50"`
	Notes    string `json:"notes"`
	Done     bool   `json:"done"`
	Priority int    `json:"priority" binding:"min=0,max=5"`
	Secret   string `json:"-"`
}

type signedIn string

func (u signedIn) ID() string { return string(u) }

// tokenAuth signs in anyone who sends an Authorization header.
type tokenAuth struct{}

func (tokenAuth) Authenticate(c *gin.Context) (gorf.User, error) {
	if token := c.GetHeader("Authorization"); token != "" {
		return signedIn(token), nil
	}
	return nil, nil
}

// api is a project with a todo resource over an empty database.
type api struct {
	t *testing.T
	p *gorf.Project
}

func newAPI(t *testing.T, change func(*gorf.ViewSet[Todo])) *api {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Todo{}); err != nil {
		t.Fatal(err)
	}
	todos := &gorf.ViewSet[Todo]{
		Repo:         gormi.MustRepository[Todo](db),
		PageSize:     2,
		MaxPageSize:  3,
		FilterFields: []string{"done", "priority"},
		SearchFields: []string{"title", "notes"},
		OrderFields:  []string{"title", "priority"},
	}
	if change != nil {
		change(todos)
	}
	app := &gorf.BaseApp{Title: "todos", RoutesFunc: func(r *gorf.Router) {
		todos.Register(r.Group("/api"), "/todos")
	}}
	p, err := gorf.New(gorf.Settings{Title: "Test", Authenticators: []gorf.Authenticator{permAuth{}, tokenAuth{}}}, app)
	if err != nil {
		t.Fatal(err)
	}
	return &api{t: t, p: p}
}

// do sends a request and returns the status and the decoded reply.
func (a *api) do(method, path, body string, headers ...string) (int, map[string]any) {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	a.p.ServeHTTP(w, req)
	var out map[string]any
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			a.t.Fatalf("%s %s: reply is not JSON: %s", method, path, w.Body.String())
		}
	}
	return w.Code, out
}

// add creates todos and fails the test if one is refused.
func (a *api) add(bodies ...string) {
	a.t.Helper()
	for _, body := range bodies {
		if status, reply := a.do("POST", "/api/todos", body); status != http.StatusCreated {
			a.t.Fatalf("creating %s: got %d %v", body, status, reply)
		}
	}
}

// titles lists the titles of a page of results, in order.
func titles(reply map[string]any) string {
	var out []string
	for _, item := range reply["results"].([]any) {
		out = append(out, item.(map[string]any)["title"].(string))
	}
	return strings.Join(out, ",")
}

func TestCreateRetrieveUpdateDelete(t *testing.T) {
	a := newAPI(t, nil)

	status, created := a.do("POST", "/api/todos", `{"title":"Write docs","priority":2}`)
	if status != http.StatusCreated || created["id"] != float64(1) || created["title"] != "Write docs" {
		t.Fatalf("create: got %d %v", status, created)
	}
	if created["created_at"] == "0001-01-01T00:00:00Z" {
		t.Fatal("create: the time of creation was not set")
	}

	status, got := a.do("GET", "/api/todos/1", "")
	if status != http.StatusOK || got["title"] != "Write docs" {
		t.Fatalf("retrieve: got %d %v", status, got)
	}

	status, patched := a.do("PATCH", "/api/todos/1", `{"done":true}`)
	if status != http.StatusOK || patched["done"] != true || patched["title"] != "Write docs" || patched["priority"] != float64(2) {
		t.Fatalf("patch keeps what was not sent: got %d %v", status, patched)
	}

	status, put := a.do("PUT", "/api/todos/1", `{"title":"Rewrite docs"}`)
	if status != http.StatusOK || put["title"] != "Rewrite docs" || put["done"] != false || put["priority"] != float64(0) {
		t.Fatalf("put replaces everything: got %d %v", status, put)
	}
	if put["created_at"] != created["created_at"] {
		t.Fatalf("put changed created_at from %v to %v", created["created_at"], put["created_at"])
	}

	if status, _ := a.do("DELETE", "/api/todos/1", ""); status != http.StatusNoContent {
		t.Fatalf("delete: got %d", status)
	}
	if status, _ := a.do("GET", "/api/todos/1", ""); status != http.StatusNotFound {
		t.Fatalf("retrieve after delete: got %d", status)
	}
}

func TestMissingObjectsAre404(t *testing.T) {
	a := newAPI(t, nil)
	for _, tc := range [][3]string{
		{"GET", "/api/todos/7", ""},
		{"GET", "/api/todos/not-a-number", ""},
		{"PATCH", "/api/todos/7", `{"done":true}`},
		{"PUT", "/api/todos/7", `{"title":"x"}`},
		{"DELETE", "/api/todos/7", ""},
	} {
		if status, reply := a.do(tc[0], tc[1], tc[2]); status != http.StatusNotFound {
			t.Errorf("%s %s: got %d %v", tc[0], tc[1], status, reply)
		}
	}
}

func TestValidation(t *testing.T) {
	a := newAPI(t, nil)
	fields := func(body string) map[string]any {
		t.Helper()
		status, reply := a.do("POST", "/api/todos", body)
		if status != http.StatusBadRequest {
			t.Fatalf("%s: got %d %v", body, status, reply)
		}
		f, _ := reply["fields"].(map[string]any)
		return f
	}
	if f := fields(`{}`); f["title"] != "is required" {
		t.Errorf("missing title: got %v", f)
	}
	if f := fields(`{"title":"x","priority":9}`); f["priority"] != "must be at most 5" {
		t.Errorf("priority too high: got %v", f)
	}
	if f := fields(`{"title":5}`); f["title"] != "must be a string" {
		t.Errorf("wrong type: got %v", f)
	}
	if status, reply := a.do("POST", "/api/todos", `{"title":`); status != http.StatusBadRequest || reply["message"] != "the body is not valid JSON" {
		t.Errorf("broken JSON: got %d %v", status, reply)
	}
	if status, reply := a.do("POST", "/api/todos", ``); status != http.StatusBadRequest || reply["message"] != "the request has no body" {
		t.Errorf("no body: got %d %v", status, reply)
	}

	a.add(`{"title":"ok"}`)
	if status, reply := a.do("PATCH", "/api/todos/1", `{"title":""}`); status != http.StatusBadRequest {
		t.Errorf("patching the title away: got %d %v", status, reply)
	}
}

func TestReadOnlyAndHiddenFields(t *testing.T) {
	a := newAPI(t, nil)
	status, created := a.do("POST", "/api/todos", `{"id":99,"created_at":"2001-01-01T00:00:00Z","title":"a","Secret":"x"}`)
	if status != http.StatusCreated || created["id"] != float64(1) {
		t.Fatalf("a client chose the id: got %d %v", status, created)
	}
	if strings.HasPrefix(created["created_at"].(string), "2001") {
		t.Fatal("a client chose created_at")
	}
	if _, shown := created["Secret"]; shown {
		t.Fatal("a field tagged json:\"-\" is in the reply")
	}
	status, updated := a.do("PUT", "/api/todos/1", `{"id":5,"title":"b"}`)
	if status != http.StatusOK || updated["id"] != float64(1) {
		t.Fatalf("a client changed the id: got %d %v", status, updated)
	}
	if status, _ := a.do("GET", "/api/todos/5", ""); status != http.StatusNotFound {
		t.Fatal("the todo moved to the id the client sent")
	}
}

func TestPagination(t *testing.T) {
	a := newAPI(t, nil)
	_, empty := a.do("GET", "/api/todos", "")
	if results, ok := empty["results"].([]any); !ok || len(results) != 0 || empty["count"] != float64(0) {
		t.Fatalf("an empty list: got %v", empty)
	}

	a.add(`{"title":"a"}`, `{"title":"b"}`, `{"title":"c"}`, `{"title":"d"}`, `{"title":"e"}`)
	_, first := a.do("GET", "/api/todos", "")
	if first["count"] != float64(5) || titles(first) != "a,b" || first["previous"] != nil || first["next"] != "/api/todos?page=2" {
		t.Fatalf("first page: got %v", first)
	}
	_, last := a.do("GET", "/api/todos?page=3", "")
	if titles(last) != "e" || last["next"] != nil || last["previous"] != "/api/todos?page=2" {
		t.Fatalf("last page: got %v", last)
	}
	_, capped := a.do("GET", "/api/todos?page_size=50", "")
	if titles(capped) != "a,b,c" {
		t.Fatalf("page_size is capped at MaxPageSize: got %s", titles(capped))
	}
	for _, bad := range []string{"page=0", "page=x", "page_size=0"} {
		if status, _ := a.do("GET", "/api/todos?"+bad, ""); status != http.StatusBadRequest {
			t.Errorf("?%s: got %d", bad, status)
		}
	}
}

func TestFilterSearchAndOrdering(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) { v.PageSize = 10; v.MaxPageSize = 10 })
	a.add(
		`{"title":"Buy milk","priority":1}`,
		`{"title":"Write docs","notes":"milk the examples","priority":3,"done":true}`,
		`{"title":"Fix auth","priority":3}`,
		`{"title":"100% done","priority":0,"done":true}`,
	)
	list := func(query string) string {
		t.Helper()
		status, reply := a.do("GET", "/api/todos?"+query, "")
		if status != http.StatusOK {
			t.Fatalf("?%s: got %d %v", query, status, reply)
		}
		return titles(reply)
	}
	if got := list("done=true"); got != "Write docs,100% done" {
		t.Errorf("done=true: got %s", got)
	}
	if got := list("done=false&priority=3"); got != "Fix auth" {
		t.Errorf("two filters: got %s", got)
	}
	if got := list("search=milk"); got != "Buy milk,Write docs" {
		t.Errorf("search looks in every search field: got %s", got)
	}
	if got := list("search=%25"); got != "100% done" {
		t.Errorf("a %% in a search is plain text: got %s", got)
	}
	if got := list("ordering=-priority,title"); got != "Fix auth,Write docs,Buy milk,100% done" {
		t.Errorf("ordering: got %s", got)
	}
	if got := list("notes=x"); got != "Buy milk,Write docs,Fix auth,100% done" {
		t.Errorf("a field that is not a filter is ignored: got %s", got)
	}
	for _, bad := range []string{"done=maybe", "priority=high", "ordering=notes", "ordering=id", "ordering=-"} {
		if status, _ := a.do("GET", "/api/todos?"+bad, ""); status != http.StatusBadRequest {
			t.Errorf("?%s: got %d", bad, status)
		}
	}
}

func TestDefaultOrdering(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) { v.Ordering = []string{"-title"} })
	a.add(`{"title":"a"}`, `{"title":"c"}`, `{"title":"b"}`)
	if _, reply := a.do("GET", "/api/todos", ""); titles(reply) != "c,b" {
		t.Fatalf("got %s", titles(reply))
	}
}

func TestPermissions(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) {
		v.Permissions = []gorf.Permission{gorf.IsAuthenticatedOrReadOnly}
	})
	if status, _ := a.do("GET", "/api/todos", ""); status != http.StatusOK {
		t.Fatalf("anyone may read: got %d", status)
	}
	if status, reply := a.do("POST", "/api/todos", `{"title":"a"}`); status != http.StatusUnauthorized {
		t.Fatalf("writing without sign-in: got %d %v", status, reply)
	}
	if status, _ := a.do("POST", "/api/todos", `{"title":"a"}`, "Authorization", "tom"); status != http.StatusCreated {
		t.Fatalf("writing signed in: got %d", status)
	}
	if status, _ := a.do("DELETE", "/api/todos/1", ""); status != http.StatusUnauthorized {
		t.Fatalf("deleting without sign-in: got %d", status)
	}
}

func TestOnlyTheChosenActionsAreServed(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) {
		v.Actions = []gorf.Action{gorf.ActionList, gorf.ActionRetrieve}
	})
	if status, _ := a.do("GET", "/api/todos", ""); status != http.StatusOK {
		t.Fatalf("list: got %d", status)
	}
	if status, _ := a.do("POST", "/api/todos", `{"title":"a"}`); status != http.StatusNotFound {
		t.Fatalf("create is not served: got %d", status)
	}
	paths := a.p.OpenAPI()["paths"].(map[string]any)
	if _, ok := paths["/api/todos"].(map[string]any)["post"]; ok {
		t.Fatal("the OpenAPI document describes an action that is not served")
	}
}

func TestWrongSettingsPanicAtStartup(t *testing.T) {
	for name, change := range map[string]func(*gorf.ViewSet[Todo]){
		"no repo":        func(v *gorf.ViewSet[Todo]) { v.Repo = nil },
		"unknown filter": func(v *gorf.ViewSet[Todo]) { v.FilterFields = []string{"colour"} },
		"hidden field":   func(v *gorf.ViewSet[Todo]) { v.OrderFields = []string{"Secret"} },
		"unknown action": func(v *gorf.ViewSet[Todo]) { v.Actions = []gorf.Action{"fly"} },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("the ViewSet was registered")
				}
			}()
			newAPI(t, change)
		})
	}
}

func TestOpenAPI(t *testing.T) {
	a := newAPI(t, nil)
	status, doc := a.do("GET", "/openapi.json", "")
	if status != http.StatusOK || doc["openapi"] != "3.0.3" {
		t.Fatalf("got %d %v", status, doc)
	}
	text := fmt.Sprint(doc)
	for _, want := range []string{"/api/todos/{id}", "page_size", "ordering", "search", "priority"} {
		if !strings.Contains(text, want) {
			t.Errorf("the document does not mention %s", want)
		}
	}
	todo := doc["components"].(map[string]any)["schemas"].(map[string]any)["Todo"].(map[string]any)
	props := todo["properties"].(map[string]any)
	if props["id"].(map[string]any)["readOnly"] != true {
		t.Error("id is not marked read-only")
	}
	if props["created_at"].(map[string]any)["format"] != "date-time" {
		t.Error("created_at is not a date-time")
	}
	if _, shown := props["Secret"]; shown {
		t.Error("a hidden field is in the schema")
	}
	if fmt.Sprint(todo["required"]) != "[title]" {
		t.Errorf("required: got %v", todo["required"])
	}

	req := httptest.NewRequest("GET", "/docs", nil)
	w := httptest.NewRecorder()
	a.p.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "/openapi.json") {
		t.Fatalf("/docs: got %d", w.Code)
	}
}

// A field tagged json:"-" is one clients neither see nor send, such as a
// password's hash. Replacing an object must not empty it.
func TestAReplacementKeepsWhatClientsCannotSee(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Todo{}); err != nil {
		t.Fatal(err)
	}
	stored := Todo{Title: "Old", Notes: "old notes", Secret: "kept"}
	if err := db.Create(&stored).Error; err != nil {
		t.Fatal(err)
	}
	todos := &gorf.ViewSet[Todo]{Repo: gormi.MustRepository[Todo](db)}
	p, err := gorf.New(gorf.Settings{}, &gorf.BaseApp{Title: "todos", RoutesFunc: func(r *gorf.Router) {
		todos.Register(r, "/todos")
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"PUT", "PATCH"} {
		w := httptest.NewRecorder()
		p.ServeHTTP(w, httptest.NewRequest(method, "/todos/1", strings.NewReader(`{"title":"New"}`)))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: got %d %s", method, w.Code, w.Body)
		}
		var after Todo
		if err := db.First(&after, 1).Error; err != nil {
			t.Fatal(err)
		}
		if after.Secret != "kept" || after.Title != "New" {
			t.Errorf("after %s: %+v", method, after)
		}
		// A replacement still forgets what a client may set and did not send.
		if method == "PUT" && after.Notes != "" {
			t.Errorf("PUT kept the notes %q", after.Notes)
		}
	}
}

// A scope is what a request can see: here, the todos whose notes are the
// user's own name. Nobody signed in sees everything.
func TestScopeNarrowsWhatARequestSees(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) {
		v.Scope = func(c *gin.Context) ([]gorf.Filter, error) {
			user, ok := gorf.CurrentUser(c)
			switch {
			case !ok:
				return nil, nil
			case user.ID() == "broken":
				return []gorf.Filter{{Field: "colour", Value: 1}}, nil
			case user.ID() == "refused":
				return nil, gorf.Forbidden("not you")
			}
			return []gorf.Filter{{Field: "notes", Value: user.ID()}}, nil
		}
	})
	a.add(`{"title":"a","notes":"tom"}`, `{"title":"b","notes":"ann"}`, `{"title":"c","notes":"tom","done":true}`)
	tom := []string{"Authorization", "tom"}

	if _, reply := a.do("GET", "/api/todos?ordering=title", "", tom...); titles(reply) != "a,c" || reply["count"] != 2.0 {
		t.Fatalf("tom's list: %v", reply)
	}
	// The scope is added to what the request itself asks for.
	if _, reply := a.do("GET", "/api/todos?done=true", "", tom...); titles(reply) != "c" {
		t.Fatalf("tom's done todos: %v", reply)
	}
	if status, _ := a.do("GET", "/api/todos/1", "", tom...); status != http.StatusOK {
		t.Fatalf("tom's own todo: got %d", status)
	}
	// Another's todo is not there for him, whatever he tries.
	for _, try := range [][2]string{{"GET", ""}, {"PATCH", `{"title":"mine now"}`}, {"PUT", `{"title":"mine now"}`}, {"DELETE", ""}} {
		if status, _ := a.do(try[0], "/api/todos/2", try[1], tom...); status != http.StatusNotFound {
			t.Errorf("%s of ann's todo by tom: got %d", try[0], status)
		}
	}
	if status, reply := a.do("GET", "/api/todos/2", ""); status != http.StatusOK || reply["title"] != "b" {
		t.Fatalf("ann's todo was touched: %d %v", status, reply)
	}
	if status, _ := a.do("DELETE", "/api/todos/1", "", tom...); status != http.StatusNoContent {
		t.Errorf("tom deleting his own: got %d", status)
	}
	if _, reply := a.do("GET", "/api/todos", ""); reply["count"] != 2.0 {
		t.Errorf("unscoped, everything is seen: %v", reply)
	}

	// A scope that cannot be worked out answers for itself.
	for _, path := range []string{"/api/todos", "/api/todos/2"} {
		if status, _ := a.do("GET", path, "", "Authorization", "refused"); status != http.StatusForbidden {
			t.Errorf("%s with a scope that refuses: got %d", path, status)
		}
		if status, _ := a.do("GET", path, "", "Authorization", "broken"); status != http.StatusInternalServerError {
			t.Errorf("%s with a scope naming no field: got %d", path, status)
		}
	}
}
