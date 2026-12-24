package main

import (
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/browse"
	"github.com/go-gorf/gorf/examples/todo/lists"
	"github.com/go-gorf/gorf/examples/todo/todos"
)

// config is what the project is put together from.
type config struct {
	// Secret signs the tokens of users who sign in.
	Secret []byte
	// APIKey, if set, lets a script in without signing in.
	APIKey string
	// Addr is where the project listens; ":8080" when empty.
	Addr string
	// AdminOff leaves the admin out, for where it should not be reachable.
	AdminOff bool
	// BrowseOff leaves the browsable API out: every request gets JSON.
	BrowseOff bool
	// MaxLists is the most lists a user may have; zero is no limit.
	MaxLists int
	// Provider, if set, is an outside sign-in whose users are let in too:
	// Google, Auth0, Keycloak, Cognito, from oidc.New.
	Provider *auth.JWT
}

// newProject puts the project together, over whichever stores it is
// given. A request is signed in by a token from the users app, by an
// outside provider's or by an API key; the lists and todos apps serve the
// API; the admin manages their models, the users and their groups; and
// the API can be tried from a browser.
func newProject(st stores, cfg config) (*gorf.Project, *local.App, error) {
	tokens, err := auth.NewHMAC(cfg.Secret)
	if err != nil {
		return nil, nil, err
	}
	users, err := local.NewWith(st.Users, tokens)
	if err != nil {
		return nil, nil, err
	}
	// Authenticators are tried in turn; the first that knows the request
	// decides who it is from.
	authenticators := []gorf.Authenticator{tokens}
	if cfg.Provider != nil {
		// Someone who signs in at the provider gets a user here, in the
		// groups the provider's "groups" claim names.
		users.Accept(cfg.Provider, local.External{GroupsClaim: "groups"})
		authenticators = append(authenticators, cfg.Provider)
	}
	if cfg.APIKey != "" {
		authenticators = append(authenticators, apiKeys{cfg.APIKey: machine("script")})
	}

	listApp := lists.New(st.Lists)
	todoApp := todos.New(st.Todos, listApp)

	site := admin.New(admin.Options{
		Title:    "Todo admin",
		Login:    users.Login,
		Disabled: cfg.AdminOff,
	})
	admin.Register(site, todoApp.Repo, admin.ModelOptions{
		ListFields: []string{"id", "title", "done", "priority", "created_at"},
	})
	admin.Register(site, listApp.Repo, admin.ModelOptions{
		ListFields: []string{"id", "name", "owner"},
	})
	users.Admin(site) // the users and their groups

	// Open /api/todos in a browser and you get a page to try the API on,
	// signed in through the users app. Clients still get JSON.
	browsable := browse.New(browse.Options{LoginPath: "/auth/login", Disabled: cfg.BrowseOff})

	project, err := gorf.New(gorf.Settings{
		Title:          "Todo API",
		Version:        "1.0.0",
		Addr:           cfg.Addr,
		Authenticators: authenticators,
		// Settings of the project's own are kept by their type; the
		// lists app asks for its own in Setup.
		Custom: []any{lists.Settings{MaxLists: cfg.MaxLists}},
	}, users, listApp, todoApp, site, browsable)
	return project, users, err
}
