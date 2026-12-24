package admin

import (
	"bytes"
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// BrowseOptions configure the browsable API, which the admin comes with:
// open a route of the project's API in a browser and you get a page that
// shows the reply and lets you try the route's other methods, as Django
// REST framework's does. Clients are not affected: only a request that
// asks for HTML gets the page, and everything else gets JSON as before.
//
// The page reads the project's OpenAPI document to know each route's
// fields, filters and methods, so it shows the routes of ViewSets. It
// signs in with Options.Login, or takes a token where there is none.
type BrowseOptions struct {
	// Path is where the list of the project's routes is served and what
	// the page's own requests go under; "/browse" unless set.
	Path string
	// Disabled leaves the browsable API out: every request gets JSON.
	// The admin's own pages have Options.Disabled, so a project can have
	// either, both or neither. The environment variable
	// GORF_BROWSABLE_API=false does the same; see EnvBrowsableAPI.
	Disabled bool
}

// browsable is the browsable API's part of a Site.
type browsable struct {
	once  sync.Once
	paths map[string]bool
	html  []byte
}

// browseRoutes serves the list of routes, the document the page reads,
// which is served here so that the page works in a project that has
// switched /openapi.json off, the page's files and its sign-in.
func (s *Site) browseRoutes(site *gorf.Router) {
	site.GET("", s.browsePage)
	site.GET("/openapi.json", func(c *gin.Context) { c.JSON(http.StatusOK, s.project.OpenAPI()) })
	site.GET("/assets/*file", assets())
	if s.options.Login != nil {
		site.POST("/login", s.login)
	}
}

// Middleware implements gorf.WithMiddleware: a GET that asks for HTML, of
// a route the OpenAPI document describes, is answered with the page. The
// page then asks for the same address as JSON.
func (s *Site) Middleware() []gin.HandlerFunc {
	if s.options.Browse.Disabled {
		return nil
	}
	return []gin.HandlerFunc{func(c *gin.Context) {
		if c.Request.Method != http.MethodGet || !wantsHTML(c) || !s.described(c.FullPath()) {
			c.Next()
			return
		}
		s.browsePage(c)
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

// prepareBrowse reads the project's routes and fills the page in, once,
// on the first request: by then every app has registered its routes.
func (s *Site) prepareBrowse() {
	s.browse.paths = map[string]bool{}
	doc := s.project.OpenAPI()
	if paths, ok := doc["paths"].(map[string]any); ok {
		for path := range paths {
			s.browse.paths[path] = true
		}
	}
	page, err := fs.ReadFile(files(), "browse.html")
	if err != nil {
		panic("admin: dist/browse.html is missing; build the pages with `just admin`")
	}
	root := s.options.Browse.Path
	login := ""
	if s.options.Login != nil {
		login = root + "/login"
	}
	config, _ := json.Marshal(map[string]any{
		"title": s.project.Settings().Title,
		"root":  root,
		"login": login,
		// Whether the page keeps the sign-in where the admin finds it.
		"sessionCookie": !s.project.Settings().DisableSessionCookie,
	})
	// JSON inside a script element: "</" must not end the element.
	config = bytes.ReplaceAll(config, []byte("</"), []byte(`<\/`))
	filled := bytes.ReplaceAll(page, []byte("{{title}}"), []byte(html.EscapeString(s.project.Settings().Title)))
	filled = bytes.Replace(filled, []byte(`"{{config}}"`), config, 1)
	// The page asks for its files by relative address, and is served at
	// every route of the API: this tells it where the files are.
	base := []byte(`<head><base href="` + html.EscapeString(root) + `/">`)
	s.browse.html = bytes.Replace(filled, []byte("<head>"), base, 1)
}

// described reports whether a Gin route, "/todos/:id", is in the OpenAPI
// document, where it is "/todos/{id}".
func (s *Site) described(route string) bool {
	if route == "" {
		return false
	}
	s.browse.once.Do(s.prepareBrowse)
	parts := strings.Split(route, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ":") || strings.HasPrefix(part, "*") {
			parts[i] = "{" + part[1:] + "}"
		}
	}
	return s.browse.paths[strings.Join(parts, "/")]
}

func (s *Site) browsePage(c *gin.Context) {
	s.browse.once.Do(s.prepareBrowse)
	// The same address answers with JSON too, so a cache has to tell
	// the two apart, and the page holds no data worth keeping.
	c.Header("Vary", "Accept")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", s.browse.html)
}
