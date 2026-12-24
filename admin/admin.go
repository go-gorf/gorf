// Package admin is a gorf app that gives every registered model pages to
// list, search, create, edit and delete its objects, in the manner of
// Django's admin.
//
//	site := admin.New(admin.Options{Login: users.Login})
//	admin.Register(site, todoRepo)
//	settings.Apps = []gorf.App{todos.New(db), site}
//
// The pages are at /admin. They are a React app, built into dist and kept
// inside the program, which talks to a JSON API at /admin/api that only
// staff may use.
package admin

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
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
	// Disabled leaves the admin out: no pages and no API, so every
	// address under Path is answered 404. Where a project runs, the
	// environment variable GORF_ADMIN=false does the same with no change
	// to the code; see EnvAdmin.
	//
	// The browsable API is not the admin's pages and has a switch of its
	// own, Browse.Disabled.
	Disabled bool
	// Browse is about the browsable API, which the admin comes with.
	Browse BrowseOptions
}

// The environment variables that switch the admin and the browsable API
// off where a project runs. They are gorf's own, the same in every
// project, and are read by New. Each is a boolean as strconv.ParseBool
// reads one (true, false, 1, 0); unset is true. Anything else stops the
// project when it starts.
const (
	EnvAdmin        = "GORF_ADMIN"
	EnvBrowsableAPI = "GORF_BROWSABLE_API"
)

// enabled reads one of the switches from the environment.
func enabled(name string) (bool, error) {
	value, set := os.LookupEnv(name)
	if !set || value == "" {
		return true, nil
	}
	on, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("admin: %s is %q: use true or false", name, value)
	}
	return on, nil
}

// Site is the admin app. Make one with New and add models with Register.
type Site struct {
	options  Options
	project  *gorf.Project
	models   []model
	attempts *attempts
	browse   browsable
	// misconfigured is what was wrong with the environment, for Setup
	// to stop the project with.
	misconfigured error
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
	// Filters are the fields the list can be narrowed by: the yes-or-no
	// ones, as Django's list_filter would have them.
	Filters []string `json:"filters"`
	// List are the fields shown as the list's columns.
	List []string `json:"list"`
	// Choices are the values a field can be given, for the fields that
	// have a fixed set. Can says what this user may do with the model.
	// Both are worked out for each request.
	Choices map[string][]string `json:"choices,omitempty"`
	Can     *can                `json:"can,omitempty"`
	// Secrets are what the form takes and never shows.
	Secrets []secret `json:"secrets,omitempty"`

	perm    string
	choices map[string]Choices
	mount   func(r *gorf.Router, permissions []gorf.Permission)
}

// secret describes a Secret to the pages.
type secret struct {
	Name string `json:"name"`
	Help string `json:"help,omitempty"`
}

// can says which of a model's actions a user is allowed.
type can struct {
	Add    bool `json:"add"`
	Change bool `json:"change"`
	Delete bool `json:"delete"`
}

// Choices returns the values a field can be given.
type Choices func(ctx context.Context) ([]string, error)

// New returns an admin site with no models yet.
func New(options Options) *Site {
	if options.Title == "" {
		options.Title = "Admin"
	}
	if options.Path == "" {
		options.Path = "/admin"
	}
	options.Path = "/" + strings.Trim(options.Path, "/")
	if options.Browse.Path == "" {
		options.Browse.Path = "/browse"
	}
	options.Browse.Path = "/" + strings.Trim(options.Browse.Path, "/")
	if options.Permissions == nil {
		options.Permissions = []gorf.Permission{IsStaff}
	}
	s := &Site{options: options, attempts: newAttempts()}
	// What the environment switches off stays off, whatever the options say.
	for name, off := range map[string]*bool{EnvAdmin: &s.options.Disabled, EnvBrowsableAPI: &s.options.Browse.Disabled} {
		on, err := enabled(name)
		if err != nil {
			s.misconfigured = err
		}
		if !on {
			*off = true
		}
	}
	return s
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
	// TextFields are drawn as text areas in the form, by JSON name, as
	// the fields tagged gorf:"text" are: for a model whose struct is not
	// yours to tag.
	TextFields []string
	// SearchFields are looked through by the list's search box. Unless
	// set they are the model's text fields.
	SearchFields []string
	// PageSize is how many objects a page of the list holds; 25 unless set.
	PageSize int
	// Permission is the model's name in permissions: with "todo" a user
	// needs view_todo, add_todo, change_todo and delete_todo. Unless set
	// it is the model's name in lower case, as in Django.
	Permission string
	// Choices give a field a fixed set of values, by JSON name. A field
	// that is a list is then drawn as boxes to tick, and any other as a
	// menu. The values are asked for each time the pages are opened.
	Choices map[string]Choices
	// Secrets are values the model's form takes and never shows, such as
	// a password. They are not fields of the model.
	Secrets []Secret
}

// Secret is a value a form takes and never shows: a password, a key. It
// is not a field of the model, so it is never listed, read or searched.
// What is typed is handed to Set, once the object itself is saved; a
// secret left empty is left as it was.
type Secret struct {
	// Name is the secret's name on the form and in the API: "password".
	Name string
	// Help is said under the field.
	Help string
	// Set stores value for the object with that ID. An error made with
	// gorf.Invalid is shown beside the field.
	Set func(ctx context.Context, id string, value string) error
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
	if slices.Contains(reserved, slug) {
		panic(fmt.Sprintf("admin: a model cannot be named %q: the site's own addresses use that name", opts.Name))
	}
	for _, m := range site.models {
		if m.Slug == slug {
			panic(fmt.Sprintf("admin: model %q is registered twice", opts.Name))
		}
	}

	fields := gorf.Describe[T]()
	// What the list offers is what the store can do: a DynamoDB table,
	// for one, is not sorted.
	abilities := gorf.AbilitiesOf(repo)
	sortable, filters := []string{}, []string{}
	var text, plain []string
	for _, f := range fields {
		if f.Type == "boolean" {
			filters = append(filters, f.Name)
		}
		switch f.Type {
		case "string":
			text = append(text, f.Name)
			fallthrough
		case "boolean", "integer", "number", "datetime":
			if abilities.Order {
				sortable = append(sortable, f.Name)
			}
			plain = append(plain, f.Name)
		}
	}
	if opts.SearchFields == nil && abilities.Search {
		opts.SearchFields = text
	}
	if opts.ListFields == nil {
		opts.ListFields = plain[:min(len(plain), 6)]
	}
	if opts.Permission == "" {
		opts.Permission = strings.ReplaceAll(slug, "-", "")
	}
	for name := range opts.Choices {
		if !hasField(fields, name) {
			panic(fmt.Sprintf("admin: model %q: Choices names %q, which it does not have", opts.Name, name))
		}
	}
	var secrets []secret
	for _, s := range opts.Secrets {
		if s.Name == "" || s.Set == nil || s.Name != slugOf(s.Name) {
			panic(fmt.Sprintf("admin: model %q: a secret needs a plain name and a Set", opts.Name))
		}
		if hasField(fields, s.Name) {
			panic(fmt.Sprintf("admin: model %q: the secret %q is also a field", opts.Name, s.Name))
		}
		secrets = append(secrets, secret{Name: s.Name, Help: s.Help})
	}
	for _, name := range opts.TextFields {
		at := slices.IndexFunc(fields, func(f gorf.Field) bool { return f.Name == name })
		if at < 0 || fields[at].Type != "string" {
			panic(fmt.Sprintf("admin: model %q: TextFields names %q, which is not a text field of it", opts.Name, name))
		}
		fields[at].Text = true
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
		Filters:  filters,
		List:     opts.ListFields,
		Secrets:  secrets,
		perm:     opts.Permission,
		choices:  opts.Choices,
		mount: func(r *gorf.Router, permissions []gorf.Permission) {
			(&gorf.ViewSet[T]{
				Repo:         repo,
				Name:         opts.Name,
				Permissions:  append(permissions[:len(permissions):len(permissions)], modelPermission(opts.Permission)),
				PageSize:     opts.PageSize,
				SearchFields: opts.SearchFields,
				OrderFields:  sortable,
				FilterFields: filters,
			}).Register(r, "/"+slug)
			// A secret is set by whoever may change the object.
			guard := gorf.Require(gorf.ActionUpdate, append(permissions[:len(permissions):len(permissions)], modelPermission(opts.Permission))...)
			for _, s := range opts.Secrets {
				r.PUT("/"+slug+"/:id/"+s.Name, guard, setSecret(repo, s))
			}
		},
	})
}

// setSecret handles PUT /<model>/:id/<secret> with {"value": "..."}.
func setSecret[T any](repo gorf.Repository[T], s Secret) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Value string `json:"value"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			gorf.Fail(c, gorf.BadRequest("the body must be JSON: {\"value\": \"...\"}"))
			return
		}
		if body.Value == "" {
			gorf.Fail(c, gorf.Invalid(map[string]string{s.Name: "is required"}))
			return
		}
		// The object has to be there: Set is not asked about one that is not.
		if _, err := repo.Get(c.Request.Context(), c.Param("id")); err != nil {
			gorf.Fail(c, err)
			return
		}
		if err := s.Set(c.Request.Context(), c.Param("id"), body.Value); err != nil {
			gorf.Fail(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// modelPermission asks a user who holds named permissions for the one the
// action needs. A user of a type that holds none is let through: being
// allowed into the site is then all there is to decide.
func modelPermission(model string) gorf.Permission {
	return func(c *gin.Context, action gorf.Action) error {
		if !allowed(c, action, model) {
			return gorf.Forbidden("you do not have the permission " + gorf.PermissionName(action, model))
		}
		return nil
	}
}

func allowed(c *gin.Context, action gorf.Action, model string) bool {
	user, _ := gorf.CurrentUser(c)
	holder, ok := user.(gorf.PermissionHolder)
	return !ok || holder.HasPerm(gorf.PermissionName(action, model))
}

// Permissions lists the names of the permissions of every model
// registered so far, four for each: view, add, change and delete.
func (s *Site) Permissions() []string {
	var out []string
	for _, m := range s.models {
		for _, action := range []gorf.Action{gorf.ActionList, gorf.ActionCreate, gorf.ActionUpdate, gorf.ActionDelete} {
			out = append(out, gorf.PermissionName(action, m.perm))
		}
	}
	return out
}

// visible is the models as one user sees them: those they may view, each
// with what they may do to it and the choices of its fields.
func (s *Site) visible(c *gin.Context) ([]model, error) {
	out := []model{}
	for _, m := range s.models {
		if !allowed(c, gorf.ActionList, m.perm) {
			continue
		}
		m.Can = &can{
			Add:    allowed(c, gorf.ActionCreate, m.perm),
			Change: allowed(c, gorf.ActionUpdate, m.perm),
			Delete: allowed(c, gorf.ActionDelete, m.perm),
		}
		if len(m.choices) > 0 {
			m.Choices = map[string][]string{}
			for field, choices := range m.choices {
				values, err := choices(c.Request.Context())
				if err != nil {
					return nil, err
				}
				if values == nil {
					values = []string{}
				}
				m.Choices[field] = values
			}
		}
		out = append(out, m)
	}
	return out, nil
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
func (s *Site) Setup(p *gorf.Project) error {
	s.project = p
	return s.misconfigured
}

// Routes implements gorf.App. The pages hold no data and are open, as is
// what the sign-in page needs to draw itself; everything else comes from
// the API, which the permissions guard. None of it is in the project's
// OpenAPI document.
func (s *Site) Routes(r *gorf.Router) {
	if !s.options.Browse.Disabled {
		s.browseRoutes(r.Undocumented().Group(s.options.Browse.Path))
	}
	if s.options.Disabled {
		return
	}
	site := r.Undocumented().Group(s.options.Path)
	s.pages(site)

	api := site.Group("/api")
	api.GET("/config", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"title":          s.options.Title,
			"password_login": s.options.Login != nil,
			// Whether the pages keep the sign-in where the project's
			// other pages find it.
			"session_cookie": !s.project.Settings().DisableSessionCookie,
		})
	})
	if s.options.Login != nil {
		api.POST("/login", s.login)
	}
	api.GET("", gorf.Require(gorf.ActionList, s.options.Permissions...), func(c *gin.Context) {
		// With permissions of its own a site may let in someone who is
		// not signed in.
		name := ""
		if user, ok := gorf.CurrentUser(c); ok {
			name = gorf.Username(user)
		}
		models, err := s.visible(c)
		if err != nil {
			gorf.Fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"title": s.options.Title, "user": name, "models": models})
	})
	for _, m := range s.models {
		m.mount(api, s.options.Permissions)
	}
}
