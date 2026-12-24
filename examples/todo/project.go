package main

import (
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/browse"
	"github.com/go-gorf/gorf/examples/todo/todos"
	"gorm.io/gorm"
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
}

// newProject puts the project together. A request is signed in by a token
// from the users app or by an API key; the todos app serves the API; and
// the admin manages the todos, the users and their groups, signing staff
// in with the same users app. The API can be tried from a browser.
func newProject(db *gorm.DB, cfg config) (*gorf.Project, *local.App, error) {
	tokens, err := auth.NewHMAC(cfg.Secret)
	if err != nil {
		return nil, nil, err
	}
	users, err := local.New(db, tokens)
	if err != nil {
		return nil, nil, err
	}
	authenticators := []gorf.Authenticator{tokens}
	if cfg.APIKey != "" {
		authenticators = append(authenticators, apiKeys{cfg.APIKey: machine("script")})
	}

	todoApp, err := todos.New(db)
	if err != nil {
		return nil, nil, err
	}

	site := admin.New(admin.Options{
		Title:    "Todo admin",
		Login:    users.Login,
		Disabled: cfg.AdminOff,
	})
	admin.Register(site, todoApp.Repo, admin.ModelOptions{
		ListFields: []string{"id", "title", "done", "priority", "created_at"},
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
	}, users, todoApp, site, browsable)
	return project, users, err
}
