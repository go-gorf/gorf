package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var secret = []byte("the-example's-test-secret-32-bytes!")

func token(t *testing.T, staff bool) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "tom", "staff": staff, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

// The example is what the documentation shows, so it is tested like the
// rest: what it says about who may do what has to hold.
func TestTheExampleProject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "todo.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	p, err := newProject(db, secret, "")
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body, bearer string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	if status, _ := do("GET", "/api/todos", "", ""); status != http.StatusOK {
		t.Fatalf("anyone may read: got %d", status)
	}
	if status, _ := do("POST", "/api/todos", `{"title":"Try gorf"}`, ""); status != http.StatusUnauthorized {
		t.Fatalf("creating without a token: got %d", status)
	}
	if status, reply := do("POST", "/api/todos", `{"title":"Try gorf"}`, token(t, false)); status != http.StatusCreated {
		t.Fatalf("creating with a token: got %d %v", status, reply)
	}
	if status, _ := do("GET", "/admin/api/todo", "", token(t, false)); status != http.StatusForbidden {
		t.Fatalf("the admin for a user who is not staff: got %d", status)
	}
	status, list := do("GET", "/admin/api/todo", "", token(t, true))
	if status != http.StatusOK || list["count"] != float64(1) {
		t.Fatalf("the admin for staff: got %d %v", status, list)
	}
	if status, doc := do("GET", "/openapi.json", "", ""); status != http.StatusOK || doc["info"].(map[string]any)["title"] != "Todo API" {
		t.Fatalf("the OpenAPI document: got %d", status)
	}
}
