// Command todo is the gorf project that shows what gorf can do: a to-do
// API with lists, users, groups and permissions, an admin and a browsable
// API, on a SQL database or on DynamoDB.
//
//	go run ./examples/todo
//
// Then open http://localhost:8080/api/todos in a browser, and
// http://localhost:8080/admin for the admin. Its settings are read from
// the environment, and all are optional:
//
//	TODO_ADDR          where to listen, such as localhost:9000
//	TODO_SECRET        signs the tokens of users who sign in
//	TODO_API_KEY       lets a script in, by its X-API-Key header
//	TODO_ADMIN=off     leaves the admin out
//	TODO_BROWSE=off    leaves the browsable API out
//	TODO_SEED=off      starts with no groups and no todos
//	TODO_MAX_LISTS     the most lists a user may have; 10 unless set
//	TODO_STORE         sqlite (the default) or dynamodb
//	DYNAMODB_ENDPOINT  with TODO_STORE=dynamodb: DynamoDB Local's address
//	TODO_OIDC_ISSUER   lets users of an OpenID Connect provider in too,
//	TODO_OIDC_AUDIENCE with the client id their tokens are meant for
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/auth/oidc"
)

func main() {
	ctx := context.Background()
	st, err := chosenStores(ctx, os.Getenv("TODO_STORE"))
	if err != nil {
		log.Fatal(err)
	}
	cfg := config{
		Secret:    auth.SecretOr(os.Getenv("TODO_SECRET")),
		APIKey:    os.Getenv("TODO_API_KEY"),
		Addr:      os.Getenv("TODO_ADDR"),
		AdminOff:  os.Getenv("TODO_ADMIN") == "off",
		BrowseOff: os.Getenv("TODO_BROWSE") == "off",
		MaxLists:  10,
	}
	if most, err := strconv.Atoi(os.Getenv("TODO_MAX_LISTS")); err == nil {
		cfg.MaxLists = most
	}
	// Sign-in somewhere else is a setting, not a rewrite: the provider's
	// tokens are checked against the keys it publishes.
	if issuer := os.Getenv("TODO_OIDC_ISSUER"); issuer != "" {
		if cfg.Provider, err = oidc.New(ctx, issuer, os.Getenv("TODO_OIDC_AUDIENCE")); err != nil {
			log.Fatal(err)
		}
	}

	project, users, err := newProject(st, cfg)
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

	if os.Getenv("TODO_SEED") != "off" {
		if err := seed(ctx, users, st); err != nil {
			log.Fatal(err)
		}
	}
	// On the first run there is nobody to sign in as, so a superuser is
	// made and its password shown, once.
	password, err := users.EnsureAdmin(ctx, "admin@example.com")
	if err != nil {
		log.Fatal(err)
	}
	if password != "" {
		log.Printf("Made the first user. Sign in to the admin as admin@example.com with the password %s", password)
	}

	log.Fatal(project.Run())
}

// chosenStores opens the store the environment asks for.
func chosenStores(ctx context.Context, name string) (stores, error) {
	switch name {
	case "", "sqlite":
		return sqlStores("todo.sqlite")
	case "dynamodb":
		client, err := dynamoClient(ctx, os.Getenv("DYNAMODB_ENDPOINT"))
		if err != nil {
			return stores{}, err
		}
		return dynamoStores(client), nil
	}
	return stores{}, fmt.Errorf("TODO_STORE is %q: use sqlite or dynamodb", name)
}
