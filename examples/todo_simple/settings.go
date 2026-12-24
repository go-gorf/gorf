package main

import (
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/examples/todo_simple/todos"
	"gorm.io/gorm"
)

// settings are the project's, as settings.py is a Django project's: what
// it is called, who signs its requests in, and its installed apps. It
// also returns the two apps main has more to do with.
func settings(db *gorm.DB) (gorf.Settings, *local.App, *todos.App, error) {
	// The secret that signs the users' tokens is GORF_SECRET.
	tokens, err := auth.NewHMAC(auth.Secret())
	if err != nil {
		return gorf.Settings{}, nil, nil, err
	}
	users, err := local.New(db, tokens)
	if err != nil {
		return gorf.Settings{}, nil, nil, err
	}
	todoApp, err := todos.New(db)
	if err != nil {
		return gorf.Settings{}, nil, nil, err
	}

	// The admin manages the todos, the users and their groups. It comes
	// with the browsable API: open /api/todos in a browser and you get a
	// page to try the API on. Clients still get JSON.
	site := admin.New(admin.Options{Title: "Todo admin", Login: users.Login})
	admin.Register(site, todoApp.Repo, admin.ModelOptions{
		ListFields: []string{"id", "title", "done", "priority", "created_at"},
	})
	users.Admin(site)

	return gorf.Settings{
		Title:          "Todo API",
		Version:        "1.0.0",
		Authenticators: []gorf.Authenticator{tokens},
		// The installed apps, in the order they are set up.
		Apps: []gorf.App{users, todoApp, site},
	}, users, todoApp, nil
}
