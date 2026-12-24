package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// site is the example started over a new database, with its seed data.
type site struct {
	t     *testing.T
	db    *gorm.DB
	token string
	serve http.Handler
}

// start runs the example as main does, and signs a user in.
func start(t *testing.T) *site {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv(auth.EnvSecret, "the-example's-test-secret-32-bytes!")
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "todo.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	cfg, users, todoApp, err := settings(db)
	if err != nil {
		t.Fatal(err)
	}
	p, err := gorf.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed(t.Context(), todoApp); err != nil {
		t.Fatal(err)
	}
	if _, err := users.CreateUser(t.Context(), "maria@example.com", "a long password", false); err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, db: db, serve: p}
	_, reply := s.do("POST", "/auth/login", `{"email": "maria@example.com", "password": "a long password"}`)
	s.token, _ = reply["token"].(string)
	if s.token == "" {
		t.Fatalf("no token: %v", reply)
	}
	return s
}

// do sends a request as the signed-in user, once there is one, and
// returns the status and the reply.
func (s *site) do(method, path, body string) (int, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	w := httptest.NewRecorder()
	s.serve.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// links counts the rows that tie todos to tags.
func (s *site) links() int64 {
	var n int64
	if err := s.db.Table("todo_tags").Count(&n).Error; err != nil {
		s.t.Fatal(err)
	}
	return n
}

func names(tags any) string {
	var out []string
	list, _ := tags.([]any)
	for _, tag := range list {
		out = append(out, tag.(map[string]any)["name"].(string))
	}
	return strings.Join(out, ",")
}

func TestTodosComeWithTheirTags(t *testing.T) {
	s := start(t)
	status, list := s.do("GET", "/api/todos?search=plants", "")
	results, _ := list["results"].([]any)
	if status != 200 || len(results) != 1 || names(results[0].(map[string]any)["tags"]) != "home" {
		t.Fatalf("%d: %v", status, list)
	}
	// One read alone has them too.
	status, todo := s.do("GET", "/api/todos/4", "")
	if status != 200 || names(todo["tags"]) != "home,work" {
		t.Fatalf("%d: %v", status, todo)
	}
	// A client cannot write them through the todo.
	status, made := s.do("POST", "/api/todos", `{"title": "New", "tags": [{"id": 1, "name": "home"}]}`)
	if status != 201 || names(made["tags"]) != "" {
		t.Fatalf("%d: %v", status, made)
	}
}

func TestTheInboxIsWhatIsNotDone(t *testing.T) {
	s := start(t)
	status, list := s.do("GET", "/api/inbox", "")
	results, _ := list["results"].([]any)
	if status != 200 || list["count"] != float64(3) || results[0].(map[string]any)["title"] != "Open /api/inbox" {
		t.Fatalf("%d: %v", status, list)
	}
	// The todo that is done is not in it, though it is a todo.
	if status, _ := s.do("GET", "/api/inbox/4", ""); status != 404 {
		t.Fatalf("a done todo in the inbox: %d", status)
	}
	if status, _ := s.do("GET", "/api/todos/4", ""); status != 200 {
		t.Fatalf("the done todo: %d", status)
	}
	// It is to read only.
	if status, _ := s.do("POST", "/api/inbox", `{"title": "x"}`); status != 404 && status != 405 {
		t.Fatalf("a write to the inbox: %d", status)
	}
}

func TestTheSummaryCounts(t *testing.T) {
	s := start(t)
	status, sum := s.do("GET", "/api/summary", "")
	if status != 200 || sum["open"] != float64(3) || sum["done"] != float64(1) || sum["overdue"] != float64(1) {
		t.Fatalf("%d: %v", status, sum)
	}
	tags := sum["tags"].([]any)
	first := tags[0].(map[string]any)
	if len(tags) != 2 || first["name"] != "work" || first["todos"] != float64(3) {
		t.Fatalf("tags: %v", tags)
	}
}

func TestATodoIsFiledUnderTags(t *testing.T) {
	s := start(t)
	status, todo := s.do("PUT", "/api/todos/3/tags", `{"tags": ["Garden", " home "]}`)
	if status != 200 || names(todo["tags"]) != "home,garden" {
		t.Fatalf("%d: %v", status, todo)
	}
	// The new tag is a tag; the old one was not made twice.
	if _, tags := s.do("GET", "/api/tags", ""); tags["count"] != float64(3) {
		t.Fatalf("tags: %v", tags)
	}
	// A tag with no name undoes the whole change.
	status, refused := s.do("PUT", "/api/todos/3/tags", `{"tags": ["errands", ""]}`)
	if status != 400 || refused["fields"].(map[string]any)["tags"] == nil {
		t.Fatalf("%d: %v", status, refused)
	}
	if _, tags := s.do("GET", "/api/tags", ""); tags["count"] != float64(3) {
		t.Fatalf("a refused change left a tag: %v", tags)
	}
	if status, _ := s.do("PUT", "/api/todos/99/tags", `{"tags": []}`); status != 404 {
		t.Fatalf("a todo that is not there: %d", status)
	}
	s.token = ""
	if status, _ := s.do("PUT", "/api/todos/3/tags", `{"tags": []}`); status != 401 {
		t.Fatalf("signed out: %d", status)
	}
}

func TestDeletingClearsTheLinksToTags(t *testing.T) {
	s := start(t)
	before := s.links() // 5: one todo has two tags
	if status, _ := s.do("DELETE", "/api/todos/4", ""); status != 204 {
		t.Fatalf("delete: %d", status)
	}
	if got := s.links(); got != before-2 {
		t.Fatalf("%d links left of %d", got, before)
	}
	// The tags themselves stay.
	if _, tags := s.do("GET", "/api/tags", ""); tags["count"] != float64(2) {
		t.Fatalf("tags: %v", tags)
	}
}

func TestClearingWhatIsDone(t *testing.T) {
	s := start(t)
	s.do("PATCH", "/api/todos/1", `{"done": true}`)
	status, reply := s.do("POST", "/api/todos/clear-done", "")
	if status != 200 || reply["cleared"] != float64(2) {
		t.Fatalf("%d: %v", status, reply)
	}
	if _, list := s.do("GET", "/api/todos", ""); list["count"] != float64(2) {
		t.Fatalf("todos left: %v", list)
	}
	if got := s.links(); got != 2 {
		t.Fatalf("%d links left", got)
	}
	s.token = ""
	if status, _ := s.do("POST", "/api/todos/clear-done", ""); status != 401 {
		t.Fatalf("signed out: %d", status)
	}
}

func TestTheAdminManagesTheShapedRepository(t *testing.T) {
	s := start(t)
	// maria is not staff.
	if status, _ := s.do("GET", "/admin/api/todo", ""); status != 403 {
		t.Fatalf("the admin, to someone who is not staff: %d", status)
	}
}
