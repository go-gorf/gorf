package todos

import (
	"context"

	"github.com/go-gorf/gorf/gormi"
	"gorm.io/gorm"
)

// clearing is a repository in front of another: it is the todos'
// repository in everything but Delete, which also removes the todo's
// links to its tags, in one transaction. A ViewSet and the admin take it
// as they take any repository.
type clearing struct {
	*gormi.Repository[Todo]
}

// Delete removes the todo and what ties it to its tags, or neither.
func (r clearing) Delete(ctx context.Context, id string) error {
	todo, err := r.Get(ctx, id)
	if err != nil {
		return err
	}
	// DB is the *gorm.DB behind the repository: from here it is GORM.
	return r.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(todo).Association("Tags").Clear(); err != nil {
			return err
		}
		return tx.Delete(todo).Error
	})
}
