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
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The example is what the documentation shows, so it is tested like the
// rest: what it says about who may do what has to hold.
func TestTheExampleProject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "todo.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	st, err := gormStores(db)
	if err != nil {
		t.Fatal(err)
	}
	p, users, err := newProject(st, config{
		Secret: []byte("the-example's-test-secret-32-bytes!"),
		APIKey: "key-for-the-script",
	})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body string, headers ...string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	// The first run makes a staff user, who can sign in to the admin.
	password, err := users.EnsureAdmin(t.Context(), "admin@example.com")
	if err != nil || password == "" {
		t.Fatalf("the first user: %q, %v", password, err)
	}
	status, reply := do("POST", "/admin/api/login", `{"username":"admin@example.com","password":"`+password+`"}`)
	if status != http.StatusOK {
		t.Fatalf("signing in to the admin: got %d %v", status, reply)
	}
	staff := "Bearer " + reply["token"].(string)

	if _, err := users.CreateUser(t.Context(), "member@example.com", "a long password", false); err != nil {
		t.Fatal(err)
	}
	_, reply = do("POST", "/auth/login", `{"email":"member@example.com","password":"a long password"}`)
	member := "Bearer " + reply["token"].(string)

	// Anyone may read; changing needs a user, however they signed in.
	if status, _ := do("GET", "/api/todos", ""); status != http.StatusOK {
		t.Fatalf("anyone may read: got %d", status)
	}
	if status, _ := do("POST", "/api/todos", `{"title":"Try gorf"}`); status != http.StatusUnauthorized {
		t.Fatalf("creating without signing in: got %d", status)
	}
	// The serializer: a todo belongs to whoever made it, whatever they
	// send; whether it is overdue is worked out; and the most urgent must
	// say why.
	status, made := do("POST", "/api/todos", `{"title":"Try gorf","owner":"someone else","due":"2020-01-01T00:00:00Z"}`, "Authorization", member)
	if status != http.StatusCreated || made["overdue"] != true || made["owner"] == "someone else" || made["owner"] == "" {
		t.Fatalf("creating with a token: got %d %v", status, made)
	}
	if status, mine := do("GET", "/api/todos?owner="+made["owner"].(string), ""); status != http.StatusOK || mine["count"] != float64(1) {
		t.Fatalf("the maker's todos: got %d %v", status, mine)
	}
	status, refused := do("POST", "/api/todos", `{"title":"Urgent","priority":5}`, "Authorization", member)
	if fields, _ := refused["fields"].(map[string]any); status != http.StatusBadRequest || fields["notes"] == nil {
		t.Fatalf("an urgent todo with no notes: got %d %v", status, refused)
	}
	if status, done := do("PATCH", "/api/todos/1", `{"done":true}`, "Authorization", member); status != http.StatusOK || done["overdue"] != false {
		t.Fatalf("a todo that is done is not overdue: got %d %v", status, done)
	}
	if status, _ := do("POST", "/api/todos", `{"title":"From a script"}`, "X-API-Key", "key-for-the-script"); status != http.StatusCreated {
		t.Fatalf("creating with the API key: got %d", status)
	}
	// The script is who it says it is, to the rest of the project.
	if got := machine("script").ID(); got != "script" {
		t.Errorf("a machine is known as %q", got)
	}
	if status, _ := do("POST", "/api/todos", `{"title":"x"}`, "X-API-Key", "a-guess"); status != http.StatusUnauthorized {
		t.Fatalf("creating with a wrong API key: got %d", status)
	}

	// The admin is for staff: not for a member, and not for the script.
	if status, _ := do("GET", "/admin/api/todo", "", "Authorization", member); status != http.StatusForbidden {
		t.Fatalf("the admin for a member: got %d", status)
	}
	if status, _ := do("GET", "/admin/api/todo", "", "X-API-Key", "key-for-the-script"); status != http.StatusForbidden {
		t.Fatalf("the admin for the script: got %d", status)
	}
	// The admin greets a person by their email, not by their number.
	if status, site := do("GET", "/admin/api", "", "Authorization", staff); status != http.StatusOK || site["user"] != "admin@example.com" {
		t.Fatalf("the admin's site: %d %v", status, site["user"])
	}
	status, list := do("GET", "/admin/api/todo", "", "Authorization", staff)
	if status != http.StatusOK || list["count"] != float64(2) {
		t.Fatalf("the admin for staff: got %d %v", status, list)
	}
	status, people := do("GET", "/admin/api/user", "", "Authorization", staff)
	if status != http.StatusOK || people["count"] != float64(2) || strings.Contains(strings.ToLower(toJSON(people)), "hash") {
		t.Fatalf("the admin's users: got %d %v", status, people)
	}

	// The admin has the groups too.
	if status, groups := do("GET", "/admin/api/group", "", "Authorization", staff); status != http.StatusOK || groups["count"] != float64(0) {
		t.Fatalf("the admin's groups: got %d %v", status, groups)
	}

	if status, doc := do("GET", "/openapi.json", ""); status != http.StatusOK || doc["info"].(map[string]any)["title"] != "Todo API" {
		t.Fatalf("the OpenAPI document: got %d", status)
	}
}

func toJSON(v any) string {
	out, _ := json.Marshal(v)
	return string(out)
}
