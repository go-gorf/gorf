// Package todos is a gorf app: a to-do list with tags, written with the
// database in hand where a ViewSet over a table is not enough.
package todos

import (
	"time"

	"github.com/go-gorf/gorf/gormi"
)

// Todo is one thing to do. Its tags are another table's, joined through
// a third, which is where a plain repository stops: Tags is read-only to
// clients, filled by a preload and changed at a route of its own.
type Todo struct {
	gormi.Model
	Title    string     `json:"title" binding:"required,max=200"`
	Notes    string     `json:"notes" gorf:"text"`
	Done     bool       `json:"done"`
	Priority int        `json:"priority" binding:"min=0,max=5"`
	Due      *time.Time `json:"due"`
	Tags     []Tag      `json:"tags" gorm:"many2many:todo_tags" gorf:"readonly"`
}

// Tag is a word todos are filed under.
type Tag struct {
	gormi.Model
	Name string `json:"name" binding:"required,max=50" gorm:"uniqueIndex"`
}
