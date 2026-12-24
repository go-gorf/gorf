package admin

import (
	"bytes"
	"embed"
	"html"
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// dist is the React app in ui, as `just admin` builds it. It is committed,
// because installing a Go module runs no build; CI fails when it is not
// what ui builds to.
//
//go:embed all:dist
var dist embed.FS

// pages serves the app: its one HTML page at the site's path, and the
// scripts and styles the page asks for under assets.
func (s *Site) pages(site *gorf.Router) {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		panic("admin: dist/index.html is missing; build the pages with `just admin`")
	}
	// The page asks for its files by relative address. Telling it where
	// the site is lets one build be served at any path.
	base := []byte(`<head><base href="` + html.EscapeString(s.options.Path) + `/">`)
	index = bytes.Replace(index, []byte("<head>"), base, 1)

	site.GET("", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", index)
	})
	assets := http.FileServer(http.FS(files))
	site.GET("/assets/*file", func(c *gin.Context) {
		// A file's name holds a hash of what is in it, so it never changes.
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.Request.URL.Path = "/assets" + c.Param("file")
		assets.ServeHTTP(c.Writer, c.Request)
	})
}
