package scaffold

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// goFiles checks that every .go file under root is Go that parses.
func goFiles(t *testing.T, root string) (count int) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		count++
		if _, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.AllErrors); err != nil {
			t.Errorf("%s does not parse: %v", path, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestProject(t *testing.T) {
	dir := t.TempDir()
	root, err := Project(dir, "shop", "example.com/acme/shop", GORM)
	if err != nil {
		t.Fatal(err)
	}
	if got := goFiles(t, root); got != 5 {
		t.Errorf("wrote %d Go files, want 5", got)
	}
	main, _ := os.ReadFile(filepath.Join(root, "settings.go"))
	if !strings.Contains(string(main), `"example.com/acme/shop/apps/notes"`) {
		t.Errorf("settings.go does not import the app by the module's path:\n%s", main)
	}
	mod, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	if !strings.HasPrefix(string(mod), "module example.com/acme/shop\n") {
		t.Errorf("go.mod: %s", mod)
	}
	if _, err := os.Stat(filepath.Join(root, ".gitignore")); err != nil {
		t.Error(err)
	}

	if _, err := Project(dir, "shop", "", GORM); err == nil {
		t.Error("a project was written over one that is there")
	}
	for _, bad := range []string{"", "my shop", "../up", "1st", "a/b"} {
		if _, err := Project(dir, bad, "", GORM); err == nil {
			t.Errorf("the project name %q was accepted", bad)
		}
	}
}

func TestApp(t *testing.T) {
	dir := t.TempDir()
	root, err := App(dir, "blog_posts", "", GORM)
	if err != nil {
		t.Fatal(err)
	}
	goFiles(t, root)
	app, _ := os.ReadFile(filepath.Join(root, "app.go"))
	for _, want := range []string{"package blog_posts", "gorf.ViewSet[BlogPost]", `"/blog-posts"`} {
		if !strings.Contains(string(app), want) {
			t.Errorf("app.go has no %s", want)
		}
	}
	if _, err := App(dir, "orders", "Purchase", GORM); err != nil {
		t.Fatal(err)
	}
	models, _ := os.ReadFile(filepath.Join(dir, "orders", "models.go"))
	if !strings.Contains(string(models), "type Purchase struct") {
		t.Errorf("the model is not called as asked:\n%s", models)
	}

	if _, err := App(dir, "orders", "", GORM); err == nil {
		t.Error("an app was written over one that is there")
	}
	for _, bad := range []string{"", "Notes", "my-app", "func", "../x", "9lives"} {
		if _, err := App(dir, bad, "", GORM); err == nil {
			t.Errorf("the app name %q was accepted", bad)
		}
	}
	if _, err := App(dir, "things", "thing", GORM); err == nil {
		t.Error("a model name in lower case was accepted")
	}
}

func TestModelName(t *testing.T) {
	for app, want := range map[string]string{
		"notes": "Note", "blog_posts": "BlogPost", "categories": "Category",
		"address": "Address", "news": "New", "staff": "Staff", "s": "S",
	} {
		if got := ModelName(app); got != want {
			t.Errorf("ModelName(%q) = %q, want %q", app, got, want)
		}
	}
}

// A new project has to build against this very copy of gorf, or the
// templates have fallen behind the framework. It fetches modules, so
// -short leaves it out.
func TestNewProjectBuilds(t *testing.T) {
	for _, store := range []Store{GORM, DynamoDB} {
		t.Run(string(store), func(t *testing.T) { builds(t, store) })
	}
}

func builds(t *testing.T, store Store) {
	if testing.Short() {
		t.Skip("builds a project, which may fetch modules")
	}
	_, file, _, _ := runtime.Caller(0)
	gorf := filepath.Join(filepath.Dir(file), "..", "..")
	root, err := Project(t.TempDir(), "shop", "", store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := App(filepath.Join(root, "apps"), "orders", "", store); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("mod", "edit", "-require=github.com/go-gorf/gorf@v0.0.0", "-replace=github.com/go-gorf/gorf="+gorf)
	run("mod", "tidy")
	run("vet", "./...")
	// The project's own test starts it: the API, the admin and the docs.
	run("test", "./...")
}

func TestNamesThatCannotBeUsedAreRefused(t *testing.T) {
	dir := t.TempDir()
	for name, make := range map[string]func() (string, error){
		"a project starting with a digit": func() (string, error) { return Project(dir, "1shop", "", GORM) },
		"a project with a space":          func() (string, error) { return Project(dir, "my shop", "", GORM) },
		"a module path with a space":      func() (string, error) { return Project(dir, "shop", "example.com/my shop", GORM) },
		"an app in capitals":              func() (string, error) { return App(dir, "Orders", "", GORM) },
		"an app named as a keyword":       func() (string, error) { return App(dir, "func", "", GORM) },
		"a model in lower case":           func() (string, error) { return App(dir, "orders", "order", GORM) },
	} {
		if root, err := make(); err == nil {
			t.Errorf("%s was accepted, as %s", name, root)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused name left %d things behind", len(entries))
	}
}

func TestNothingIsWrittenOverWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"shop", "orders"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Project(dir, "shop", "", GORM); err == nil {
		t.Error("a project was written over a directory that was there")
	}
	if _, err := App(dir, "orders", "", GORM); err == nil {
		t.Error("an app was written over a directory that was there")
	}
}

func TestADirectoryThatCannotBeWrittenSaysSo(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write anywhere")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := Project(dir, "shop", "", GORM); err == nil {
		t.Error("a project in a read-only directory was reported as written")
	}
	if _, err := App(dir, "orders", "", GORM); err == nil {
		t.Error("an app in a read-only directory was reported as written")
	}
}

func TestAStoreIsReadFromItsName(t *testing.T) {
	for name, want := range map[string]Store{"": GORM, "gorm": GORM, "DynamoDB": DynamoDB, "dynamo": DynamoDB} {
		if got, err := ParseStore(name); err != nil || got != want {
			t.Errorf("ParseStore(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	if _, err := ParseStore("mongodb"); err == nil {
		t.Error("a store gorf does not have was accepted")
	}
}

// A project for DynamoDB has nothing of GORM in it, and says how it is run.
func TestAProjectForDynamoDB(t *testing.T) {
	root, err := Project(t.TempDir(), "shop", "", DynamoDB)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"main.go", "settings.go", "settings_test.go", "README.md", "apps/notes/app.go", "apps/notes/models.go"} {
		text, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), "gorm") || strings.Contains(string(text), "sqlite") {
			t.Errorf("%s speaks of GORM or SQLite", file)
		}
		if strings.Contains(string(text), "{{") {
			t.Errorf("%s was not filled in", file)
		}
	}
	readme, _ := os.ReadFile(filepath.Join(root, "README.md"))
	if !strings.Contains(string(readme), "DYNAMODB_ENDPOINT") || !strings.Contains(string(readme), "shop-users") {
		t.Error("the README does not say how to run it or which tables it needs")
	}
}
