package gorf

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// App is a reusable part of a project: it prepares what it needs and
// registers its routes.
type App interface {
	// Name identifies the app; a project cannot hold two with one name.
	Name() string
	// Setup runs once, before the app's routes are registered.
	Setup(p *Project) error
	// Routes registers the app's routes.
	Routes(r *Router)
}

// WithMiddleware is an App that brings middleware of its own. It runs on
// every request of the project, after the authenticators and the
// settings' middleware, whichever place the app has among the apps.
type WithMiddleware interface {
	Middleware() []gin.HandlerFunc
}

// BaseApp is an App made of plain functions, for apps that need no type of
// their own. Either function may be nil.
type BaseApp struct {
	Title      string
	Info       string
	SetupFunc  func(p *Project) error
	RoutesFunc func(r *Router)
}

// Name returns the app's title.
func (a *BaseApp) Name() string { return a.Title }

// Description returns what the app says about itself.
func (a *BaseApp) Description() string { return a.Info }

// Setup calls SetupFunc, if there is one.
func (a *BaseApp) Setup(p *Project) error {
	if a.SetupFunc == nil {
		return nil
	}
	return a.SetupFunc(p)
}

// Routes calls RoutesFunc, if there is one.
func (a *BaseApp) Routes(r *Router) {
	if a.RoutesFunc != nil {
		a.RoutesFunc(r)
	}
}

// Router is a Gin router that also remembers the resources registered on
// it, so the project can describe them in its OpenAPI document. Every
// method of gin.IRouter is available on it.
type Router struct {
	gin.IRouter
	base string
	doc  *document
	// fallbacks is the project's list, shared by every router made from
	// its first one.
	fallbacks *[]fallback
}

// fallback answers the GET requests under base that no route takes.
type fallback struct {
	base    string
	handler gin.HandlerFunc
}

// Fallback has handler answer every GET request under this router's path
// that no route takes. It is for an app whose pages find their own way
// from the address, as a single-page app does: the server gives the same
// page for each of them. Where two apply, the longer path is asked.
func (r *Router) Fallback(handler gin.HandlerFunc) {
	if r.fallbacks == nil {
		panic("gorf: this router was not made by a project")
	}
	*r.fallbacks = append(*r.fallbacks, fallback{base: joinPath(r.base, ""), handler: handler})
}

// fallbackFor finds the fallback for a request, if one applies.
func fallbackFor(fallbacks []fallback, method, path string) gin.HandlerFunc {
	if method != "GET" {
		return nil
	}
	var found *fallback
	for i, f := range fallbacks {
		under := f.base == "/" || path == f.base || strings.HasPrefix(path, f.base+"/")
		if under && (found == nil || len(f.base) > len(found.base)) {
			found = &fallbacks[i]
		}
	}
	if found == nil {
		return nil
	}
	return found.handler
}

// Group returns a router for the routes under path.
func (r *Router) Group(path string, handlers ...gin.HandlerFunc) *Router {
	return &Router{
		IRouter:   r.IRouter.Group(path, handlers...),
		base:      joinPath(r.base, path),
		doc:       r.doc,
		fallbacks: r.fallbacks,
	}
}

// Undocumented returns the same router with its resources left out of the
// project's OpenAPI document, for routes that are not part of the public API.
func (r *Router) Undocumented() *Router {
	return &Router{IRouter: r.IRouter, base: r.base, fallbacks: r.fallbacks}
}

// joinPath joins two route paths with exactly one slash between them.
func joinPath(base, path string) string {
	joined := strings.TrimRight(base, "/") + "/" + strings.Trim(path, "/")
	if joined != "/" {
		joined = strings.TrimRight(joined, "/")
	}
	return joined
}
