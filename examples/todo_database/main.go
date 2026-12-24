// Command todo_database is gorf's second example: the to-do API of
// examples/todo_simple again, written by someone who wants the database in
// hand. Its todos have tags, and it shows each way past a plain
// repository that gorf leaves open, all in the todos package:
//
//   - a repository over a query of your own (With): todos with their
//     tags preloaded, and /api/inbox, the same table through a condition;
//   - a repository in front of another, which changes what Delete does;
//   - plain handlers that use GORM directly (DB): a report with
//     aggregates and a join, a transaction over three tables, raw SQL.
//
// Read examples/todo_simple first. This one is for when that is not enough.
//
//	go run ./examples/todo_database
//
// Then open http://localhost:8080/api/todos in a browser.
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
	if err := seed(ctx, todoApp); err != nil {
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
