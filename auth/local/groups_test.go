package local

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/gormi"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Article struct {
	gormi.Model
	Title string `json:"title" binding:"required"`
}

// site is a project with users, an Article resource guarded by model
// permissions, and an admin over all three models.
func site(t *testing.T, options admin.Options) (*gorf.Project, *App, *auth.JWT) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "site.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Article{}); err != nil {
		t.Fatal(err)
	}
	tokens, _ := auth.NewHMAC([]byte("a-secret-that-is-long-enough-to-use!"))
	provider, _ := auth.NewHMAC([]byte("the-outside-provider's-own-secret-key"))
	users, err := New(db, tokens)
	if err != nil {
		t.Fatal(err)
	}
	if inDynamo {
		users = usersInDynamo(t, tokens)
	}
	users.Accept(provider, External{GroupsClaim: "groups"})

	articles := gormi.MustRepository[Article](db)
	options.Login = users.Login
	adminSite := admin.New(options)
	users.Admin(adminSite)
	admin.Register(adminSite, articles)
	api := &gorf.BaseApp{Title: "articles", RoutesFunc: func(r *gorf.Router) {
		(&gorf.ViewSet[Article]{Repo: articles, Permissions: []gorf.Permission{gorf.ModelPermissions("article")}}).Register(r, "/articles")
	}}
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{tokens, provider}}, users, api, adminSite)
	if err != nil {
		t.Fatal(err)
	}
	return p, users, provider
}

func login(t *testing.T, users *App, email string) string {
	t.Helper()
	token, err := users.Login(t.Context(), email, "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestGroupsGiveTheirPermissions(t *testing.T) {
	p, users, _ := site(t, admin.Options{})
	ctx := t.Context()
	if _, err := users.CreateGroup(ctx, "editors", "view_article", "add_article"); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"editor@example.com", "plain@example.com", "own@example.com"} {
		if _, err := users.CreateUser(ctx, email, "correct horse", false); err != nil {
			t.Fatal(err)
		}
	}
	if err := users.AddToGroup(ctx, "editor@example.com", "editors"); err != nil {
		t.Fatal(err)
	}
	own, _ := users.byEmail(ctx, "own@example.com")
	own.Permissions = []string{"view_article"}
	if err := users.Repo.Update(ctx, own.ID(), own); err != nil {
		t.Fatal(err)
	}
	root, err := users.EnsureAdmin(ctx, "root@example.com")
	if err != nil || root != "" {
		t.Fatalf("there are users already: %q, %v", root, err)
	}

	check := func(name, email, method, path, body string, want int) {
		t.Helper()
		if status, reply := call(p, method, path, body, login(t, users, email)); status != want {
			t.Errorf("%s: got %d %v, want %d", name, status, reply, want)
		}
	}
	check("someone in no group", "plain@example.com", "GET", "/articles", "", http.StatusForbidden)
	check("a group's permission", "editor@example.com", "POST", "/articles", `{"title":"A"}`, http.StatusCreated)
	check("a group's other permission", "editor@example.com", "GET", "/articles", "", http.StatusOK)
	check("what the group does not allow", "editor@example.com", "DELETE", "/articles/1", "", http.StatusForbidden)
	check("a permission of one's own", "own@example.com", "GET", "/articles", "", http.StatusOK)
	check("beyond one's own", "own@example.com", "POST", "/articles", `{"title":"B"}`, http.StatusForbidden)

	// A change to a group holds at the next request, with the same token.
	token := login(t, users, "editor@example.com")
	group, _ := users.group(ctx, "editors")
	group.Permissions = []string{"view_article"}
	if err := users.Groups.Update(ctx, "1", group); err != nil {
		t.Fatal(err)
	}
	if status, _ := call(p, "POST", "/articles", `{"title":"C"}`, token); status != http.StatusForbidden {
		t.Errorf("after the group lost add_article: got %d", status)
	}
}

func TestASuperuserHasEveryPermissionWhileActive(t *testing.T) {
	user := &User{Superuser: true, Active: true}
	if !user.HasPerm("anything_at_all") {
		t.Error("an active superuser lacks a permission")
	}
	user.Active = false
	if user.HasPerm("anything_at_all") {
		t.Error("an inactive superuser still has permissions")
	}
	member := &User{Active: false, Permissions: []string{"view_article"}}
	if member.HasPerm("view_article") {
		t.Error("an inactive user still has their permission")
	}
}

func TestTheAdminAsksForModelPermissions(t *testing.T) {
	p, users, _ := site(t, admin.Options{})
	ctx := t.Context()
	if _, err := users.CreateGroup(ctx, "editors", "view_article", "change_article"); err != nil {
		t.Fatal(err)
	}
	staff, _ := users.CreateUser(ctx, "staff@example.com", "correct horse", true)
	staff.Groups = []string{"editors"}
	if err := users.Repo.Update(ctx, staff.ID(), staff); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Manage(ctx, []string{"createsuperuser", "root@example.com"}, strings.NewReader("correct horse\n"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	token := login(t, users, "staff@example.com")

	// Staff see only the models they may view, and what they may do.
	_, index := call(p, "GET", "/admin/api", "", token)
	models := index["models"].([]any)
	if len(models) != 1 {
		t.Fatalf("staff see %d models, want the one they may view: %v", len(models), models)
	}
	article := models[0].(map[string]any)
	can := article["can"].(map[string]any)
	if article["slug"] != "article" || can["add"] != false || can["change"] != true || can["delete"] != false {
		t.Errorf("got %v with %v", article["slug"], can)
	}
	for path, want := range map[string]int{"/admin/api/article": http.StatusOK, "/admin/api/user": http.StatusForbidden, "/admin/api/group": http.StatusForbidden} {
		if status, _ := call(p, "GET", path, "", token); status != want {
			t.Errorf("GET %s: got %d, want %d", path, status, want)
		}
	}
	if status, _ := call(p, "POST", "/admin/api/article", `{"title":"A"}`, token); status != http.StatusForbidden {
		t.Errorf("adding without add_article: got %d", status)
	}
	// Staff cannot make themselves a superuser.
	if status, _ := call(p, "PATCH", "/admin/api/user/"+staff.ID(), `{"superuser":true}`, token); status != http.StatusForbidden {
		t.Errorf("changing a user without change_user: got %d", status)
	}

	// A superuser sees everything, with the choices for the boxes to tick.
	root := login(t, users, "root@example.com")
	_, index = call(p, "GET", "/admin/api", "", root)
	if models = index["models"].([]any); len(models) != 3 {
		t.Fatalf("a superuser sees %d models, want 3", len(models))
	}
	for _, m := range models {
		model := m.(map[string]any)
		if model["slug"] != "user" {
			continue
		}
		choices := model["choices"].(map[string]any)
		if got := choices["groups"].([]any); len(got) != 1 || got[0] != "editors" {
			t.Errorf("the groups to choose from: %v", got)
		}
		perms := choices["permissions"].([]any)
		for _, want := range []string{"view_user", "change_group", "add_article", "delete_article"} {
			if !slices.Contains(perms, any(want)) {
				t.Errorf("the permissions to choose from lack %s: %v", want, perms)
			}
		}
	}
	// And manages groups from the admin.
	status, made := call(p, "POST", "/admin/api/group", `{"name":"readers","permissions":["view_article"]}`, root)
	if status != http.StatusCreated || len(made["permissions"].([]any)) != 1 {
		t.Fatalf("making a group: got %d %v", status, made)
	}
	status, changed := call(p, "PATCH", "/admin/api/user/"+staff.ID(), `{"groups":["readers"]}`, root)
	if status != http.StatusOK || changed["groups"].([]any)[0] != "readers" {
		t.Fatalf("putting a user in a group: got %d %v", status, changed)
	}
	if status, _ := call(p, "PATCH", "/admin/api/article/1", `{"title":"x"}`, token); status != http.StatusForbidden {
		t.Errorf("the user still changes articles after leaving the editors: got %d", status)
	}
	// The password's hash survives an edit in the admin, and is not shown.
	if _, shown := changed["password_hash"]; shown {
		t.Error("the admin shows the password's hash")
	}
	if _, err := users.Login(ctx, "staff@example.com", "correct horse"); err != nil {
		t.Errorf("after an edit in the admin the user cannot sign in: %v", err)
	}
}

func TestTheAdminCanBeSwitchedOff(t *testing.T) {
	p, users, _ := site(t, admin.Options{Disabled: true})
	if _, err := users.Manage(t.Context(), []string{"createsuperuser", "root@example.com"}, strings.NewReader("correct horse\n"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	root := login(t, users, "root@example.com")
	for _, path := range []string{"/admin", "/admin/api", "/admin/api/config", "/admin/api/user"} {
		if status, _ := call(p, "GET", path, "", root); status != http.StatusNotFound {
			t.Errorf("GET %s: got %d, want 404", path, status)
		}
	}
	if status, _ := call(p, "POST", "/admin/api/login", `{"username":"root@example.com","password":"correct horse"}`, ""); status != http.StatusNotFound {
		t.Errorf("the admin's login: got %d, want 404", status)
	}
	// The rest of the project is as it was.
	if status, _ := call(p, "GET", "/articles", "", root); status != http.StatusOK {
		t.Errorf("the API: got %d", status)
	}
}

// from signs a token as the outside provider would.
func from(t *testing.T, provider *auth.JWT, claims jwt.MapClaims) string {
	t.Helper()
	token, err := provider.Sign(claims, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestOutsideUsersGetAUserHere(t *testing.T) {
	p, users, provider := site(t, admin.Options{})
	ctx := t.Context()
	if _, err := users.CreateGroup(ctx, "editors", "view_article"); err != nil {
		t.Fatal(err)
	}
	if _, err := users.CreateGroup(ctx, "local-only", "delete_article"); err != nil {
		t.Fatal(err)
	}
	claims := jwt.MapClaims{"iss": "https://id.example", "sub": "abc", "email": "Maria@Example.com", "name": "Maria", "groups": []string{"editors", "unknown-here"}}
	token := from(t, provider, claims)

	// The first request makes the user; the groups come from the claim.
	if status, reply := call(p, "GET", "/articles", "", token); status != http.StatusOK {
		t.Fatalf("got %d %v", status, reply)
	}
	maria, err := users.byEmail(ctx, "maria@example.com")
	if err != nil || maria.Subject == nil || *maria.Subject != "https://id.example|abc" || maria.Name != "Maria" || maria.Staff || maria.PasswordHash != "" {
		t.Fatalf("stored %+v, %v", maria, err)
	}
	if !slices.Equal(maria.Groups, []string{"editors"}) {
		t.Errorf("groups %v: only those that exist here are taken", maria.Groups)
	}
	// A second request makes no second user.
	call(p, "GET", "/articles", "", token)
	if found, _ := users.Repo.List(ctx, gorf.Query{Limit: 10}); len(found.Items) != 1 {
		t.Errorf("there are %d users, want 1", len(found.Items))
	}
	// Nobody signs in as them with a password.
	if _, err := users.Login(ctx, "maria@example.com", ""); err == nil {
		t.Error("an outside user signed in with an empty password")
	}

	// Leaving the group at the provider takes the permission away here.
	claims["groups"] = []string{}
	if status, _ := call(p, "GET", "/articles", "", from(t, provider, claims)); status != http.StatusForbidden {
		t.Errorf("after leaving the group: got %d", status)
	}

	// An account made inactive here is shut out, whatever the provider says.
	maria, _ = users.byEmail(ctx, "maria@example.com")
	maria.Active = false
	if err := users.Repo.Update(ctx, maria.ID(), maria); err != nil {
		t.Fatal(err)
	}
	if status, _ := call(p, "GET", "/auth/me", "", token); status != http.StatusUnauthorized {
		t.Errorf("an inactive outside user: got %d", status)
	}
}

func TestAnOutsideUserIsNeverJoinedToAnotherByEmail(t *testing.T) {
	p, users, provider := site(t, admin.Options{})
	ctx := t.Context()
	if _, err := users.Manage(ctx, []string{"createsuperuser", "root@example.com"}, strings.NewReader("correct horse\n"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	// Someone signs up at the provider with the superuser's address.
	token := from(t, provider, jwt.MapClaims{"iss": "https://id.example", "sub": "mallory", "email": "root@example.com"})
	status, me := call(p, "GET", "/auth/me", "", token)
	if status != http.StatusOK || me["superuser"] != false || me["staff"] != false || me["email"] == "root@example.com" {
		t.Fatalf("got %d %v", status, me)
	}
	if status, _ := call(p, "GET", "/admin/api", "", token); status != http.StatusForbidden {
		t.Errorf("the admin for them: got %d", status)
	}
	// The same subject at another provider is another person.
	other := from(t, provider, jwt.MapClaims{"iss": "https://other.example", "sub": "mallory"})
	_, second := call(p, "GET", "/auth/me", "", other)
	if second["id"] == me["id"] {
		t.Error("two providers' users were taken for one")
	}
	// A token without a subject is nobody.
	if status, _ := call(p, "GET", "/auth/me", "", from(t, provider, jwt.MapClaims{"iss": "https://id.example"})); status != http.StatusUnauthorized {
		t.Errorf("a token with no subject: got %d", status)
	}
}

func TestGroupCommands(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	var out bytes.Buffer
	run := func(args ...string) error {
		_, err := users.Manage(ctx, args, strings.NewReader(""), &out)
		return err
	}
	if _, err := users.CreateUser(ctx, "tom@example.com", "correct horse", false); err != nil {
		t.Fatal(err)
	}
	if err := run("creategroup", "editors", "view_article", "add_article"); err != nil {
		t.Fatal(err)
	}
	if err := run("addtogroup", "tom@example.com", "editors"); err != nil {
		t.Fatal(err)
	}
	if err := run("addtogroup", "tom@example.com", "editors"); err != nil {
		t.Fatalf("a second time: %v", err)
	}
	tom, _ := users.byEmail(ctx, "tom@example.com")
	if !slices.Equal(tom.Groups, []string{"editors"}) {
		t.Errorf("groups %v", tom.Groups)
	}
	for name, args := range map[string][]string{
		"a group twice": {"creategroup", "editors"}, "no name": {"creategroup"},
		"no such group": {"addtogroup", "tom@example.com", "writers"}, "no such user": {"addtogroup", "x@example.com", "editors"},
		"too few": {"addtogroup", "tom@example.com"},
	} {
		if err := run(args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestGroupsNeedANameOfTheirOwn(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	if _, err := users.CreateGroup(ctx, "  "); err == nil {
		t.Error("a group with no name was accepted")
	}
	group, err := users.CreateGroup(ctx, " editors ")
	if err != nil || group.Name != "editors" || len(group.Permissions) != 0 {
		t.Fatalf("got %+v, %v", group, err)
	}
	if _, err := users.CreateGroup(ctx, "editors"); err == nil {
		t.Error("a second group of the same name was accepted")
	}
}

func TestSignInsLastAsLongAsTheAppSays(t *testing.T) {
	_, users := setup(t)
	if got := users.lifetime(); got != 12*time.Hour {
		t.Errorf("unless set a sign-in lasts %s, want 12h", got)
	}
	users.TokenLifetime = time.Minute
	if got := users.lifetime(); got != time.Minute {
		t.Errorf("a sign-in lasts %s, want the minute it was set to", got)
	}
}

func TestOnlyUsersWithAPasswordHereChangeIt(t *testing.T) {
	p, users, provider := site(t, admin.Options{})
	token := from(t, provider, jwt.MapClaims{"iss": "https://id.example", "sub": "abc"})
	// Someone from outside has no password here to prove they know.
	if status, reply := call(p, "POST", "/auth/password", `{"current":"","new":"battery staple"}`, token); status != http.StatusBadRequest {
		t.Errorf("an outside user changing a password: got %d %v", status, reply)
	}
	if _, err := users.CreateUser(t.Context(), "tom@example.com", "correct horse", false); err != nil {
		t.Fatal(err)
	}
	own := login(t, users, "tom@example.com")
	for name, body := range map[string]string{"nothing": ``, "no new password": `{"current":"correct horse"}`, "not JSON": `{`} {
		if status, _ := call(p, "POST", "/auth/password", body, own); status != http.StatusBadRequest {
			t.Errorf("%s: got %d", name, status)
		}
	}
}

func TestTheFirstUserIsMadeOnce(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	if _, err := users.EnsureAdmin(ctx, "not an email"); err == nil {
		t.Error("a first user with no email address was made")
	}
	password, err := users.EnsureAdmin(ctx, "root@example.com")
	if err != nil || len(password) < 16 {
		t.Fatalf("a password of %d characters, %v", len(password), err)
	}
	root, err := users.byEmail(ctx, "root@example.com")
	if err != nil || !root.Superuser || !root.IsStaff() {
		t.Fatalf("the first user is %+v, %v", root, err)
	}
	if _, err := users.Login(ctx, "root@example.com", password); err != nil {
		t.Errorf("the first user cannot sign in with the password shown: %v", err)
	}
	if again, err := users.EnsureAdmin(ctx, "other@example.com"); err != nil || again != "" {
		t.Errorf("a second first user: %q, %v", again, err)
	}
}

// failing reads nothing, as a closed terminal would.
type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("gone") }

func TestAPasswordMustBeGiven(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	var out bytes.Buffer
	for name, in := range map[string]io.Reader{"nothing piped in": strings.NewReader(""), "input that fails": failing{}} {
		if _, err := users.Manage(ctx, []string{"createuser", "a@example.com"}, in, &out); err == nil {
			t.Errorf("%s: a user was made with no password", name)
		}
	}
	// A last line with no line break is still a password; a Windows line
	// ending is not part of it.
	if _, err := users.Manage(ctx, []string{"createuser", "b@example.com"}, strings.NewReader("correct horse"), &out); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Manage(ctx, []string{"createuser", "c@example.com"}, strings.NewReader("correct horse\r\n"), &out); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"b@example.com", "c@example.com"} {
		if _, err := users.Login(ctx, email, "correct horse"); err != nil {
			t.Errorf("%s cannot sign in: %v", email, err)
		}
	}
}

func TestTheAdminSetsAUsersPassword(t *testing.T) {
	p, users, _ := site(t, admin.Options{})
	ctx := t.Context()
	if _, err := users.Manage(ctx, []string{"createsuperuser", "root@example.com"}, strings.NewReader("correct horse\n"), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	root := login(t, users, "root@example.com")

	// A user made in the admin has no password and cannot sign in.
	status, made := call(p, "POST", "/admin/api/user", `{"email":"new@example.com","staff":true,"active":true}`, root)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, made)
	}
	if _, err := users.Login(ctx, "new@example.com", ""); err == nil {
		t.Fatal("a user with no password signed in")
	}
	path := "/admin/api/user/" + toID(made["id"]) + "/password"

	if status, reply := call(p, "PUT", path, `{"value":"short"}`, root); status != http.StatusBadRequest {
		t.Fatalf("a short password: %d %v", status, reply)
	}
	if status, _ := call(p, "PUT", path, `{"value":"battery staple"}`, root); status != http.StatusNoContent {
		t.Fatalf("set: %d", status)
	}
	if _, err := users.Login(ctx, "new@example.com", "battery staple"); err != nil {
		t.Fatalf("the new password does not sign in: %v", err)
	}

	// It is never part of what the admin shows.
	_, shown := call(p, "GET", "/admin/api/user/"+toID(made["id"]), "", root)
	for key := range shown {
		if strings.Contains(key, "password") {
			t.Errorf("the user's page shows %q", key)
		}
	}

	// Staff without change_user set nobody's password.
	staff, err := users.Login(ctx, "new@example.com", "battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := call(p, "PUT", "/admin/api/user/1/password", `{"value":"another one!"}`, staff); status != http.StatusForbidden {
		t.Errorf("staff without the permission: %d", status)
	}
	if _, err := users.Login(ctx, "root@example.com", "correct horse"); err != nil {
		t.Errorf("root's password was changed: %v", err)
	}
}

func toID(v any) string { return strconv.Itoa(int(v.(float64))) }
