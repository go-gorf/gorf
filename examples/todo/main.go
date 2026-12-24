// Command todo is a small gorf project: a to-do API with an admin.
//
//	go run ./examples/todo
//
// Then open http://localhost:8080/docs for the API and
// http://localhost:8080/admin for the admin. TODO_ADDR, such as
// "localhost:9000", has it listen somewhere else.
package main

import (
	"crypto/rand"
	"log"
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

func main() {
	db, err := gorm.Open(sqlite.Open("todo.sqlite"), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}

	// Tokens are signed with TODO_SECRET. Without one, a secret is made up
	// for this run and a staff token is printed to try things out with.
	secret := []byte(os.Getenv("TODO_SECRET"))
	if len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			log.Fatal(err)
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub": "developer", "staff": true, "exp": time.Now().Add(24 * time.Hour).Unix(),
		}).SignedString(secret)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("TODO_SECRET is not set. A staff token for this run, good for a day:\n\n%s\n", token)
	}

	project, err := newProject(db, secret, os.Getenv("TODO_ADDR"))
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(project.Run())
}
