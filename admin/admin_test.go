package admin_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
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

func get(p *gorf.Project, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

var assetPath = regexp.MustCompile(`(?:src|href)="\./(assets/[^"]+)"`)

func TestThePagesAreServedFromTheProgram(t *testing.T) {
	p, repo := newSite(t, admin.Options{Path: "/back/office/"})
	if err := repo.Create(t.Context(), &BlogPost{Title: "A secret draft"}); err != nil {
		t.Fatal(err)
	}
	page := get(p, "/back/office")
	if page.Code != http.StatusOK || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("got %d %s", page.Code, page.Header().Get("Content-Type"))
	}
	body := page.Body.String()
	if !strings.Contains(body, `<base href="/back/office/">`) {
		t.Errorf("the page is not told where the site is:\n%s", body)
	}
	if strings.Contains(body, "A secret draft") {
		t.Error("the open page holds data")
	}

	// Every script and style the page asks for has to be in the program.
	assets := assetPath.FindAllStringSubmatch(body, -1)
	if len(assets) < 2 {
		t.Fatalf("the page asks for %d files; a script and a style were expected:\n%s", len(assets), body)
	}
	for _, match := range assets {
		file := get(p, "/back/office/"+match[1])
		if file.Code != http.StatusOK || file.Body.Len() == 0 {
			t.Errorf("%s: got %d", match[1], file.Code)
		}
		if !strings.Contains(file.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s may not be kept by browsers: %q", match[1], file.Header().Get("Cache-Control"))
		}
	}
	// The pages read the rest of the address themselves, so each address
	// under the site is the same page, and the API's are still the API's.
	for _, path := range []string{"/back/office/blog-post", "/back/office/blog-post/3", "/back/office/apiary"} {
		if deep := get(p, path); deep.Code != http.StatusOK || deep.Body.String() != body {
			t.Errorf("%s: got %d, want the page", path, deep.Code)
		}
	}
	for _, path := range []string{"/back/office/api/nothing", "/back/office/api/blog-post/1/nothing", "/back/officer", "/back"} {
		if other := get(p, path); other.Code != http.StatusNotFound || strings.Contains(other.Body.String(), "<html") {
			t.Errorf("%s: got %d, want a 404 that is not the page", path, other.Code)
		}
	}
	if missing := get(p, "/back/office/assets/nothing.js"); missing.Code != http.StatusNotFound {
		t.Errorf("a file that is not there: got %d", missing.Code)
	}
	if up := get(p, "/back/office/assets/../../admin.go"); up.Code == http.StatusOK {
		t.Error("a path out of the assets was served")
	}
}

func TestTheSignInPageIsToldHowToSignIn(t *testing.T) {
	p, _ := newSite(t, admin.Options{Title: "Back office"})
	_, config := do(t, p, "", "GET", "/admin/api/config", "")
	if config["title"] != "Back office" || config["password_login"] != false {
		t.Fatalf("without a login: %v", config)
	}
	if status, _ := do(t, p, "", "POST", "/admin/api/login", `{"username":"a","password":"b"}`); status != http.StatusNotFound {
		t.Fatalf("a login route without a login: got %d", status)
	}
}

func TestLogin(t *testing.T) {
	down := false
	login := func(_ context.Context, username, password string) (string, error) {
		switch {
		case down:
			return "", errors.New("dial tcp 10.0.0.1: connection refused")
		case username == "tom" && password == "right":
			return "a-token", nil
		case username == "tom":
			return "", gorf.Unauthorized("the password for tom is wrong")
		}
		return "", gorf.ErrNotFound
	}
	p, _ := newSite(t, admin.Options{Login: login})

	if _, config := do(t, p, "", "GET", "/admin/api/config", ""); config["password_login"] != true {
		t.Fatalf("with a login: %v", config)
	}
	status, reply := do(t, p, "", "POST", "/admin/api/login", `{"username":"tom","password":"right"}`)
	if status != http.StatusOK || reply["token"] != "a-token" {
		t.Fatalf("a right password: got %d %v", status, reply)
	}
	if status, _ := do(t, p, "", "POST", "/admin/api/login", `{"username":"tom"}`); status != http.StatusBadRequest {
		t.Fatalf("no password: got %d", status)
	}

	// A wrong password and an unknown name are answered alike.
	_, wrong := do(t, p, "", "POST", "/admin/api/login", `{"username":"tom","password":"wrong"}`)
	status, unknown := do(t, p, "", "POST", "/admin/api/login", `{"username":"nobody","password":"x"}`)
	if status != http.StatusUnauthorized || wrong["message"] != unknown["message"] {
		t.Fatalf("got %v and %v", wrong, unknown)
	}

	down = true
	status, reply = do(t, p, "", "POST", "/admin/api/login", `{"username":"tom","password":"right"}`)
	if status != http.StatusInternalServerError || strings.Contains(fmt.Sprint(reply), "10.0.0.1") {
		t.Fatalf("a login that broke: got %d %v", status, reply)
	}
}

func TestRepeatedFailuresHaveToWait(t *testing.T) {
	login := func(_ context.Context, _, password string) (string, error) {
		if password == "right" {
			return "a-token", nil
		}
		return "", gorf.ErrNotFound
	}
	p, _ := newSite(t, admin.Options{Login: login})
	for i := range 5 {
		if status, _ := do(t, p, "", "POST", "/admin/api/login", `{"username":"tom","password":"guess"}`); status != http.StatusUnauthorized {
			t.Fatalf("guess %d: got %d", i+1, status)
		}
	}
	// Even the right password now has to wait, or guessing would go on.
	if status, _ := do(t, p, "", "POST", "/admin/api/login", `{"username":"tom","password":"right"}`); status != http.StatusTooManyRequests {
		t.Fatalf("after five wrong guesses: got %d", status)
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
	panics("a name the site's own addresses use", func() {
		admin.Register(admin.New(admin.Options{}), repo, admin.ModelOptions{Name: "API"})
	})
	panics("a text field the model does not have", func() {
		admin.Register(admin.New(admin.Options{}), repo, admin.ModelOptions{TextFields: []string{"colour"}})
	})
	panics("a text field that is no text", func() {
		admin.Register(admin.New(admin.Options{}), repo, admin.ModelOptions{TextFields: []string{"published"}})
	})
	panics("unknown column", func() {
		admin.Register(admin.New(admin.Options{}), repo, admin.ModelOptions{ListFields: []string{"colour"}})
	})
}

// A field that holds long text is said to, by the model's own tag or by
// the options of a model that cannot be tagged.
func TestLongTextFieldsAreSaidToBe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	type Essay struct {
		gormi.Model
		Title string `json:"title"`
		Body  string `json:"body" gorf:"text"`
	}
	if err := db.AutoMigrate(&BlogPost{}, &Essay{}); err != nil {
		t.Fatal(err)
	}
	site := admin.New(admin.Options{})
	admin.Register(site, gormi.MustRepository[BlogPost](db), admin.ModelOptions{TextFields: []string{"body"}})
	admin.Register(site, gormi.MustRepository[Essay](db))
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{byHeader{}}}, site)
	if err != nil {
		t.Fatal(err)
	}
	_, reply := do(t, p, "staff", "GET", "/admin/api", "")
	long := map[string]bool{}
	for _, model := range reply["models"].([]any) {
		model := model.(map[string]any)
		for _, f := range model["fields"].([]any) {
			f := f.(map[string]any)
			long[model["slug"].(string)+"."+f["name"].(string)] = f["text"] == true
		}
	}
	for name, want := range map[string]bool{"blog-post.body": true, "blog-post.title": false, "essay.body": true, "essay.title": false} {
		if long[name] != want {
			t.Errorf("%s: long text is %v, want %v", name, long[name], want)
		}
	}
}
