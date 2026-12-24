// Command todo_simple is gorf's example project: a to-do API with users who
// sign in, an admin and a browsable API, kept in a SQLite file.
//
//	go run ./examples/todo_simple
//
// Then open http://localhost:8080/api/todos in a browser, and
// http://localhost:8080/admin for the admin.
//
// It has no settings of its own. gorf's are read from the environment,
// as in every project, and all are optional:
//
//	GORF_ADDR           where to listen, such as localhost:9000
//	GORF_SECRET         signs the tokens of users who sign in
//	GORF_ADMIN          false leaves the admin out
//	GORF_BROWSABLE_API  false leaves the browsable API out
package main

import (
	"context"
	"log"
	"os"

	"github.com/glebarez/sqlite"
	"github.com/go-gorf/gorf"
	"gorm.io/gorm"
)

func main() {
	ctx := context.Background()
	db, err := gorm.Open(sqlite.Open("todo.sqlite"), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	// What the project is made of is in settings.go.
	cfg, users, todoApp, err := settings(db)
	if err != nil {
		log.Fatal(err)
	}
	project, err := gorf.New(cfg)
	if err != nil {
		log.Fatal(err)
	}

	// `gorf createuser`, `gorf changepassword` and the other user commands
	// end up here.
	if done, err := users.Manage(ctx, os.Args[1:], os.Stdin, os.Stdout); done {
		if err != nil {
			log.Fatal(err)
		}
		return
	}

	// A new project gets a few todos to look at, and, since there is
	// nobody to sign in as, a superuser whose password is shown once.
	if err := seed(ctx, todoApp.Repo); err != nil {
		log.Fatal(err)
	}
	password, err := users.EnsureAdmin(ctx, "admin@example.com")
	if err != nil {
		log.Fatal(err)
	}
	if password != "" {
		log.Printf("Made the first user. Sign in to the admin as admin@example.com with the password %s", password)
	}

	log.Fatal(project.Run())
}
