package main

import (
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/examples/todo_database/todos"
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

	// The admin manages the todos, their tags, the users and their
	// groups. The todos' repository is one over a query of the app's own,
	// and the admin takes it like any other.
	site := admin.New(admin.Options{Title: "Todo admin", Login: users.Login})
	admin.Register(site, todoApp.Todos, admin.ModelOptions{
		ListFields: []string{"id", "title", "done", "priority", "created_at"},
	})
	admin.Register(site, todoApp.Tags)
	users.Admin(site)

	return gorf.Settings{
		Title:          "Todo API, with the database in hand",
		Version:        "1.0.0",
		Authenticators: []gorf.Authenticator{tokens},
		// The installed apps, in the order they are set up.
		Apps: []gorf.App{users, todoApp, site},
	}, users, todoApp, nil
}
