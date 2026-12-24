// Command todo is a small gorf project: a to-do API with users, an API
// key and an admin.
//
//	go run ./examples/todo
//
// Then open http://localhost:8080/docs for the API and
// http://localhost:8080/admin for the admin. It reads three settings from
// the environment, all optional: TODO_SECRET signs the tokens, TODO_API_KEY
// lets a script in, TODO_ADDR, such as "localhost:9000", says where to
// listen, TODO_ADMIN=off leaves the admin out and TODO_BROWSE=off the
// browsable API.
package main

import (
	"context"
	"log"
	"os"

	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf/auth"
	"gorm.io/gorm"
)

func main() {
	db, err := gorm.Open(sqlite.Open("todo.sqlite"), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	project, users, err := newProject(db, config{
		Secret: auth.SecretOr(os.Getenv("TODO_SECRET")),
		APIKey: os.Getenv("TODO_API_KEY"),
		Addr:   os.Getenv("TODO_ADDR"),
		// TODO_ADMIN=off leaves the admin out.
		AdminOff: os.Getenv("TODO_ADMIN") == "off",
		// TODO_BROWSE=off leaves the browsable API out.
		BrowseOff: os.Getenv("TODO_BROWSE") == "off",
	})
	if err != nil {
		log.Fatal(err)
	}

	// `gorf createuser`, `gorf changepassword` and the other user commands
	// end up here.
	if done, err := users.Manage(context.Background(), os.Args[1:], os.Stdin, os.Stdout); done {
		if err != nil {
			log.Fatal(err)
		}
		return
	}

	// On the first run there is nobody to sign in as, so a superuser is
	// made and its password shown, once.
	password, err := users.EnsureAdmin(context.Background(), "admin@example.com")
	if err != nil {
		log.Fatal(err)
	}
	if password != "" {
		log.Printf("Made the first user. Sign in to the admin as admin@example.com with the password %s", password)
	}

	log.Fatal(project.Run())
}
