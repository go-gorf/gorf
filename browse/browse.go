// Package browse is an app that makes a project's API browsable, as
// Django REST framework's is: open a route in a browser and you get a
// page that shows the reply and lets you try the route's other methods.
// Clients are not affected: only a request that asks for HTML gets the
// page, and everything else gets JSON as before.
//
//	api := browse.New(browse.Options{LoginPath: "/auth/login"})
//	project, err := gorf.New(settings, users, todos, api)
//
// The page is inside the program: there is nothing to deploy beside it.
// It is written in React, in the admin's project and with its styles,
// and is committed as built. It reads the project's OpenAPI document to know each route's
// fields, filters and methods, so it shows the routes of ViewSets.
package browse

import (
	"bytes"
	"embed"
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// dist is the page, as `just admin` builds it from admin/ui. It is
// committed, because installing a Go module runs no build; CI fails when
// it is not what the source builds to.
//
//go:embed all:dist
var dist embed.FS

// Options configure the browsable API.
type Options struct {
	// Path is where the list of the project's routes is served and what
	// the page's own requests go under; "/browse" unless set.
	Path string
	// LoginPath is a route of the project that signs in: it is sent
	// {"email", "username", "password"} and answers {"token": ...}, as
	// the users app's /auth/login does. Without one the page takes a
	// token that was got elsewhere.
	LoginPath string
	// Disabled leaves the pages out: every request gets JSON, as if the
	// app were not there. It is for switching them off where a project
	// runs live, from a setting.
	Disabled bool
}

// API is the app. Make one with New.
type API struct {
	options Options
	project *gorf.Project

	once  sync.Once
	paths map[string]bool
	html  []byte
}

// New returns the app.
func New(options Options) *API {
	if options.Path == "" {
		options.Path = "/browse"
	}
	options.Path = "/" + strings.Trim(options.Path, "/")
	return &API{options: options}
}

// Name implements gorf.App.
func (a *API) Name() string { return "browse" }

// Setup implements gorf.App.
func (a *API) Setup(p *gorf.Project) error {
	a.project = p
	return nil
}

// Routes implements gorf.App: the list of routes, and the document the
// page reads, which is served here so that the page works in a project
// that has switched /openapi.json off.
func (a *API) Routes(r *gorf.Router) {
	if a.options.Disabled {
		return
	}
	site := r.Undocumented().Group(a.options.Path)
	site.GET("", a.serve)
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	assets := http.FileServer(http.FS(files))
	site.GET("/assets/*file", func(c *gin.Context) {
		// A file's name holds a hash of what is in it, so it never changes.
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Request.URL.Path = "/assets" + c.Param("file")
		assets.ServeHTTP(c.Writer, c.Request)
	})
	site.GET("/openapi.json", func(c *gin.Context) { c.JSON(http.StatusOK, a.project.OpenAPI()) })
}

// Middleware implements gorf.WithMiddleware: a GET that asks for HTML, of
// a route the OpenAPI document describes, is answered with the page. The
// page then asks for the same address as JSON.
func (a *API) Middleware() []gin.HandlerFunc {
	return []gin.HandlerFunc{func(c *gin.Context) {
		if a.options.Disabled || c.Request.Method != http.MethodGet || !wantsHTML(c) || !a.described(c.FullPath()) {
			c.Next()
			return
		}
		a.serve(c)
		c.Abort()
	}}
}

// wantsHTML reports whether a request is a browser asking for a page.
// ?format=json asks for the JSON whatever the browser says.
func wantsHTML(c *gin.Context) bool {
	if c.Query("format") == "json" {
		return false
	}
	return strings.Contains(c.GetHeader("Accept"), "text/html")
}

// prepare reads the project's routes and fills the page in, once, on the
// first request: by then every app has registered its routes.
func (a *API) prepare() {
	a.paths = map[string]bool{}
	doc := a.project.OpenAPI()
	if paths, ok := doc["paths"].(map[string]any); ok {
		for path := range paths {
			a.paths[path] = true
		}
	}
	page, err := dist.ReadFile("dist/index.html")
	if err != nil {
		panic("browse: dist/index.html is missing; build the page with `just admin`")
	}
	config, _ := json.Marshal(map[string]any{
		"title": a.project.Settings().Title,
		"root":  a.options.Path,
		"login": a.options.LoginPath,
		// Whether the page keeps the sign-in where the admin finds it.
		"sessionCookie": !a.project.Settings().DisableSessionCookie,
	})
	// JSON inside a script element: "</" must not end the element.
	config = bytes.ReplaceAll(config, []byte("</"), []byte(`<\/`))
	filled := bytes.ReplaceAll(page, []byte("{{title}}"), []byte(html.EscapeString(a.project.Settings().Title)))
	filled = bytes.Replace(filled, []byte(`"{{config}}"`), config, 1)
	// The page asks for its files by relative address, and is served at
	// every route of the API: this tells it where the files are.
	base := []byte(`<head><base href="` + html.EscapeString(a.options.Path) + `/">`)
	a.html = bytes.Replace(filled, []byte("<head>"), base, 1)
}

// described reports whether a Gin route, "/todos/:id", is in the OpenAPI
// document, where it is "/todos/{id}".
func (a *API) described(route string) bool {
	if route == "" {
		return false
	}
	a.once.Do(a.prepare)
	parts := strings.Split(route, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") || strings.HasPrefix(part, "*") {
			parts[i] = "{" + part[1:] + "}"
		}
	}
	return a.paths[strings.Join(parts, "/")]
}

func (a *API) serve(c *gin.Context) {
	a.once.Do(a.prepare)
	// The same address answers with JSON too, so a cache has to tell
	// the two apart, and the page holds no data worth keeping.
	c.Header("Vary", "Accept")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", a.html)
}
