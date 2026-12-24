package todos

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-gorf/gorf"
	"gorm.io/gorm"
)

// These routes are not ViewSets. A handler is Gin's, and can ask the
// database anything; it still has gorf's sign-in, permissions and errors.

// tagCount is how many todos a tag has.
type tagCount struct {
	Name  string `json:"name"`
	Todos int64  `json:"todos"`
}

// summary counts the todos: a report, which no list of objects is.
func (a *App) summary(c *gin.Context) {
	ctx := c.Request.Context()
	var counts struct {
		Open    int64 `json:"open"`
		Done    int64 `json:"done"`
		Overdue int64 `json:"overdue"`
	}
	// Aggregates, in one query. DB is the *gorm.DB behind a repository,
	// set to its model.
	err := a.plain.DB(ctx).Select(`
		count(CASE WHEN NOT done THEN 1 END) AS open,
		count(CASE WHEN done THEN 1 END) AS done,
		count(CASE WHEN NOT done AND due < CURRENT_TIMESTAMP THEN 1 END) AS overdue`).
		Scan(&counts).Error
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	// A join and a group.
	tags := []tagCount{}
	err = a.Tags.DB(ctx).
		Select("tags.name, count(todo_tags.todo_id) AS todos").
		Joins("LEFT JOIN todo_tags ON todo_tags.tag_id = tags.id").
		Group("tags.name").Order("todos DESC, tags.name").
		Scan(&tags).Error
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"open": counts.Open, "done": counts.Done, "overdue": counts.Overdue, "tags": tags,
	})
}

// setTags files a todo under the tags named, making the ones that are
// new: several tables changed together, so a transaction.
func (a *App) setTags(c *gin.Context) {
	if err := gorf.IsAuthenticated(c, gorf.ActionUpdate); err != nil {
		gorf.Fail(c, err)
		return
	}
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		gorf.Fail(c, gorf.Invalid(map[string]string{"tags": "must be a list of names"}))
		return
	}
	ctx := c.Request.Context()
	todo, err := a.Todos.Get(ctx, c.Param("id"))
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	// More than one model is changed, so this starts from the database
	// the app was given, which is set to none.
	err = a.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		tags := []Tag{}
		for _, name := range body.Tags {
			name = strings.ToLower(strings.TrimSpace(name))
			if name == "" {
				return gorf.Invalid(map[string]string{"tags": "a tag needs a name"})
			}
			tag := Tag{Name: name}
			if err := tx.Where(&tag).FirstOrCreate(&tag).Error; err != nil {
				return err
			}
			tags = append(tags, tag)
		}
		return tx.Model(todo).Association("Tags").Replace(tags)
	})
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	todo, err = a.Todos.Get(ctx, c.Param("id"))
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, todo)
}

// clearDone deletes every todo that is done, and says how many: raw SQL
// for the links, then a delete by condition, together or not at all.
func (a *App) clearDone(c *gin.Context) {
	if err := gorf.IsAuthenticated(c, gorf.ActionDelete); err != nil {
		gorf.Fail(c, err)
		return
	}
	var cleared int64
	err := a.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		err := tx.Exec("DELETE FROM todo_tags WHERE todo_id IN (SELECT id FROM todos WHERE done)").Error
		if err != nil {
			return err
		}
		res := tx.Where("done = ?", true).Delete(&Todo{})
		cleared = res.RowsAffected
		return res.Error
	})
	if err != nil {
		gorf.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cleared": cleared})
}
