package todos

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/examples/todo/lists"
)

// App is the to-do app. Repo is exported so that other apps, such as the
// admin, can use the same store.
type App struct {
	Repo gorf.Repository[Todo]

	lists *lists.App
}

// New returns the app, keeping its todos in repo. It needs the lists app,
// since a todo can be in a list.
func New(repo gorf.Repository[Todo], lists *lists.App) *App {
	return &App{Repo: repo, lists: lists}
}

// Name implements gorf.App.
func (a *App) Name() string { return "todos" }

// Setup has nothing to do: the project made the tables with its store.
func (a *App) Setup(*gorf.Project) error { return nil }

// Routes serves the todos at /api/todos: anyone may read them, and only
// a signed-in user may change them.
func (a *App) Routes(r *gorf.Router) {
	api := r.Group("/api")
	todos := &gorf.ViewSet[Todo]{
		Repo:         a.Repo,
		Permissions:  []gorf.Permission{gorf.IsAuthenticatedOrReadOnly},
		FilterFields: []string{"done", "priority", "owner", "list"},
		SearchFields: []string{"title", "notes"},
		Serializer:   a.serializer(),
	}
	// Not every store sorts: a DynamoDB table does not.
	if gorf.AbilitiesOf(a.Repo).Order {
		todos.OrderFields, todos.Ordering = []string{"title", "priority", "created_at"}, []string{"-created_at"}
	}
	todos.Register(api, "/todos")

	// A route that is no ViewSet is a plain Gin handler. gorf.Require
	// guards it with the same permissions a ViewSet takes.
	api.GET("/lists/:id/summary", gorf.Require(gorf.ActionRetrieve, gorf.ModelPermissions("list")), a.summary)
}

// Summary says how the todos of a list stand.
type Summary struct {
	List    string `json:"list"`
	Open    int    `json:"open"`
	Done    int    `json:"done"`
	Overdue int    `json:"overdue"`
}

// summary counts the todos of one of the user's lists. Its errors are
// gorf's own, so a client is answered as it is everywhere else:
// {"status": 404, "message": "no such list"}.
func (a *App) summary(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		gorf.Fail(c, gorf.NotFound("no such list"))
		return
	}
	list, err := a.lists.Visible(c, uint(id))
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	found, err := a.Repo.List(c.Request.Context(), gorf.Query{Filters: []gorf.Filter{{Field: "List", Value: list.ID}}})
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	out := Summary{List: list.Name}
	for _, todo := range found.Items {
		switch {
		case todo.Done:
			out.Done++
		case todo.Due != nil && todo.Due.Before(time.Now()):
			out.Overdue++
			out.Open++
		default:
			out.Open++
		}
	}
	c.JSON(http.StatusOK, out)
}
