package todos

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
)

// serializer says what the struct tags cannot: who owns a todo is shown
// and never taken from a client, whether one is overdue is worked out,
// the most urgent todos must say why, and a todo goes in no list but
// one of its maker's own.
func (a *App) serializer() *gorf.Serializer[Todo] {
	return &gorf.Serializer[Todo]{
		ReadOnly: []string{"owner"},
		Computed: map[string]func(*gin.Context, *Todo) any{
			"overdue": func(_ *gin.Context, t *Todo) any {
				return !t.Done && t.Due != nil && t.Due.Before(time.Now())
			},
		},
		Validate: func(c *gin.Context, t *Todo) error {
			if t.Priority == 5 && t.Notes == "" {
				return gorf.Invalid(map[string]string{"notes": "are required for a todo of priority 5"})
			}
			// A new todo belongs to whoever made it.
			if user, ok := gorf.CurrentUser(c); ok && t.Owner == "" {
				t.Owner = user.ID()
			}
			// One model refers to another by its id, and the reference
			// is checked here: the list must be one the user can see.
			if t.List != 0 {
				if _, err := a.lists.Visible(c, t.List); err != nil {
					return gorf.Invalid(map[string]string{"list": "is not a list of yours"})
				}
			}
			return nil
		},
	}
}
