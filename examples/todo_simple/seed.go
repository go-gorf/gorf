package main

import (
	"context"
	"time"

	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/examples/todo_simple/todos"
)

// seed gives a new project something to look at: a few todos. It does
// nothing to a project that already has some, so it is safe on every
// start.
func seed(ctx context.Context, repo gorf.Repository[todos.Todo]) error {
	found, err := repo.List(ctx, gorf.Query{Limit: 1})
	if err != nil || len(found.Items) > 0 {
		return err
	}
	nextWeek, lastWeek := time.Now().AddDate(0, 0, 7), time.Now().AddDate(0, 0, -7)
	for _, todo := range []todos.Todo{
		{Title: "Open /api/todos in a browser", Notes: "The browsable API shows the reply and a form for each method.", Priority: 3},
		{Title: "Sign in to the admin at /admin", Notes: "Staff manage todos, users and groups there.", Priority: 2, Due: &nextWeek},
		{Title: "Read the API's description at /docs", Done: true},
		{Title: "Make a user", Notes: "gorf createuser <email>, or in the admin.", Priority: 1, Due: &lastWeek},
	} {
		if err := repo.Create(ctx, &todo); err != nil {
			return err
		}
	}
	return nil
}
