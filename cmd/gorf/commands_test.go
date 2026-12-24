package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run runs the tool in dir with the arguments and returns what it printed.
func run(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(dir)
	var out bytes.Buffer
	root := newRoot()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestInitAndApp(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, dir, "startproject", "shop", "--no-tidy")
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "cd shop") {
		t.Errorf("init does not say how to go on:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "shop", "apps", "notes", "app.go")); err != nil {
		t.Fatal(err)
	}

	out, err = run(t, filepath.Join(dir, "shop", "apps"), "startapp", "orders", "--model", "Purchase")
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "orders.New(db)") {
		t.Errorf("app does not say what to add to settings.go:\n%s", out)
	}

	if _, err := run(t, dir, "startproject", "shop", "--no-tidy"); err == nil {
		t.Error("init wrote over a project that is there")
	}
	if _, err := run(t, dir, "startproject"); err == nil {
		t.Error("init without a name was accepted")
	}
}

func TestAProjectAndAnAppForDynamoDB(t *testing.T) {
	dir := t.TempDir()
	out, err := run(t, dir, "startproject", "shop", "--store", "dynamodb", "--no-tidy")
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "DYNAMODB_ENDPOINT=http://localhost:8000 gorf runserver") {
		t.Errorf("it does not say how to run the project:\n%s", out)
	}
	main, err := os.ReadFile(filepath.Join(dir, "shop", "main.go"))
	if err != nil || !strings.Contains(string(main), "dynamodb.NewFromConfig") {
		t.Fatalf("the project is not one for DynamoDB: %v", err)
	}
	out, err = run(t, filepath.Join(dir, "shop", "apps"), "startapp", "orders", "--store", "dynamodb")
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "orders.New(client, table)") {
		t.Errorf("app does not say what to add to settings.go:\n%s", out)
	}
	for _, args := range [][]string{{"startproject", "other", "--store", "mongodb", "--no-tidy"}, {"startapp", "other", "--store", "mongodb"}} {
		if _, err := run(t, dir, args...); err == nil {
			t.Errorf("%v: a store gorf does not have was accepted", args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "other")); err == nil {
		t.Error("a refused store left something behind")
	}
}

func TestUserCommandsAreOffered(t *testing.T) {
	out, err := run(t, t.TempDir(), "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"createuser", "createsuperuser", "changepassword", "creategroup", "addtogroup"} {
		if !strings.Contains(out, name) {
			t.Errorf("the help does not list %s:\n%s", name, out)
		}
	}
	// Asking a command for help must not run the project.
	out, err = run(t, t.TempDir(), "createuser", "--help")
	if err != nil || !strings.Contains(out, "--staff") {
		t.Errorf("got %v:\n%s", err, out)
	}
}

// program writes a tiny Go program into a new directory: it prints its
// arguments, and fails if the first is "fail".
func program(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module tiny\n\ngo 1.24\n",
		"main.go": `package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	fmt.Println("ran with: " + strings.Join(os.Args[1:], " "))
	if len(os.Args) > 1 && os.Args[1] == "fail" {
		os.Exit(3)
	}
}
`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRunRunsTheProjectHere(t *testing.T) {
	dir := program(t)
	out, err := run(t, dir, "runserver", "--", "serve", "--fast")
	if err != nil || !strings.Contains(out, "ran with: serve --fast") {
		t.Fatalf("got %q, %v", out, err)
	}
	if _, err := run(t, dir, "runserver", "--", "fail"); err == nil {
		t.Error("a project that failed was reported as fine")
	}
	if _, err := run(t, t.TempDir(), "runserver"); err == nil {
		t.Error("running where there is no project was reported as fine")
	}
}

func TestUserCommandsAreHandedToTheProject(t *testing.T) {
	dir := program(t)
	for command, args := range map[string][]string{
		"createuser":      {"maria@example.com", "--staff", "--name", "Maria"},
		"createsuperuser": {"tom@example.com"},
		"changepassword":  {"maria@example.com"},
		"creategroup":     {"editors", "view_note", "add_note"},
		"addtogroup":      {"maria@example.com", "editors"},
	} {
		out, err := run(t, dir, append([]string{command}, args...)...)
		want := "ran with: " + command + " " + strings.Join(args, " ")
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: got %q, %v; want %q", command, out, err, want)
		}
	}
}

func TestVersion(t *testing.T) {
	out, err := run(t, t.TempDir(), "--version")
	if err != nil || !strings.Contains(out, version()) || version() == "" {
		t.Errorf("got %q, %v", out, err)
	}
}
