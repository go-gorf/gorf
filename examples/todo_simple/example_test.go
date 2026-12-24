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
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/examples/todo_simple/todos"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// site is the example started over a new database, with its seed data.
type site struct {
	t     *testing.T
	users *local.App
	todos *todos.App
	serve http.Handler
}

// start runs the example as main does.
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
	if err := seed(t.Context(), todoApp.Repo); err != nil {
		t.Fatal(err)
	}
	return &site{t: t, users: users, todos: todoApp, serve: p}
}

// do sends a request, as whoever the token is of, and returns the status
// and the reply.
func (s *site) do(method, path, body, token string) (int, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.serve.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// user makes a user, puts them in the groups, and returns their token.
func (s *site) user(email string, groups ...string) string {
	s.t.Helper()
	ctx := s.t.Context()
	if _, err := s.users.CreateUser(ctx, email, "a long password", false); err != nil {
		s.t.Fatal(err)
	}
	for _, group := range groups {
		if err := s.users.AddToGroup(ctx, email, group); err != nil {
			s.t.Fatal(err)
		}
	}
	token, err := s.users.Login(ctx, email, "a long password")
	if err != nil {
		s.t.Fatal(err)
	}
	return token
}

func results(reply map[string]any) int {
	list, _ := reply["results"].([]any)
	return len(list)
}

func field(reply map[string]any, name string) any {
	fields, _ := reply["fields"].(map[string]any)
	return fields[name]
}

func TestANewProjectHasSomethingToLookAt(t *testing.T) {
	s := start(t)
	{
		// Seeding again adds nothing.
		if err := seed(t.Context(), s.todos.Repo); err != nil {
			t.Fatal(err)
		}
		if status, todos := s.do("GET", "/api/todos", "", ""); status != http.StatusOK || results(todos) != 4 {
			t.Errorf("the first todos: got %d %v", status, todos)
		}
	}
}

// A todo is made, found, changed and deleted.
func TestATodoFromStartToEnd(t *testing.T) {
	s := start(t)
	{
		token := s.user("maria@example.com")
		if status, _ := s.do("POST", "/api/todos", `{"title":"Nobody's"}`, ""); status != http.StatusUnauthorized {
			t.Errorf("a todo made by nobody: got %d", status)
		}
		status, made := s.do("POST", "/api/todos", `{"title":"Water the plants","priority":2}`, token)
		if status != http.StatusCreated {
			t.Fatalf("a todo: got %d %v", status, made)
		}
		at := "/api/todos/" + toJSON(made["id"])
		if status, refused := s.do("POST", "/api/todos", `{"title":"Urgent","priority":5}`, token); status != http.StatusBadRequest || field(refused, "notes") == nil {
			t.Errorf("an urgent todo without notes: got %d %v", status, refused)
		}
		if status, found := s.do("GET", "/api/todos?search=plants", "", ""); status != http.StatusOK || results(found) != 1 {
			t.Errorf("searching: got %d %v", status, found)
		}
		if status, changed := s.do("PATCH", at, `{"done":true}`, token); status != http.StatusOK || changed["done"] != true {
			t.Errorf("ticking it off: got %d %v", status, changed)
		}
		if status, done := s.do("GET", "/api/todos?done=true", "", ""); status != http.StatusOK || results(done) != 2 {
			t.Errorf("what is done: got %d %v", status, done)
		}
		if status, _ := s.do("DELETE", at, "", token); status != http.StatusNoContent {
			t.Errorf("deleting it: got %d", status)
		}
		if status, _ := s.do("GET", at, "", ""); status != http.StatusNotFound {
			t.Errorf("reading it afterwards: got %d", status)
		}
	}
}
