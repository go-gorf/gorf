// Package local keeps a project's users in its own database, with hashed
// passwords, in the manner of Django's built-in users. It is a gorf app:
// it serves a login, hands out tokens, and says who a token belongs to.
//
//	tokens, _ := auth.NewHMAC(auth.Secret())
//	users, _ := local.New(db, tokens)
//	project, _ := gorf.New(gorf.Settings{
//		Authenticators: []gorf.Authenticator{tokens},
//		Apps:           []gorf.App{users},
//	})
package local

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth"
	"github.com/go-gorf/gorf/gormi"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// User is someone who can sign in.
type User struct {
	gormi.Model
	Email string `json:"email" gorm:"uniqueIndex;not null" gorf:"unique" binding:"required"`
	Name  string `json:"name"`
	// Staff may use the admin.
	Staff bool `json:"staff"`
	// Superuser is for whoever runs the project: a superuser is staff and
	// is to be allowed everything, whatever else is decided about users.
	Superuser bool `json:"superuser"`
	// Active is false for an account that may no longer sign in. Its
	// tokens stop working at once.
	Active bool `json:"active"`
	// Groups are the names of the groups the user is in, and Permissions
	// the names of the permissions given to the user alone. What a user
	// may do is both together; see HasPerm.
	Groups      []string `json:"groups" gorm:"serializer:json"`
	Permissions []string `json:"permissions" gorm:"serializer:json"`
	// Subject says who the user is at an outside provider, for one who
	// signs in there and has no password here; see Accept.
	Subject *string `json:"subject" gorm:"uniqueIndex" gorf:"readonly,unique"`
	// PasswordHash is never sent to clients nor taken from them.
	PasswordHash string `json:"-"`

	// granted is what the user's groups allow, read when a request is
	// signed in.
	granted map[string]bool
}

// HasPerm implements gorf.PermissionHolder, as Django's has_perm does: an
// active superuser has every permission; anyone else has those given to
// them and those of their groups. An inactive user has none.
func (u *User) HasPerm(perm string) bool {
	if !u.Active {
		return false
	}
	return u.Superuser || u.granted[perm] || slices.Contains(u.Permissions, perm)
}

// Group is a set of permissions that users are put in to be given them
// together: a role.
type Group struct {
	gormi.Model
	Name        string   `json:"name" gorm:"uniqueIndex;not null" gorf:"unique" binding:"required"`
	Permissions []string `json:"permissions" gorm:"serializer:json"`
}

// TableName keeps the table's name apart from an app's own "groups".
func (Group) TableName() string { return "gorf_groups" }

// ID implements gorf.User.
func (u *User) ID() string { return strconv.FormatUint(uint64(u.Model.ID), 10) }

// Username is the user's email address, which is what they sign in with.
func (u *User) Username() string { return u.Email }

// IsStaff implements admin.Staff.
func (u *User) IsStaff() bool { return (u.Staff || u.Superuser) && u.Active }

// IsSuperuser reports whether the user is an active superuser.
func (u *User) IsSuperuser() bool { return u.Superuser && u.Active }

// TableName keeps the table's name apart from an app's own "users".
func (User) TableName() string { return "gorf_users" }

// App is the users app.
type App struct {
	// Repo stores the users and Groups the groups. Admin registers both
	// with an admin site.
	Repo   gorf.Repository[User]
	Groups gorf.Repository[Group]
	// TokenLifetime is how long a sign-in lasts; 12 hours unless set.
	TokenLifetime time.Duration
	// Path is where the app's routes are served; "/auth" unless set.
	Path string

	// db is set when the users are kept with GORM, whose tables the app
	// then makes itself.
	db     *gorm.DB
	tokens *auth.JWT
}

// Stores are where the users and the groups are kept. Any two
// repositories do: a store that holds the fields tagged gorf:"unique" to
// one object each, as package dynamo does, keeps two users from sharing
// an email.
type Stores struct {
	Users  gorf.Repository[User]
	Groups gorf.Repository[Group]
}

// New returns the app, with its users kept in db. Its tokens are signed
// by tokens, which has to come from auth.NewHMAC, and tokens is told to
// look its users up here.
func New(db *gorm.DB, tokens *auth.JWT) (*App, error) {
	if err := signs(tokens); err != nil {
		return nil, err
	}
	repo, err := gormi.NewRepository[User](db)
	if err != nil {
		return nil, err
	}
	groups, err := gormi.NewRepository[Group](db)
	if err != nil {
		return nil, err
	}
	app, err := NewWith(Stores{Users: repo, Groups: groups}, tokens)
	if err != nil {
		return nil, err
	}
	app.db = db
	return app, nil
}

// NewWith is New for users kept somewhere else, such as DynamoDB:
//
//	local.NewWith(local.Stores{
//		Users:  dynamo.MustRepository[local.User](client, "users"),
//		Groups: dynamo.MustRepository[local.Group](client, "groups"),
//	}, tokens)
func NewWith(stores Stores, tokens *auth.JWT) (*App, error) {
	if stores.Users == nil || stores.Groups == nil {
		return nil, errors.New("local: Stores needs both Users and Groups")
	}
	if err := signs(tokens); err != nil {
		return nil, err
	}
	app := &App{Repo: stores.Users, Groups: stores.Groups, tokens: tokens}
	tokens.LoadUser = app.userOf
	return app, nil
}

// signs checks that the tokens can be signed here, and not only read.
func signs(tokens *auth.JWT) error {
	if _, err := tokens.Sign(jwt.MapClaims{}, time.Minute); err != nil {
		return fmt.Errorf("local: %w", err)
	}
	return nil
}

// one returns the object whose field has that value, or ErrNotFound.
func one[T any](ctx context.Context, repo gorf.Repository[T], field string, value any) (*T, error) {
	found, err := repo.List(ctx, gorf.Query{Limit: 1, Filters: []gorf.Filter{{Field: field, Value: value}}})
	if err != nil {
		return nil, err
	}
	if len(found.Items) == 0 {
		return nil, gorf.ErrNotFound
	}
	return &found.Items[0], nil
}

// all reads every object of a repository, whichever way it pages.
func all[T any](ctx context.Context, repo gorf.Repository[T]) ([]T, error) {
	found, err := repo.List(ctx, gorf.Query{})
	return found.Items, err
}

// Name implements gorf.App.
func (a *App) Name() string { return "users" }

// Setup creates or updates the users' tables, where they are kept with
// GORM. Tables elsewhere are made with the project's infrastructure.
func (a *App) Setup(*gorf.Project) error {
	if a.db == nil {
		return nil
	}
	return a.db.AutoMigrate(&User{}, &Group{})
}

// Routes serves POST /auth/login, GET /auth/me and POST /auth/password.
func (a *App) Routes(r *gorf.Router) {
	path := a.Path
	if path == "" {
		path = "/auth"
	}
	group := r.Group(path)
	group.POST("/login", a.login)
	group.POST("/password", gorf.Require(gorf.ActionUpdate, gorf.IsAuthenticated), a.changePassword)
	group.GET("/me", gorf.Require(gorf.ActionRetrieve, gorf.IsAuthenticated), func(c *gin.Context) {
		user, _ := gorf.CurrentUser(c)
		c.JSON(http.StatusOK, user)
	})
}

func (a *App) lifetime() time.Duration {
	if a.TokenLifetime > 0 {
		return a.TokenLifetime
	}
	return 12 * time.Hour
}

type loginInput struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (a *App) login(c *gin.Context) {
	var in loginInput
	if err := c.ShouldBindJSON(&in); err != nil {
		gorf.Fail(c, gorf.BadRequest("email and password are required"))
		return
	}
	token, err := a.Login(c.Request.Context(), in.Email, in.Password)
	if errors.Is(err, gorf.ErrNotFound) {
		gorf.Fail(c, gorf.Unauthorized("wrong email or password"))
		return
	}
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token":      token,
		"token_type": "Bearer",
		"expires_in": int(a.lifetime().Seconds()),
	})
}

type passwordInput struct {
	Current string `json:"current" binding:"required"`
	New     string `json:"new" binding:"required"`
}

// changePassword gives the signed-in user a new password, if they know
// the one they have.
func (a *App) changePassword(c *gin.Context) {
	var in passwordInput
	if err := c.ShouldBindJSON(&in); err != nil {
		gorf.Fail(c, gorf.BadRequest("current and new are required"))
		return
	}
	current, _ := gorf.CurrentUser(c)
	user, ok := current.(*User)
	if !ok {
		gorf.Fail(c, gorf.Forbidden("this account has no password here"))
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Current)) != nil {
		gorf.Fail(c, gorf.Invalid(map[string]string{"current": "is not your password"}))
		return
	}
	if err := a.SetPassword(c.Request.Context(), user.Email, in.New); err != nil {
		gorf.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// dummyHash is compared against when there is no such user, so that a
// login takes as long for an unknown email as for a wrong password and
// does not tell the two apart.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("no such user"), bcrypt.DefaultCost)

// Login checks an email and password and returns a token for the user.
// It returns gorf.ErrNotFound when they do not match or the account is
// not active. It has the shape of admin.Login, so the admin can sign
// people in with it.
func (a *App) Login(ctx context.Context, email, password string) (string, error) {
	user, err := a.byEmail(ctx, email)
	if errors.Is(err, gorf.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return "", gorf.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil || !user.Active {
		return "", gorf.ErrNotFound
	}
	return a.tokens.Sign(jwt.MapClaims{"sub": user.ID(), "email": user.Email}, a.lifetime())
}

// userOf finds the user a token belongs to. An account that was removed
// or made inactive after the token was signed is no longer let in.
func (a *App) userOf(ctx context.Context, claims jwt.MapClaims) (gorf.User, error) {
	subject, _ := claims.GetSubject()
	user, err := a.Repo.Get(ctx, subject)
	if err != nil {
		return nil, err
	}
	if !user.Active {
		return nil, gorf.ErrNotFound
	}
	return user, a.grant(ctx, user)
}

// grant reads what the user's groups allow, so that HasPerm can answer
// without the database.
func (a *App) grant(ctx context.Context, user *User) error {
	user.granted = nil
	if len(user.Groups) == 0 {
		return nil
	}
	// Groups are few: reading them all asks nothing special of the store.
	groups, err := all(ctx, a.Groups)
	if err != nil {
		return err
	}
	user.granted = map[string]bool{}
	for _, group := range groups {
		if !slices.Contains(user.Groups, group.Name) {
			continue
		}
		for _, perm := range group.Permissions {
			user.granted[perm] = true
		}
	}
	return nil
}

func (a *App) byEmail(ctx context.Context, email string) (*User, error) {
	email = normalize(email)
	if email == "" {
		return nil, gorf.ErrNotFound
	}
	return one(ctx, a.Repo, "Email", email)
}

func normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// hash checks a new password and hashes it. bcrypt reads no more than 72
// bytes, so a longer one is refused instead of being cut short unseen.
func hash(password string) (string, error) {
	if len(password) < 8 {
		return "", gorf.Invalid(map[string]string{"password": "must be at least 8 characters"})
	}
	if len(password) > 72 {
		return "", gorf.Invalid(map[string]string{"password": "must be at most 72 bytes"})
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hashed), err
}

// CreateUser adds an active user.
func (a *App) CreateUser(ctx context.Context, email, password string, staff bool) (*User, error) {
	email = normalize(email)
	if _, err := mail.ParseAddress(email); err != nil || strings.ContainsAny(email, " <>") {
		return nil, gorf.Invalid(map[string]string{"email": "must be an email address"})
	}
	hashed, err := hash(password)
	if err != nil {
		return nil, err
	}
	if _, err := a.byEmail(ctx, email); err == nil {
		return nil, gorf.Invalid(map[string]string{"email": "is already in use"})
	}
	user := &User{Email: email, Staff: staff, Active: true, PasswordHash: hashed}
	if err := a.Repo.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

// SetPassword gives a user a new password.
func (a *App) SetPassword(ctx context.Context, email, password string) error {
	user, err := a.byEmail(ctx, email)
	if err != nil {
		return err
	}
	hashed, err := hash(password)
	if err != nil {
		return err
	}
	user.PasswordHash = hashed
	return a.Repo.Update(ctx, user.ID(), user)
}

// setPasswordOf gives the user with that ID a new password, for the admin.
func (a *App) setPasswordOf(ctx context.Context, id, password string) error {
	user, err := a.Repo.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.SetPassword(ctx, user.Email, password)
}

// EnsureAdmin makes the first user of a new project: if there are no
// users yet, it adds a superuser with that email and a password it makes
// up, and returns the password so that it can be shown once. When there
// are users already it does nothing and the password is empty.
func (a *App) EnsureAdmin(ctx context.Context, email string) (password string, err error) {
	if found, err := a.Repo.List(ctx, gorf.Query{Limit: 1}); err != nil || len(found.Items) > 0 {
		return "", err
	}
	random := make([]byte, 15)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	password = base64.RawURLEncoding.EncodeToString(random)
	user, err := a.CreateUser(ctx, email, password, true)
	if err != nil {
		return "", err
	}
	user.Superuser = true
	if err := a.Repo.Update(ctx, user.ID(), user); err != nil {
		return "", err
	}
	return password, nil
}
