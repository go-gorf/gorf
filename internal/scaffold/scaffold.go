// Package scaffold writes the files of a new gorf project or app.
package scaffold

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"text/template"
	"unicode"
)

//go:embed templates
var templates embed.FS

// values is what the templates are filled in with.
type values struct {
	Name      string // the project's name
	Module    string // the project's Go module
	Package   string // an app's package
	Model     string // an app's model type
	Route     string // where an app's resource is served, under /api
	GoVersion string
	Dynamo    bool // the project keeps its data in DynamoDB
}

// Store is where a new project or app keeps its data.
type Store string

const (
	GORM     Store = "gorm"
	DynamoDB Store = "dynamodb"
)

// ParseStore reads a store's name; none is GORM.
func ParseStore(name string) (Store, error) {
	switch Store(strings.ToLower(name)) {
	case "", GORM:
		return GORM, nil
	case DynamoDB, "dynamo":
		return DynamoDB, nil
	}
	return "", fmt.Errorf("%q is not a store: use %s or %s", name, GORM, DynamoDB)
}

// templatesOf is the directory of the templates that differ by store.
func (s Store) templatesOf(kind string) string {
	if s == DynamoDB {
		return "dynamodb"
	}
	return kind
}

var (
	projectName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	packageName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	modelName   = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

// Project writes a new project called name into a directory of that name
// inside dir, with one app, notes, to start from. module is the project's
// Go module path; if empty it is the name. store is where it keeps its
// data.
func Project(dir, name, module string, store Store) (string, error) {
	if !projectName.MatchString(name) {
		return "", fmt.Errorf("%q is not a project name: use letters, digits, - and _, starting with a letter", name)
	}
	if module == "" {
		module = name
	}
	if strings.ContainsAny(module, " \t\"") {
		return "", fmt.Errorf("%q is not a module path", module)
	}
	root := filepath.Join(dir, name)
	if _, err := os.Stat(root); err == nil {
		return "", fmt.Errorf("%s is already there", root)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	v := values{Name: name, Module: module, Package: "notes", Model: "Note", Route: "notes", GoVersion: goVersion(), Dynamo: store == DynamoDB}
	from := store.templatesOf("project")
	files := map[string]string{
		"main.go":          from + "/main.go.tmpl",
		"settings.go":      from + "/settings.go.tmpl",
		"settings_test.go": from + "/settings_test.go.tmpl",
		"go.mod":           "project/go.mod.tmpl",
		".gitignore":       "project/gitignore.tmpl",
		"README.md":        "project/README.md.tmpl",
	}
	for file, tmpl := range files {
		if err := write(filepath.Join(root, file), tmpl, v); err != nil {
			return "", err
		}
	}
	if err := writeApp(filepath.Join(root, "apps", v.Package), v, store); err != nil {
		return "", err
	}
	return root, nil
}

// App writes a new app into a directory called name inside dir. model is
// the name of its model type; if empty it is made from the app's name:
// the app "notes" gets the model "Note". store is where it keeps its data.
func App(dir, name, model string, store Store) (string, error) {
	if !packageName.MatchString(name) || token.IsKeyword(name) {
		return "", fmt.Errorf("%q is not an app name: an app is a Go package, so use lower case letters, digits and _, starting with a letter", name)
	}
	if model == "" {
		model = ModelName(name)
	}
	if !modelName.MatchString(model) {
		return "", fmt.Errorf("%q is not a model name: use letters and digits, starting with a capital", model)
	}
	root := filepath.Join(dir, name)
	if _, err := os.Stat(root); err == nil {
		return "", fmt.Errorf("%s is already there", root)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := writeApp(root, values{Package: name, Model: model, Route: strings.ReplaceAll(name, "_", "-")}, store); err != nil {
		return "", err
	}
	return root, nil
}

// ModelName makes a model's name from an app's: "notes" is "Note" and
// "blog_posts" is "BlogPost". A plural it cannot undo is left as it is.
func ModelName(app string) string {
	var b strings.Builder
	for _, word := range strings.Split(app, "_") {
		if word == "" {
			continue
		}
		runes := []rune(word)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	name := b.String()
	switch {
	case strings.HasSuffix(name, "ies") && len(name) > 3:
		return name[:len(name)-3] + "y"
	case strings.HasSuffix(name, "ss"):
		return name
	case strings.HasSuffix(name, "s") && len(name) > 1:
		return name[:len(name)-1]
	}
	return name
}

func writeApp(root string, v values, store Store) error {
	from := store.templatesOf("app")
	for file, tmpl := range map[string]string{
		"models.go": from + "/models.go.tmpl",
		"app.go":    from + "/app.go.tmpl",
	} {
		if err := write(filepath.Join(root, file), tmpl, v); err != nil {
			return err
		}
	}
	return nil
}

// write fills a template in and writes it to path, making its directory.
func write(path, name string, v values) error {
	tmpl, err := template.ParseFS(templates, "templates/"+name)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, v); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

// goVersion is the Go release this tool was built with, as a go.mod
// writes it: "1.26" for go1.26.3.
func goVersion() string {
	version := strings.TrimPrefix(runtime.Version(), "go")
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 || strings.ContainsAny(parts[1], "-+ ") {
		return "1.26"
	}
	return parts[0] + "." + parts[1]
}
