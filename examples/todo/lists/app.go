package lists

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// Settings are the app's own settings. A project that has some puts a
// value of this type in gorf.Settings.Custom; the app asks for it by its
// type in Setup, so there is no name to misspell.
type Settings struct {
	// MaxLists is the most lists one user may have; zero is no limit.
	MaxLists int
}

// App is the lists app.
type App struct {
	// Repo stores the lists, in whichever store the project chose.
	Repo gorf.Repository[List]

	settings Settings
}

// New returns the app, keeping its lists in repo.
func New(repo gorf.Repository[List]) *App { return &App{Repo: repo} }

// Name implements gorf.App.
func (a *App) Name() string { return "lists" }

// Setup reads the app's settings, if the project has any.
func (a *App) Setup(p *gorf.Project) error {
	a.settings, _ = gorf.SettingsOf[Settings](p)
	return nil
}

// Routes serves the lists at /api/lists. Two things decide what a request
// may do there, and they are separate on purpose:
//
//   - Permissions say which actions a user may take at all. They come
//     from the user's groups: view_list to read, add_list to make one,
//     and so on, as Django's model permissions do.
//   - Scope says which lists those actions reach: a user's own.
func (a *App) Routes(r *gorf.Router) {
	lists := &gorf.ViewSet[List]{
		Repo:         limited{a.Repo, a},
		Permissions:  []gorf.Permission{gorf.ModelPermissions("list")},
		Scope:        Mine,
		SearchFields: []string{"name"},
		Serializer: &gorf.Serializer[List]{
			ReadOnly: []string{"owner"},
			Validate: func(c *gin.Context, list *List) error {
				// A new list belongs to whoever made it.
				if user, ok := gorf.CurrentUser(c); ok && list.Owner == "" {
					list.Owner = user.ID()
				}
				return nil
			},
		},
	}
	// Not every store sorts: a DynamoDB table does not.
	if gorf.AbilitiesOf(a.Repo).Order {
		lists.OrderFields, lists.Ordering = []string{"name", "created_at"}, []string{"name"}
	}
	lists.Register(r.Group("/api"), "/lists")
}

// Mine is the scope of a request for lists: its user's own. A superuser
// sees every list.
func Mine(c *gin.Context) ([]gorf.Filter, error) {
	user, ok := gorf.CurrentUser(c)
	if !ok {
		return nil, gorf.Unauthorized("authentication required")
	}
	if super, ok := user.(interface{ IsSuperuser() bool }); ok && super.IsSuperuser() {
		return nil, nil
	}
	return []gorf.Filter{{Field: "owner", Value: user.ID()}}, nil
}

// Visible returns the list with that id, if the request's user may see
// it; otherwise it is not found. Other apps use it to check a list a
// request names.
func (a *App) Visible(c *gin.Context, id uint) (*List, error) {
	scope, err := Mine(c)
	if err != nil {
		return nil, err
	}
	list, err := a.Repo.Get(c.Request.Context(), strconv.FormatUint(uint64(id), 10))
	if err != nil {
		return nil, err
	}
	if len(scope) > 0 && list.Owner != scope[0].Value {
		return nil, gorf.ErrNotFound
	}
	return list, nil
}

// limited is the lists' repository with a rule added: a user has no more
// lists than the settings allow. Wrapping a repository is how a resource
// is given a rule about storing, whatever the store is.
type limited struct {
	gorf.Repository[List]
	app *App
}

// Abilities passes on what the store itself can do. A wrapper has to: it
// has the five methods of a Repository and no others.
func (r limited) Abilities() gorf.Abilities { return gorf.AbilitiesOf(r.Repository) }

func (r limited) Create(ctx context.Context, list *List) error {
	if most := r.app.settings.MaxLists; most > 0 {
		theirs, err := r.Repository.List(ctx, gorf.Query{Limit: most, Filters: []gorf.Filter{{Field: "Owner", Value: list.Owner}}})
		if err != nil {
			return err
		}
		if len(theirs.Items) >= most {
			return gorf.Invalid(map[string]string{"name": fmt.Sprintf("you have %d lists, which is the most there can be", most)})
		}
	}
	return r.Repository.Create(ctx, list)
}
