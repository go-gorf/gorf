package todos

import (
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
)

// App is the to-do app. Each of its repositories is a way of using GORM
// that gorf leaves open; docs/control.md goes through them.
type App struct {
	db *gorm.DB
	// Todos are the todos with their tags: a repository over a query of
	// the app's own, wrapped so that deleting a todo clears its tags.
	Todos gorf.Repository[Todo]
	// Inbox is the same table seen through a condition: what is not done.
	Inbox *gormi.Repository[Todo]
	Tags  *gormi.Repository[Tag]

	// plain is the repository the others are made from, kept for the
	// queries the app writes itself.
	plain *gormi.Repository[Todo]
}

// New returns the app, keeping its todos in db.
func New(db *gorm.DB) (*App, error) {
	plain, err := gormi.NewRepository[Todo](db)
	if err != nil {
		return nil, err
	}
	tags, err := gormi.NewRepository[Tag](db)
	if err != nil {
		return nil, err
	}
	// With shapes every query of a repository with GORM's own scopes.
	// A preload: each todo comes with its tags.
	tagged := plain.With(func(db *gorm.DB) *gorm.DB { return db.Preload("Tags") })
	// A condition on top of it: only what is still to do.
	inbox := tagged.With(func(db *gorm.DB) *gorm.DB { return db.Where("done = ?", false) })

	return &App{
		db:    db,
		Todos: clearing{Repository: tagged},
		Inbox: inbox,
		Tags:  tags,
		plain: plain,
	}, nil
}

// Name implements gorf.App.
func (a *App) Name() string { return "todos" }

// Setup creates or updates the app's tables.
func (a *App) Setup(*gorf.Project) error {
	return a.db.AutoMigrate(&Todo{}, &Tag{})
}

// Routes serves the app. The first three are ViewSets, each over a
// repository made in New; the last three are plain handlers, in
// handlers.go, that use GORM directly.
func (a *App) Routes(r *gorf.Router) {
	api := r.Group("/api")
	open := []gorf.Permission{gorf.IsAuthenticatedOrReadOnly}

	(&gorf.ViewSet[Todo]{
		Repo:         a.Todos,
		Permissions:  open,
		FilterFields: []string{"done", "priority"},
		SearchFields: []string{"title", "notes"},
		OrderFields:  []string{"title", "priority", "created_at"},
		Ordering:     []string{"-created_at"},
	}).Register(api, "/todos")

	// The same todos through another query, to read only.
	(&gorf.ViewSet[Todo]{
		Repo:         a.Inbox,
		Actions:      []gorf.Action{gorf.ActionList, gorf.ActionRetrieve},
		SearchFields: []string{"title", "notes"},
		Ordering:     []string{"-priority", "due"},
	}).Register(api, "/inbox")

	(&gorf.ViewSet[Tag]{
		Repo:         a.Tags,
		Permissions:  open,
		SearchFields: []string{"name"},
		Ordering:     []string{"name"},
	}).Register(api, "/tags")

	api.GET("/summary", a.summary)
	api.PUT("/todos/:id/tags", a.setTags)
	api.POST("/todos/clear-done", a.clearDone)
}
