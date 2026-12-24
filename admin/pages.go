package admin

import (
	"bytes"
	"embed"
	"html"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// dist is the React project in ui, as `just admin` builds it: the admin's
// page, the browsable API's, and the scripts and styles they share. It
// is committed, because installing a Go module runs no build; CI fails
// when it is not what ui builds to.
//
//go:embed all:dist
var dist embed.FS

// pages serves the app: its one HTML page at the site's path, and the
// scripts and styles the page asks for under assets.
// reserved are the names under the site that are not pages, and so not
// names a model's pages can have.
var reserved = []string{"api", "assets"}

// files is what was built.
func files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return files
}

// assets serves the scripts and styles a page asks for.
func assets() gin.HandlerFunc {
	server := http.FileServer(http.FS(files()))
	return func(c *gin.Context) {
		// A file's name holds a hash of what is in it, so it never changes.
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Request.URL.Path = "/assets" + c.Param("file")
		server.ServeHTTP(c.Writer, c.Request)
	}
}

func (s *Site) pages(site *gorf.Router) {
	index, err := fs.ReadFile(files(), "index.html")
	if err != nil {
		panic("admin: dist/index.html is missing; build the pages with `just admin`")
	}
	// The page asks for its files by relative address. Telling it where
	// the site is lets one build be served at any path.
	base := []byte(`<head><base href="` + html.EscapeString(s.options.Path) + `/">`)
	index = bytes.Replace(index, []byte("<head>"), base, 1)

	page := func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	}
	site.GET("", page)
	// The pages find their own way from the address, /admin/todo/3, so
	// every address under the site that is not the API's or a file's is
	// answered with the same page.
	site.Fallback(func(c *gin.Context) {
		rest := strings.TrimPrefix(c.Request.URL.Path, s.options.Path)
		for _, taken := range reserved {
			if rest == "/"+taken || strings.HasPrefix(rest, "/"+taken+"/") {
				gorf.Fail(c, gorf.NotFound("no such route"))
				return
			}
		}
		page(c)
	})
	site.GET("/assets/*file", assets())
}
