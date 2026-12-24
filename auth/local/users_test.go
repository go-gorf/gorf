package local

import (
	"encoding/json"
	"errors"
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

func setup(t *testing.T) (*gorf.Project, *App) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "users.sqlite")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewHMAC([]byte("a-secret-that-is-long-enough-to-use!"))
	if err != nil {
		t.Fatal(err)
	}
	users, err := New(db, tokens)
	if err != nil {
		t.Fatal(err)
	}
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
