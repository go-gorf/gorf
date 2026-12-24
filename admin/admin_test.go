package admin_test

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
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type BlogPost struct {
	gormi.Model
	Title     string   `json:"title" binding:"required"`
	Body      string   `json:"body"`
	Published bool     `json:"published"`
	Tags      []string `json:"tags" gorm:"serializer:json"`
}

type person struct {
	name  string
	staff bool
}

func (p person) ID() string    { return p.name }
func (p person) IsStaff() bool { return p.staff }

// visitor is a user type that says nothing about being staff.
type visitor string

func (v visitor) ID() string { return string(v) }

// byHeader signs in "staff", "member" or "visitor" as the X-User header says.
type byHeader struct{}

func (byHeader) Authenticate(c *gin.Context) (gorf.User, error) {
	switch c.GetHeader("X-User") {
	case "staff":
		return person{"staff", true}, nil
	case "member":
		return person{"member", false}, nil
	case "visitor":
		return visitor("visitor"), nil
	}
	return nil, nil
}

func newSite(t *testing.T, options admin.Options) (*gorf.Project, *gormi.Repository[BlogPost]) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&BlogPost{}); err != nil {
		t.Fatal(err)
	}
	repo := gormi.MustRepository[BlogPost](db)
	site := admin.New(options)
	admin.Register(site, repo)
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{byHeader{}}}, site)
	if err != nil {
		t.Fatal(err)
	}
	return p, repo
}

func do(t *testing.T, p *gorf.Project, user, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-User", user)
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestOnlyStaffReachTheAPI(t *testing.T) {
	p, _ := newSite(t, admin.Options{})
	for _, path := range []string{"/admin/api", "/admin/api/blog-post", "/admin/api/blog-post/1"} {
		for user, want := range map[string]int{
			"":        http.StatusUnauthorized,
			"member":  http.StatusForbidden,
			"visitor": http.StatusForbidden,
		} {
			if status, _ := do(t, p, user, "GET", path, ""); status != want {
				t.Errorf("GET %s as %q: got %d, want %d", path, user, status, want)
			}
		}
	}
	if status, _ := do(t, p, "member", "POST", "/admin/api/blog-post", `{"title":"x"}`); status != http.StatusForbidden {
		t.Errorf("a member created a post: got %d", status)
	}
	if status, _ := do(t, p, "staff", "GET", "/admin/api", ""); status != http.StatusOK {
		t.Errorf("staff: got %d", status)
	}
}

func TestThePageIsServedAndHoldsNoData(t *testing.T) {
	p, repo := newSite(t, admin.Options{})
	if err := repo.Create(t.Context(), &BlogPost{Title: "A secret draft"}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/admin", nil)
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("got %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if strings.Contains(w.Body.String(), "A secret draft") {
		t.Fatal("the open page holds data")
	}
}

func TestModelsAreDescribed(t *testing.T) {
	p, _ := newSite(t, admin.Options{Title: "Back office"})
	_, site := do(t, p, "staff", "GET", "/admin/api", "")
	if site["title"] != "Back office" {
		t.Fatalf("title: %v", site["title"])
	}
	model := site["models"].([]any)[0].(map[string]any)
	if model["name"] != "BlogPost" || model["slug"] != "blog-post" || model["search"] != true {
		t.Fatalf("got %v", model)
	}
	if got := fmt.Sprint(model["list"]); got != "[id created_at updated_at title body published]" {
		t.Errorf("list columns: %s", got)
	}
	if got := fmt.Sprint(model["sortable"]); strings.Contains(got, "tags") {
		t.Errorf("a list field is sortable: %s", got)
	}
	fields := map[string]map[string]any{}
	for _, f := range model["fields"].([]any) {
		field := f.(map[string]any)
		fields[field["name"].(string)] = field
	}
	if fields["id"]["read_only"] != true || fields["title"]["required"] != true ||
		fields["published"]["type"] != "boolean" || fields["tags"]["type"] != "array" ||
		fields["created_at"]["type"] != "datetime" {
		t.Errorf("fields: %v", fields)
	}
}

func TestStaffManageObjects(t *testing.T) {
	p, _ := newSite(t, admin.Options{})
	status, created := do(t, p, "staff", "POST", "/admin/api/blog-post", `{"title":"Hello","tags":["go","web"]}`)
	if status != http.StatusCreated || created["id"] != float64(1) {
		t.Fatalf("create: got %d %v", status, created)
	}
	if status, reply := do(t, p, "staff", "POST", "/admin/api/blog-post", `{}`); status != http.StatusBadRequest ||
		reply["fields"].(map[string]any)["title"] != "is required" {
		t.Fatalf("create without a title: got %d %v", status, reply)
	}
	status, updated := do(t, p, "staff", "PUT", "/admin/api/blog-post/1", `{"title":"Hello again","published":true,"tags":[]}`)
	if status != http.StatusOK || updated["title"] != "Hello again" || updated["published"] != true {
		t.Fatalf("update: got %d %v", status, updated)
	}
	_, found := do(t, p, "staff", "GET", "/admin/api/blog-post?search=again&ordering=-title", "")
	if found["count"] != float64(1) {
		t.Fatalf("search: got %v", found)
	}
	if status, _ := do(t, p, "staff", "DELETE", "/admin/api/blog-post/1", ""); status != http.StatusNoContent {
		t.Fatalf("delete: got %d", status)
	}
}

func TestTheAdminIsNotInTheOpenAPIDocument(t *testing.T) {
	p, _ := newSite(t, admin.Options{})
	if paths := p.OpenAPI()["paths"].(map[string]any); len(paths) != 0 {
		t.Fatalf("the document describes %v", paths)
	}
}

func TestOptions(t *testing.T) {
	p, _ := newSite(t, admin.Options{Path: "/back", Permissions: []gorf.Permission{gorf.IsAuthenticated}})
	if status, _ := do(t, p, "member", "GET", "/back/api/blog-post", ""); status != http.StatusOK {
		t.Fatalf("another path and permission: got %d", status)
	}
	if status, _ := do(t, p, "staff", "GET", "/admin/api", ""); status != http.StatusNotFound {
		t.Fatalf("the default path is still served: got %d", status)
	}
}

func TestMistakesPanicAtStartup(t *testing.T) {
	repo := gormi.MustRepository[BlogPost](func() *gorm.DB {
		db, _ := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "t.sqlite")), &gorm.Config{Logger: logger.Discard})
		return db
	}())
	panics := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: no panic", name)
			}
		}()
		f()
	}
	panics("registered twice", func() {
		site := admin.New(admin.Options{})
		admin.Register(site, repo)
		admin.Register(site, repo, admin.ModelOptions{Name: "Blog Post"})
	})
	panics("unknown column", func() {
		admin.Register(admin.New(admin.Options{}), repo, admin.ModelOptions{ListFields: []string{"colour"}})
	})
}
