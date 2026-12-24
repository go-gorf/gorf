package admin_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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

type Ticket struct {
	gormi.Model
	Title  string   `json:"title" binding:"required"`
	Status string   `json:"status"`
	Labels []string `json:"labels" gorm:"serializer:json"`
}

// holder is staff with the permissions named in the X-Perms header.
type holder []string

func (h holder) ID() string               { return "holder" }
func (h holder) IsStaff() bool            { return true }
func (h holder) HasPerm(perm string) bool { return slices.Contains(h, perm) }

type byPerms struct{}

func (byPerms) Authenticate(c *gin.Context) (gorf.User, error) {
	if perms := c.GetHeader("X-Perms"); perms != "" {
		return holder(strings.Split(perms, ",")), nil
	}
	return nil, nil
}

func tickets(t *testing.T, options admin.ModelOptions) (*gorf.Project, *admin.Site) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Ticket{}, &BlogPost{}); err != nil {
		t.Fatal(err)
	}
	site := admin.New(admin.Options{})
	admin.Register(site, gormi.MustRepository[Ticket](db), options)
	admin.Register(site, gormi.MustRepository[BlogPost](db))
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{byPerms{}}}, site)
	if err != nil {
		t.Fatal(err)
	}
	return p, site
}

func newRequest(method, path, body string) *http.Request {
	return httptest.NewRequest(method, path, strings.NewReader(body))
}

func send(p *gorf.Project, req *http.Request) (int, map[string]any) {
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func as(t *testing.T, p *gorf.Project, perms, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := newRequest(method, path, body)
	req.Header.Set("X-Perms", perms)
	return send(p, req)
}

func TestASiteListsItsModelsPermissions(t *testing.T) {
	_, site := tickets(t, admin.ModelOptions{Permission: "case"})
	want := []string{"view_case", "add_case", "change_case", "delete_case", "view_blogpost", "add_blogpost", "change_blogpost", "delete_blogpost"}
	if got := site.Permissions(); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStaffSeeWhatTheirPermissionsAllow(t *testing.T) {
	statuses := func(context.Context) ([]string, error) { return []string{"open", "closed"}, nil }
	none := func(context.Context) ([]string, error) { return nil, nil }
	p, _ := tickets(t, admin.ModelOptions{Choices: map[string]admin.Choices{"status": statuses, "labels": none}})

	// With no permission at all the site opens, empty.
	status, index := as(t, p, "nothing", "GET", "/admin/api", "")
	if status != http.StatusOK || len(index["models"].([]any)) != 0 {
		t.Fatalf("got %d %v", status, index)
	}

	_, index = as(t, p, "view_ticket,add_ticket", "GET", "/admin/api", "")
	models := index["models"].([]any)
	if len(models) != 1 {
		t.Fatalf("%d models are shown, want the one that may be viewed", len(models))
	}
	ticket := models[0].(map[string]any)
	can := ticket["can"].(map[string]any)
	if can["add"] != true || can["change"] != false || can["delete"] != false {
		t.Errorf("may do %v", can)
	}
	choices := ticket["choices"].(map[string]any)
	if got := choices["status"].([]any); len(got) != 2 || got[0] != "open" {
		t.Errorf("the statuses to choose from: %v", got)
	}
	// Nothing to choose from is an empty list, not a missing one.
	if got, ok := choices["labels"].([]any); !ok || len(got) != 0 {
		t.Errorf("the labels to choose from: %v", choices["labels"])
	}

	for _, c := range []struct {
		name, perms, method, path, body string
		want                            int
	}{
		{"adding", "view_ticket,add_ticket", "POST", "/admin/api/ticket", `{"title":"A"}`, http.StatusCreated},
		{"changing without change", "view_ticket,add_ticket", "PATCH", "/admin/api/ticket/1", `{"title":"B"}`, http.StatusForbidden},
		{"deleting without delete", "view_ticket,change_ticket", "DELETE", "/admin/api/ticket/1", "", http.StatusForbidden},
		{"another model", "view_ticket", "GET", "/admin/api/blog-post", "", http.StatusForbidden},
		{"changing", "change_ticket", "PATCH", "/admin/api/ticket/1", `{"title":"B"}`, http.StatusOK},
		{"deleting", "delete_ticket", "DELETE", "/admin/api/ticket/1", "", http.StatusNoContent},
	} {
		if status, reply := as(t, p, c.perms, c.method, c.path, c.body); status != c.want {
			t.Errorf("%s: got %d %v, want %d", c.name, status, reply, c.want)
		}
	}
	if status, _ := send(p, newRequest("GET", "/admin/api/ticket", "")); status != http.StatusUnauthorized {
		t.Errorf("not signed in: got %d", status)
	}
}

func TestChoicesThatCannotBeReadFailTheRequest(t *testing.T) {
	broken := func(context.Context) ([]string, error) { return nil, errors.New("the database is away") }
	p, _ := tickets(t, admin.ModelOptions{Choices: map[string]admin.Choices{"status": broken}})
	status, reply := as(t, p, "view_ticket", "GET", "/admin/api", "")
	if status != http.StatusInternalServerError {
		t.Fatalf("got %d %v", status, reply)
	}
	if message, _ := reply["message"].(string); strings.Contains(message, "database") {
		t.Errorf("the reply tells the client what went wrong inside: %q", message)
	}
}

func TestChoicesMustNameAFieldTheModelHas(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("choices for a field the model lacks were accepted")
		}
	}()
	tickets(t, admin.ModelOptions{Choices: map[string]admin.Choices{"colour": nil}})
}

func TestASecretIsSetByWhoeverMayChangeTheObject(t *testing.T) {
	set := map[string]string{}
	p, _ := tickets(t, admin.ModelOptions{Secrets: []admin.Secret{{
		Name: "pin",
		Help: "Four digits.",
		Set: func(_ context.Context, id, value string) error {
			if len(value) != 4 {
				return gorf.Invalid(map[string]string{"pin": "must be four digits"})
			}
			set[id] = value
			return nil
		},
	}}})
	as := func(perms, method, path, body string) (int, map[string]any) {
		req := newRequest(method, path, body)
		req.Header.Set("X-Perms", perms)
		return send(p, req)
	}
	all := "view_ticket,add_ticket,change_ticket"
	if status, _ := as(all, "POST", "/admin/api/ticket", `{"title":"Door"}`); status != http.StatusCreated {
		t.Fatalf("create: %d", status)
	}

	// The pages are told of the secret, and never given a value for it.
	_, index := as(all, "GET", "/admin/api", "")
	ticket := index["models"].([]any)[0].(map[string]any)
	secrets, _ := json.Marshal(ticket["secrets"])
	if string(secrets) != `[{"help":"Four digits.","name":"pin"}]` {
		t.Errorf("secrets: %s", secrets)
	}
	if _, got := as(all, "GET", "/admin/api/ticket/1", ""); got["pin"] != nil {
		t.Errorf("a secret was shown: %v", got)
	}

	for _, c := range []struct {
		name, perms, path, body string
		want                    int
	}{
		{"without change_ticket", "view_ticket,add_ticket", "/admin/api/ticket/1/pin", `{"value":"1234"}`, http.StatusForbidden},
		{"an object that is not there", all, "/admin/api/ticket/9/pin", `{"value":"1234"}`, http.StatusNotFound},
		{"nothing typed", all, "/admin/api/ticket/1/pin", `{"value":""}`, http.StatusBadRequest},
		{"not JSON", all, "/admin/api/ticket/1/pin", `1234`, http.StatusBadRequest},
		{"a value Set refuses", all, "/admin/api/ticket/1/pin", `{"value":"12"}`, http.StatusBadRequest},
	} {
		if status, _ := as(c.perms, "PUT", c.path, c.body); status != c.want {
			t.Errorf("%s: got %d, want %d", c.name, status, c.want)
		}
	}
	if len(set) != 0 {
		t.Fatalf("a refused request set a secret: %v", set)
	}
	_, refused := as(all, "PUT", "/admin/api/ticket/1/pin", `{"value":"12"}`)
	if fields, _ := refused["fields"].(map[string]any); fields["pin"] != "must be four digits" {
		t.Errorf("the reason is not beside the field: %v", refused)
	}

	if status, _ := as(all, "PUT", "/admin/api/ticket/1/pin", `{"value":"1234"}`); status != http.StatusNoContent {
		t.Fatalf("set: %d", status)
	}
	if set["1"] != "1234" {
		t.Errorf("Set was given %v", set)
	}
}

func TestASecretThatCannotWorkPanicsAtStartup(t *testing.T) {
	set := func(context.Context, string, string) error { return nil }
	for name, s := range map[string]admin.Secret{
		"no name":         {Set: set},
		"no Set":          {Name: "pin"},
		"a field's name":  {Name: "title", Set: set},
		"not a plain one": {Name: "My Pin", Set: set},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			tickets(t, admin.ModelOptions{Secrets: []admin.Secret{s}})
		}()
	}
}
