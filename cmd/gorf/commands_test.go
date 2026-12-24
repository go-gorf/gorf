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
	out, err := run(t, dir, "init", "shop", "--no-tidy")
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "cd shop") {
		t.Errorf("init does not say how to go on:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "shop", "apps", "notes", "app.go")); err != nil {
		t.Fatal(err)
	}

	out, err = run(t, filepath.Join(dir, "shop", "apps"), "app", "orders", "--model", "Purchase")
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "orders.New(db)") {
		t.Errorf("app does not say what to add to main.go:\n%s", out)
	}

	if _, err := run(t, dir, "init", "shop", "--no-tidy"); err == nil {
		t.Error("init wrote over a project that is there")
	}
	if _, err := run(t, dir, "init"); err == nil {
		t.Error("init without a name was accepted")
	}
}
