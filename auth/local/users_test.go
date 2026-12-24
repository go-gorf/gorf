package local

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/dynamo"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// inDynamo has every test of this package keep its users in DynamoDB
// (the stand-in that is in memory) and not in SQLite:
//
//	GORF_USERS_STORE=dynamo go test ./auth/local
var inDynamo = os.Getenv("GORF_USERS_STORE") == "dynamo"

// newUsers returns the users app over an empty store.
func newUsers(t *testing.T, tokens *auth.JWT) *App {
	t.Helper()
	if inDynamo {
		return usersInDynamo(t, tokens)
	}
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "users.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	users, err := New(db, tokens)
	if err != nil {
		t.Fatal(err)
	}
	return users
}

func usersInDynamo(t *testing.T, tokens *auth.JWT) *App {
	t.Helper()
	client := dynamo.NewMemory()
	users, err := NewWith(Stores{
		Users:  dynamo.MustRepository[User](client, "users"),
		Groups: dynamo.MustRepository[Group](client, "groups"),
	}, tokens)
	if err != nil {
		t.Fatal(err)
	}
	return users
}

func setup(t *testing.T) (*gorf.Project, *App) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	tokens, err := auth.NewHMAC([]byte("a-secret-that-is-long-enough-to-use!"))
	if err != nil {
		t.Fatal(err)
	}
	users := newUsers(t, tokens)
	p, err := gorf.New(gorf.Settings{Authenticators: []gorf.Authenticator{tokens}}, users)
	if err != nil {
		t.Fatal(err)
	}
	return p, users
}

func call(p *gorf.Project, method, path, body, bearer string) (int, map[string]any) {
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

func TestLoginAndMe(t *testing.T) {
	p, users := setup(t)
	if _, err := users.CreateUser(t.Context(), " Tom@Example.com ", "correct horse", true); err != nil {
		t.Fatal(err)
	}

	status, reply := call(p, "POST", "/auth/login", `{"email":"tom@example.com","password":"correct horse"}`, "")
	if status != http.StatusOK || reply["token_type"] != "Bearer" || reply["expires_in"] != float64(12*60*60) {
		t.Fatalf("login: got %d %v", status, reply)
	}
	token := reply["token"].(string)

	status, me := call(p, "GET", "/auth/me", "", token)
	if status != http.StatusOK || me["email"] != "tom@example.com" || me["staff"] != true {
		t.Fatalf("me: got %d %v", status, me)
	}
	for _, secret := range []string{"PasswordHash", "password_hash", "password"} {
		if _, shown := me[secret]; shown {
			t.Errorf("the reply holds %s", secret)
		}
	}
	if status, _ := call(p, "GET", "/auth/me", "", ""); status != http.StatusUnauthorized {
		t.Fatalf("me without a token: got %d", status)
	}

	// The email is matched whatever its case.
	if status, _ := call(p, "POST", "/auth/login", `{"email":"TOM@example.com","password":"correct horse"}`, ""); status != http.StatusOK {
		t.Fatalf("an email in capitals: got %d", status)
	}
	// A wrong password and an unknown email are answered alike.
	_, wrong := call(p, "POST", "/auth/login", `{"email":"tom@example.com","password":"wrong horse"}`, "")
	status, unknown := call(p, "POST", "/auth/login", `{"email":"nobody@example.com","password":"correct horse"}`, "")
	if status != http.StatusUnauthorized || wrong["message"] != unknown["message"] {
		t.Fatalf("got %v and %v", wrong, unknown)
	}
	if status, _ := call(p, "POST", "/auth/login", `{"email":"tom@example.com"}`, ""); status != http.StatusBadRequest {
		t.Fatalf("no password: got %d", status)
	}
}

func TestAnAccountMadeInactiveIsShutOutAtOnce(t *testing.T) {
	p, users := setup(t)
	ctx := t.Context()
	user, err := users.CreateUser(ctx, "tom@example.com", "correct horse", true)
	if err != nil {
		t.Fatal(err)
	}
	token, err := users.Login(ctx, "tom@example.com", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !user.IsStaff() {
		t.Fatal("a staff user is not staff")
	}

	user.Active = false
	if err := users.Repo.Update(ctx, user.ID(), user); err != nil {
		t.Fatal(err)
	}
	if status, _ := call(p, "GET", "/auth/me", "", token); status != http.StatusUnauthorized {
		t.Fatalf("a token of an inactive account: got %d", status)
	}
	if _, err := users.Login(ctx, "tom@example.com", "correct horse"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("an inactive account signed in: %v", err)
	}
	if user.IsStaff() {
		t.Fatal("an inactive user is still staff")
	}
}

func TestPasswordsAreHashedAndChecked(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	user, err := users.CreateUser(ctx, "tom@example.com", "correct horse", false)
	if err != nil {
		t.Fatal(err)
	}
	if user.PasswordHash == "" || strings.Contains(user.PasswordHash, "correct horse") {
		t.Fatalf("the password is kept as %q", user.PasswordHash)
	}

	bad := func(name, email, password string) {
		t.Helper()
		var refused *gorf.Error
		if _, err := users.CreateUser(ctx, email, password, false); !errors.As(err, &refused) || refused.Status != http.StatusBadRequest {
			t.Errorf("%s: got %v", name, err)
		}
	}
	bad("a short password", "a@example.com", "short")
	bad("a password bcrypt would cut", "a@example.com", strings.Repeat("x", 73))
	bad("no email", "", "correct horse")
	bad("not an email", "tom", "correct horse")
	bad("an email in use", "TOM@example.com", "correct horse")

	if err := users.SetPassword(ctx, "tom@example.com", "battery staple"); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Login(ctx, "tom@example.com", "correct horse"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("the old password still works: %v", err)
	}
	if _, err := users.Login(ctx, "tom@example.com", "battery staple"); err != nil {
		t.Fatalf("the new password: %v", err)
	}
	if err := users.SetPassword(ctx, "nobody@example.com", "battery staple"); !errors.Is(err, gorf.ErrNotFound) {
		t.Fatalf("a password for nobody: %v", err)
	}
}

func TestEnsureAdmin(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	password, err := users.EnsureAdmin(ctx, "admin@example.com")
	if err != nil || len(password) < 16 {
		t.Fatalf("got %q, %v", password, err)
	}
	if _, err := users.Login(ctx, "admin@example.com", password); err != nil {
		t.Fatalf("the first admin cannot sign in: %v", err)
	}
	again, err := users.EnsureAdmin(ctx, "other@example.com")
	if err != nil || again != "" {
		t.Fatalf("a second call made another user: %q, %v", again, err)
	}
}

func TestNeedsTokensItCanSign(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer server.Close()
	published, err := auth.NewJWKS(t.Context(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(nil, published); err == nil {
		t.Fatal("tokens that cannot be signed here were accepted")
	}
}

func TestAUserChangesTheirOwnPassword(t *testing.T) {
	p, users := setup(t)
	ctx := t.Context()
	if _, err := users.CreateUser(ctx, "tom@example.com", "correct horse", false); err != nil {
		t.Fatal(err)
	}
	token, _ := users.Login(ctx, "tom@example.com", "correct horse")

	if status, _ := call(p, "POST", "/auth/password", `{"current":"correct horse","new":"battery staple"}`, ""); status != http.StatusUnauthorized {
		t.Fatalf("without signing in: got %d", status)
	}
	if status, _ := call(p, "POST", "/auth/password", `{"current":"a guess","new":"battery staple"}`, token); status != http.StatusBadRequest {
		t.Fatalf("without knowing the password: got %d", status)
	}
	if status, _ := call(p, "POST", "/auth/password", `{"current":"correct horse","new":"short"}`, token); status != http.StatusBadRequest {
		t.Fatalf("a short new password: got %d", status)
	}
	if status, reply := call(p, "POST", "/auth/password", `{"current":"correct horse","new":"battery staple"}`, token); status != http.StatusNoContent {
		t.Fatalf("got %d %v", status, reply)
	}
	if _, err := users.Login(ctx, "tom@example.com", "battery staple"); err != nil {
		t.Fatalf("the new password: %v", err)
	}
}

// The users need nothing of GORM: any two repositories keep them.
func TestUsersCanBeKeptInAnotherStore(t *testing.T) {
	ctx := t.Context()
	tokens, _ := auth.NewHMAC([]byte("a-secret-that-is-long-enough-to-use!"))
	if _, err := NewWith(Stores{}, tokens); err == nil {
		t.Error("an app with nowhere to keep its users was made")
	}
	users := usersInDynamo(t, tokens)
	if err := users.Setup(nil); err != nil {
		t.Fatalf("there are no tables for the app to make: %v", err)
	}

	password, err := users.EnsureAdmin(ctx, "first@example.com")
	if err != nil || password == "" {
		t.Fatalf("the first user: %v", err)
	}
	if again, err := users.EnsureAdmin(ctx, "second@example.com"); err != nil || again != "" {
		t.Fatalf("a second first user was made: %v", err)
	}
	if _, err := users.Login(ctx, "First@Example.com", password); err != nil {
		t.Fatalf("signing in: %v", err)
	}
	// The store holds an email to one user.
	_, err = users.CreateUser(ctx, "first@example.com", "another password", false)
	var refused *gorf.Error
	if !errors.As(err, &refused) || refused.Fields["email"] == "" {
		t.Fatalf("a second user with the email: %v", err)
	}

	if _, err := users.CreateGroup(ctx, "editors", "change_article"); err != nil {
		t.Fatal(err)
	}
	maria, err := users.CreateUser(ctx, "maria@example.com", "a long password", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.AddToGroup(ctx, "maria@example.com", "editors"); err != nil {
		t.Fatal(err)
	}
	if err := users.SetPassword(ctx, "maria@example.com", "a longer password"); err != nil {
		t.Fatal(err)
	}
	token, err := users.Login(ctx, "maria@example.com", "a longer password")
	if err != nil {
		t.Fatalf("signing in with the new password: %v", err)
	}
	claims, err := tokens.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	user, err := users.userOf(ctx, claims)
	if err != nil || user.ID() != maria.ID() {
		t.Fatalf("the token's user: %v, %v", user, err)
	}
	if holder, ok := user.(gorf.PermissionHolder); !ok || !holder.HasPerm("change_article") || holder.HasPerm("delete_article") {
		t.Error("the group's permissions did not reach the user")
	}
}
