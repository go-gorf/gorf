package local

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/go-gorf/gorf"
)

func TestCreateUserCommand(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	var out bytes.Buffer

	// The flags may come before or after the email.
	done, err := users.Manage(ctx, []string{"createuser", "Tom@Example.com", "--staff", "--name", "Tom"}, strings.NewReader("correct horse\n"), &out)
	if !done || err != nil {
		t.Fatalf("got %v, %v", done, err)
	}
	if !strings.Contains(out.String(), "staff user tom@example.com") {
		t.Errorf("it said %q", out.String())
	}
	if strings.Contains(out.String(), "correct horse") {
		t.Error("the password was printed")
	}
	user, err := users.byEmail(ctx, "tom@example.com")
	if err != nil || !user.Staff || !user.Active || user.Name != "Tom" {
		t.Fatalf("stored %+v, %v", user, err)
	}
	if _, err := users.Login(ctx, "tom@example.com", "correct horse"); err != nil {
		t.Fatalf("the new user cannot sign in: %v", err)
	}

	if _, err := users.Manage(ctx, []string{"createuser", "--name", "Maria", "maria@example.com"}, strings.NewReader("battery staple"), &out); err != nil {
		t.Fatalf("flags first, and a password with no line end: %v", err)
	}
	if maria, _ := users.byEmail(ctx, "maria@example.com"); maria == nil || maria.Staff || maria.Name != "Maria" {
		t.Fatalf("stored %+v", maria)
	}

	refused := func(name string, args []string, password string) {
		t.Helper()
		if done, err := users.Manage(ctx, args, strings.NewReader(password), &out); !done || err == nil {
			t.Errorf("%s: got %v, %v", name, done, err)
		}
	}
	refused("an email in use", []string{"createuser", "tom@example.com"}, "correct horse\n")
	refused("no email", []string{"createuser", "--staff"}, "correct horse\n")
	refused("two emails", []string{"createuser", "a@example.com", "b@example.com"}, "correct horse\n")
	refused("an unknown flag", []string{"createuser", "a@example.com", "--admin"}, "correct horse\n")
	refused("a short password", []string{"createuser", "a@example.com"}, "short\n")
	refused("no password", []string{"createuser", "a@example.com"}, "")
	if _, err := users.byEmail(ctx, "a@example.com"); !errors.Is(err, gorf.ErrNotFound) {
		t.Error("a refused command still made a user")
	}
}

func TestChangePasswordCommand(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	var out bytes.Buffer
	if _, err := users.CreateUser(ctx, "tom@example.com", "correct horse", false); err != nil {
		t.Fatal(err)
	}
	done, err := users.Manage(ctx, []string{"changepassword", "tom@example.com"}, strings.NewReader("battery staple\n"), &out)
	if !done || err != nil {
		t.Fatalf("got %v, %v", done, err)
	}
	if _, err := users.Login(ctx, "tom@example.com", "battery staple"); err != nil {
		t.Fatalf("the new password: %v", err)
	}
	if _, err := users.Login(ctx, "tom@example.com", "correct horse"); err == nil {
		t.Fatal("the old password still works")
	}
	if _, err := users.Manage(ctx, []string{"changepassword", "nobody@example.com"}, strings.NewReader("battery staple\n"), &out); err == nil {
		t.Error("a password was changed for nobody")
	}
	if _, err := users.Manage(ctx, []string{"changepassword", "tom@example.com"}, strings.NewReader("short\n"), &out); err == nil {
		t.Error("a short password was accepted")
	}
}

func TestOtherArgumentsAreLeftToTheProject(t *testing.T) {
	_, users := setup(t)
	for _, args := range [][]string{nil, {}, {"serve"}, {"--port", "9000"}} {
		if done, err := users.Manage(t.Context(), args, strings.NewReader(""), &bytes.Buffer{}); done || err != nil {
			t.Errorf("%v: got %v, %v", args, done, err)
		}
	}
}

func TestCreateSuperuserCommand(t *testing.T) {
	_, users := setup(t)
	ctx := t.Context()
	var out bytes.Buffer
	done, err := users.Manage(ctx, []string{"createsuperuser", "root@example.com", "--name", "Root"}, strings.NewReader("correct horse\n"), &out)
	if !done || err != nil {
		t.Fatalf("got %v, %v", done, err)
	}
	user, err := users.byEmail(ctx, "root@example.com")
	if err != nil || !user.Superuser || !user.Staff || !user.IsSuperuser() || !user.IsStaff() || user.Name != "Root" {
		t.Fatalf("stored %+v, %v", user, err)
	}
	if !strings.Contains(out.String(), "superuser root@example.com") {
		t.Errorf("it said %q", out.String())
	}
	// It has no --staff: a superuser always is.
	if _, err := users.Manage(ctx, []string{"createsuperuser", "b@example.com", "--staff"}, strings.NewReader("correct horse\n"), &out); err == nil {
		t.Error("--staff was accepted")
	}

	// A superuser who is made inactive is no longer one.
	user.Active = false
	if user.IsSuperuser() || user.IsStaff() {
		t.Error("an inactive superuser still counts")
	}
	// And an ordinary user is not one.
	plain, _ := users.CreateUser(ctx, "plain@example.com", "correct horse", false)
	if plain.IsSuperuser() || plain.IsStaff() {
		t.Error("an ordinary user counts as a superuser or staff")
	}
}
