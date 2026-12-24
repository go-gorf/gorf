package todos

import (
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
)

// App is the to-do app. Repo is exported so that other apps, such as the
// admin, can use the same store.
type App struct {
	db   *gorm.DB
	Repo *gormi.Repository[Todo]
}

// New returns the app, keeping its todos in db.
func New(db *gorm.DB) (*App, error) {
	repo, err := gormi.NewRepository[Todo](db)
	if err != nil {
		return nil, err
	}
	return &App{db: db, Repo: repo}, nil
}

// Name implements gorf.App.
func (a *App) Name() string { return "todos" }

// Setup creates or updates the app's table.
func (a *App) Setup(*gorf.Project) error {
	return a.db.AutoMigrate(&Todo{})
}

// Routes serves the todos at /api/todos: anyone may read them, and only
// a signed-in user may change them.
func (a *App) Routes(r *gorf.Router) {
	todos := &gorf.ViewSet[Todo]{
		Repo:         a.Repo,
		Permissions:  []gorf.Permission{gorf.IsAuthenticatedOrReadOnly},
		FilterFields: []string{"done", "priority", "owner"},
		SearchFields: []string{"title", "notes"},
		OrderFields:  []string{"title", "priority", "created_at"},
		Ordering:     []string{"-created_at"},
		Serializer:   serializer(),
	}
	todos.Register(r.Group("/api"), "/todos")
}
