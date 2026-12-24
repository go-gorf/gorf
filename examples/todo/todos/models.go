// Package todos is a gorf app: a to-do list.
package todos

import (
	"time"

	"github.com/go-gorf/gorf/gormi"
)

// Todo is one thing to do. Its tags say how clients see it: the JSON
// names, what is required, that the notes are long text, and, through
// gormi.Model, that the id and the times are read-only.
type Todo struct {
	gormi.Model
	Title    string     `json:"title" binding:"required,max=200"`
	Notes    string     `json:"notes" gorf:"text"`
	Done     bool       `json:"done"`
	Priority int        `json:"priority" binding:"min=0,max=5"`
	Due      *time.Time `json:"due"`
	Owner    string     `json:"owner"`
	// List is the id of the list the todo is in, from the lists app;
	// zero is none.
	List uint `json:"list"`
}
