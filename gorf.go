// Package gorf is a Django inspired REST framework for Go, built on Gin.
//
// A project is a set of apps. An app owns its models and its routes, and a
// ViewSet turns a model into a full REST resource: list, create, retrieve,
// update and delete, with validation, permissions, pagination, filtering,
// search, ordering and an OpenAPI description.
package gorf

import (
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"

	"github.com/gin-gonic/gin"
)

// EnvAddr is the environment variable that says where a project listens,
// such as "localhost:9000". It is gorf's own, the same in every project.
const EnvAddr = "GORF_ADDR"

// Settings is what a project is built from. The zero value works.
type Settings struct {
	// Title and Version name the API in its OpenAPI document.
	Title   string
	Version string
	// Addr is where Run listens. Unless set, it is what the environment
	// variable GORF_ADDR says, and ":8080" without one.
	Addr string
	// Authenticators find out who sent a request. They are tried in order
	// on every request; see Authentication.
	Authenticators []Authenticator
	// Apps are the project's installed apps, as INSTALLED_APPS are a
	// Django project's. They are set up, and their routes registered,
	// in this order.
	Apps []App
	// Middleware runs on every request, after the authenticators.
	Middleware []gin.HandlerFunc
	// DisableDocs leaves out /openapi.json and /docs.
	DisableDocs bool
	// DisableSessionCookie has the project take a sign-in from the
	// Authorization header only. Without it, gorf's own pages share one
	// sign-in through a cookie: whoever is signed in to the admin is
	// signed in to the browsable API. See SessionCookie.
	DisableSessionCookie bool
	// Custom holds the project's own settings: one value of each type an
	// app wants, which the app reads back with SettingsOf.
	Custom []any
}

// Project is a configured set of apps behind one router.
type Project struct {
	settings Settings
	engine   *gin.Engine
	apps     []App
	doc      *document
	custom   map[reflect.Type]any
}

// New builds a project from its settings: it sets every app up, in the
// order given, and registers its routes. An app that cannot be set up
// fails the whole project. Apps given here come after Settings.Apps,
// which is handy in a test.
func New(settings Settings, more ...App) (*Project, error) {
	apps := append(slices.Clone(settings.Apps), more...)
	if settings.Title == "" {
		settings.Title = "Gorf API"
	}
	if settings.Version == "" {
		settings.Version = "0.1.0"
	}
	if settings.Addr == "" {
		settings.Addr = os.Getenv(EnvAddr)
	}
	if settings.Addr == "" {
		settings.Addr = ":8080"
	}

	custom, err := customSettings(settings.Custom)
	if err != nil {
		return nil, err
	}

	engine := gin.New()
	engine.Use(gin.Logger(), gin.CustomRecovery(recovered))
	fallbacks := &[]fallback{}
	engine.NoRoute(func(c *gin.Context) {
		if handler := fallbackFor(*fallbacks, c.Request.Method, c.Request.URL.Path); handler != nil {
			handler(c)
			return
		}
		Fail(c, NotFound("no such route"))
	})
	if len(settings.Authenticators) > 0 {
		if !settings.DisableSessionCookie {
			engine.Use(sessionCookie())
		}
		engine.Use(Authentication(settings.Authenticators...))
	}
	engine.Use(settings.Middleware...)
	// Before any route is registered, or the routes of the apps that come
	// first would not have it.
	for _, app := range apps {
		if with, ok := app.(WithMiddleware); ok {
			engine.Use(with.Middleware()...)
		}
	}

	p := &Project{
		settings: settings,
		engine:   engine,
		custom:   custom,
		doc:      &document{title: settings.Title, version: settings.Version},
	}
	engine.GET("/health", health)

	router := &Router{IRouter: engine, doc: p.doc, fallbacks: fallbacks}
	seen := map[string]bool{}
	for _, app := range apps {
		name := app.Name()
		if name == "" {
			return nil, fmt.Errorf("gorf: an app has no name")
		}
		if seen[name] {
			return nil, fmt.Errorf("gorf: app %q is registered twice", name)
		}
		seen[name] = true
		if err := app.Setup(p); err != nil {
			return nil, fmt.Errorf("gorf: setting up app %q: %w", name, err)
		}
		app.Routes(router)
		p.apps = append(p.apps, app)
	}

	if !settings.DisableDocs {
		engine.GET("/openapi.json", func(c *gin.Context) { c.JSON(http.StatusOK, p.doc.build()) })
		engine.GET("/docs", docsPage(settings.Title))
	}
	return p, nil
}

// Settings returns the settings the project was built from.
func (p *Project) Settings() Settings { return p.settings }

// Apps returns the project's apps, in the order they were registered.
func (p *Project) Apps() []App { return append([]App(nil), p.apps...) }

// Engine returns the Gin engine, for anything gorf does not cover.
func (p *Project) Engine() *gin.Engine { return p.engine }

// ServeHTTP makes a project an http.Handler, so it can be served by any
// server and called directly in tests.
func (p *Project) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.engine.ServeHTTP(w, r)
}

// OpenAPI returns the OpenAPI 3 document describing the project's resources.
func (p *Project) OpenAPI() map[string]any { return p.doc.build() }

// Run serves the project on Settings.Addr until the server stops.
func (p *Project) Run() error {
	return p.engine.Run(p.settings.Addr)
}

func health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
