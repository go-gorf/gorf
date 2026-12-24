// Package lists is a gorf app: the lists a user keeps their todos in.
//
// It is the example's private half. A todo can be read by anyone; a list
// is seen by its owner alone, and only by users whose groups allow it.
package lists

import "github.com/go-gorf/gorf/gormi"

// List is a list of todos that belongs to one user.
type List struct {
	gormi.Model
	Name  string `json:"name" binding:"required,max=100"`
	Owner string `json:"owner"`
}
