package main

import (
	"context"

	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/examples/todo/todos"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

// user is who a token says it is. The claim "staff" lets them into the admin.
type user struct {
	id    string
	staff bool
}

func (u user) ID() string    { return u.id }
func (u user) IsStaff() bool { return u.staff }

// userOf reads the user from a token's claims. A real project would look
// the subject up in its own table of users here.
func userOf(_ context.Context, claims jwt.MapClaims) (gorf.User, error) {
	subject, _ := claims.GetSubject()
	if subject == "" {
		return nil, gorf.ErrNotFound
	}
	staff, _ := claims["staff"].(bool)
	return user{id: subject, staff: staff}, nil
}

// newProject puts the project together: who is signed in is read from a
// token signed with secret, the todos app serves the API, and the admin
// manages the same todos. It listens on addr, or on :8080 if addr is empty.
func newProject(db *gorm.DB, secret []byte, addr string) (*gorf.Project, error) {
	tokens, err := auth.NewHMAC(secret)
	if err != nil {
		return nil, err
	}
	tokens.LoadUser = userOf

	todoApp, err := todos.New(db)
	if err != nil {
		return nil, err
	}
	site := admin.New(admin.Options{Title: "Todo admin"})
	admin.Register(site, todoApp.Repo, admin.ModelOptions{
		ListFields: []string{"id", "title", "done", "priority", "created_at"},
	})

	return gorf.New(gorf.Settings{
		Title:          "Todo API",
		Version:        "1.0.0",
		Addr:           addr,
		Authenticators: []gorf.Authenticator{tokens},
	}, todoApp, site)
}
