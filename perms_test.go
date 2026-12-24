package gorf_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// holder is a user with a set of permissions, named in the header.
type holder map[string]bool

func (h holder) ID() string               { return "holder" }
func (h holder) HasPerm(perm string) bool { return h[perm] }

type permAuth struct{}

func (permAuth) Authenticate(c *gin.Context) (gorf.User, error) {
	switch perms := c.GetHeader("X-Perms"); {
	case perms == "":
		return nil, nil
	case perms == "plain":
		return signedIn("someone"), nil // a user who cannot be asked
	default:
		h := holder{}
		for _, p := range splitComma(perms) {
			h[p] = true
		}
		return h, nil
	}
}

func splitComma(s string) (out []string) {
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}

func TestPermissionNamesAreDjangos(t *testing.T) {
	for action, want := range map[gorf.Action]string{
		gorf.ActionList: "view_todo", gorf.ActionRetrieve: "view_todo", gorf.ActionCreate: "add_todo",
		gorf.ActionUpdate: "change_todo", gorf.ActionDelete: "delete_todo",
	} {
		if got := gorf.PermissionName(action, "todo"); got != want {
			t.Errorf("%s: got %s, want %s", action, got, want)
		}
	}
}

func TestModelPermissions(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) {
		v.Permissions = []gorf.Permission{gorf.ModelPermissions("todo")}
	})
	check := func(name, perms, method, path, body string, want int) {
		t.Helper()
		var headers []string
		if perms != "" {
			headers = []string{"X-Perms", perms}
		}
		if status, reply := a.do(method, path, body, headers...); status != want {
			t.Errorf("%s: got %d %v, want %d", name, status, reply, want)
		}
	}
	check("nobody", "", "GET", "/api/todos", "", http.StatusUnauthorized)
	check("a user who cannot be asked", "plain", "GET", "/api/todos", "", http.StatusForbidden)
	check("viewing without view", "add_todo", "GET", "/api/todos", "", http.StatusForbidden)
	check("viewing", "view_todo", "GET", "/api/todos", "", http.StatusOK)
	check("adding without add", "view_todo,change_todo", "POST", "/api/todos", `{"title":"A"}`, http.StatusForbidden)
	check("adding", "add_todo", "POST", "/api/todos", `{"title":"A"}`, http.StatusCreated)
	check("retrieving", "view_todo", "GET", "/api/todos/1", "", http.StatusOK)
	check("changing without change", "view_todo,add_todo,delete_todo", "PATCH", "/api/todos/1", `{"done":true}`, http.StatusForbidden)
	check("changing", "change_todo", "PATCH", "/api/todos/1", `{"done":true}`, http.StatusOK)
	check("replacing", "change_todo", "PUT", "/api/todos/1", `{"title":"B"}`, http.StatusOK)
	check("another model's permission", "delete_note", "DELETE", "/api/todos/1", "", http.StatusForbidden)
	check("deleting", "delete_todo", "DELETE", "/api/todos/1", "", http.StatusNoContent)
}

func TestHasPerm(t *testing.T) {
	a := newAPI(t, func(v *gorf.ViewSet[Todo]) {
		v.Permissions = []gorf.Permission{gorf.HasPerm("publish_todo")}
	})
	if status, _ := a.do("GET", "/api/todos", "", "X-Perms", "view_todo"); status != http.StatusForbidden {
		t.Errorf("without the permission: got %d", status)
	}
	if status, _ := a.do("GET", "/api/todos", "", "X-Perms", "publish_todo"); status != http.StatusOK {
		t.Errorf("with the permission: got %d", status)
	}
}

// refuser understands the X-Key header and accepts one key.
type refuser struct{ key string }

func (r refuser) Authenticate(c *gin.Context) (gorf.User, error) {
	switch sent := c.GetHeader("X-Key"); sent {
	case "":
		return nil, nil
	case r.key:
		return signedIn("holder of " + r.key), nil
	}
	return nil, gorf.Unauthorized("wrong key for " + r.key)
}

// Two authenticators may read the same header. One refusing must not shut
// out a request the other accepts, and a request neither accepts is
// still refused.
func TestOneAuthenticatorRefusingLeavesTheNextToDecide(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app := &gorf.BaseApp{Title: "who", RoutesFunc: func(r *gorf.Router) {
		r.GET("/who", gorf.Require(gorf.ActionRetrieve, gorf.IsAuthenticated), func(c *gin.Context) {
			user, _ := gorf.CurrentUser(c)
			c.JSON(http.StatusOK, gin.H{"user": user.ID()})
		})
	}}
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{refuser{"first"}, refuser{"second"}}}, app)
	if err != nil {
		t.Fatal(err)
	}
	a := &api{t: t, p: p}
	for key, want := range map[string]string{"first": "holder of first", "second": "holder of second"} {
		if status, reply := a.do("GET", "/who", "", "X-Key", key); status != http.StatusOK || reply["user"] != want {
			t.Errorf("the key %q: got %d %v", key, status, reply)
		}
	}
	status, reply := a.do("GET", "/who", "", "X-Key", "neither")
	if status != http.StatusUnauthorized || reply["message"] != "wrong key for first" {
		t.Errorf("a key neither accepts: got %d %v", status, reply)
	}
	if status, _ := a.do("GET", "/who", ""); status != http.StatusUnauthorized {
		t.Errorf("no key: got %d", status)
	}
}

// named is a user with a name to show.
type named struct{ id, name string }

func (n named) ID() string       { return n.id }
func (n named) Username() string { return n.name }

func TestUsernameIsTheNameAUserGivesElseTheirID(t *testing.T) {
	for _, c := range []struct {
		user gorf.User
		want string
	}{
		{named{"7", "maria@example.com"}, "maria@example.com"},
		{named{"7", ""}, "7"},
		{holder{}, "holder"},
	} {
		if got := gorf.Username(c.user); got != c.want {
			t.Errorf("%#v: got %q, want %q", c.user, got, c.want)
		}
	}
}
