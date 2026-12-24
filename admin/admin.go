// Package admin is a gorf app that gives every registered model pages to
// list, search, create, edit and delete its objects, in the manner of
// Django's admin.
//
//	site := admin.New(admin.Options{Login: users.Login})
//	admin.Register(site, todoRepo)
//	project, err := gorf.New(settings, todos.New(db), site)
//
// The pages are at /admin. They are a React app, built into dist and kept
// inside the program, which talks to a JSON API at /admin/api that only
// staff may use.
package admin

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// Login checks a username and password and returns the access token the
// pages then send with each request. It returns gorf.ErrNotFound, or a
// gorf.Unauthorized, when the two do not match.
type Login func(ctx context.Context, username, password string) (token string, err error)

// Options say how an admin site is served.
type Options struct {
	// Title is shown at the top of the pages; "Admin" unless set.
	Title string
	// Path is where the site is served; "/admin" unless set.
	Path string
	// Permissions must all allow a request to the site's API. Unless
	// set, only staff are allowed: see IsStaff.
	Permissions []gorf.Permission
	// Login signs staff in with a username and password. Without one the
	// sign-in page asks for an access token instead, for projects whose
	// tokens come from somewhere else.
	Login Login
}

// Site is the admin app. Make one with New and add models with Register.
type Site struct {
	options  Options
	models   []model
	attempts *attempts
}

// model is one registered model: how it is described to the pages and how
// its API is mounted.
type model struct {
	Name   string       `json:"name"`
	Slug   string       `json:"slug"`
	Fields []gorf.Field `json:"fields"`
	Search bool         `json:"search"`
	// Sortable are the fields the list can be ordered by.
	Sortable []string `json:"sortable"`
	// List are the fields shown as the list's columns.
	List  []string `json:"list"`
	mount func(r *gorf.Router, permissions []gorf.Permission)
}

// New returns an admin site with no models yet.
func New(options Options) *Site {
	if options.Title == "" {
		options.Title = "Admin"
	}
	if options.Path == "" {
		options.Path = "/admin"
	}
	options.Path = "/" + strings.Trim(options.Path, "/")
	if options.Permissions == nil {
		options.Permissions = []gorf.Permission{IsStaff}
	}
	return &Site{options: options, attempts: newAttempts()}
}

// Staff is a user who may say whether they are allowed into the admin.
type Staff interface {
	IsStaff() bool
}

// IsStaff allows a request only from a signed-in user whose IsStaff
// method says yes. A user type without that method is never staff.
func IsStaff(c *gin.Context, _ gorf.Action) error {
	user, ok := gorf.CurrentUser(c)
	if !ok {
		return gorf.Unauthorized("authentication required")
	}
	if staff, ok := user.(Staff); !ok || !staff.IsStaff() {
		return gorf.Forbidden("the admin is for staff only")
	}
	return nil
}

// ModelOptions say how one model is shown. The zero value works.
type ModelOptions struct {
	// Name is the model's name on the pages; its type name unless set.
	Name string
	// ListFields are the columns of the list, by JSON name. Unless set
	// they are the model's first few plain fields.
	ListFields []string
	// SearchFields are looked through by the list's search box. Unless
	// set they are the model's text fields.
	SearchFields []string
	// PageSize is how many objects a page of the list holds; 25 unless set.
	PageSize int
}

// Register adds a model to the site. It panics if the model is registered
// twice or the options name a field it does not have: both are mistakes to
// find at startup.
func Register[T any](site *Site, repo gorf.Repository[T], options ...ModelOptions) {
	var opts ModelOptions
	if len(options) > 0 {
		opts = options[0]
	}
	if opts.Name == "" {
		opts.Name = reflect.TypeOf((*T)(nil)).Elem().Name()
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 25
	}
	slug := slugOf(opts.Name)
	if slug == "" {
		panic("admin: a model needs a name")
	}
	for _, m := range site.models {
		if m.Slug == slug {
			panic(fmt.Sprintf("admin: model %q is registered twice", opts.Name))
		}
	}

	fields := gorf.Describe[T]()
	var sortable, text, plain []string
	for _, f := range fields {
		switch f.Type {
		case "string":
			text = append(text, f.Name)
			fallthrough
		case "boolean", "integer", "number", "datetime":
			sortable = append(sortable, f.Name)
			plain = append(plain, f.Name)
		}
	}
	if opts.SearchFields == nil {
		opts.SearchFields = text
	}
	if opts.ListFields == nil {
		opts.ListFields = plain[:min(len(plain), 6)]
	}
	for _, name := range opts.ListFields {
		if !hasField(fields, name) {
			panic(fmt.Sprintf("admin: model %q: ListFields names %q, which it does not have", opts.Name, name))
		}
	}

	site.models = append(site.models, model{
		Name:     opts.Name,
		Slug:     slug,
		Fields:   fields,
		Search:   len(opts.SearchFields) > 0,
		Sortable: sortable,
		List:     opts.ListFields,
		mount: func(r *gorf.Router, permissions []gorf.Permission) {
			(&gorf.ViewSet[T]{
				Repo:         repo,
				Name:         opts.Name,
				Permissions:  permissions,
				PageSize:     opts.PageSize,
				SearchFields: opts.SearchFields,
				OrderFields:  sortable,
			}).Register(r, "/"+slug)
		},
	})
}

func hasField(fields []gorf.Field, name string) bool {
	for _, f := range fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

// slugOf writes a model's name as it stands in an address: "Blog Post"
// and "BlogPost" are both "blog-post".
func slugOf(name string) string {
	var b strings.Builder
	runes := []rune(strings.TrimSpace(name))
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])) {
				b.WriteByte('-')
			}
			b.WriteRune(unicode.ToLower(r))
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// Name implements gorf.App.
func (s *Site) Name() string { return "admin" }

// Setup implements gorf.App.
func (s *Site) Setup(*gorf.Project) error { return nil }

// Routes implements gorf.App. The pages hold no data and are open, as is
// what the sign-in page needs to draw itself; everything else comes from
// the API, which the permissions guard. None of it is in the project's
// OpenAPI document.
func (s *Site) Routes(r *gorf.Router) {
	site := r.Undocumented().Group(s.options.Path)
	s.pages(site)

	api := site.Group("/api")
	api.GET("/config", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"title": s.options.Title, "password_login": s.options.Login != nil})
	})
	if s.options.Login != nil {
		api.POST("/login", s.login)
	}
	api.GET("", gorf.Require(gorf.ActionList, s.options.Permissions...), func(c *gin.Context) {
		// With permissions of its own a site may let in someone who is
		// not signed in.
		name := ""
		if user, ok := gorf.CurrentUser(c); ok {
			name = user.ID()
		}
		c.JSON(http.StatusOK, gin.H{"title": s.options.Title, "user": name, "models": s.models})
	})
	for _, m := range s.models {
		m.mount(api, s.options.Permissions)
	}
}
