package main

import (
	"context"
	"time"

	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/examples/todo_database/todos"
)

// seed gives a new project something to look at: a few todos with tags.
// It does nothing to a project that already has some.
func seed(ctx context.Context, app *todos.App) error {
	found, err := app.Todos.List(ctx, gorf.Query{Limit: 1})
	if err != nil || len(found.Items) > 0 {
		return err
	}
	home, work := todos.Tag{Name: "home"}, todos.Tag{Name: "work"}
	for _, tag := range []*todos.Tag{&home, &work} {
		if err := app.Tags.Create(ctx, tag); err != nil {
			return err
		}
	}
	nextWeek, lastWeek := time.Now().AddDate(0, 0, 7), time.Now().AddDate(0, 0, -7)
	for _, todo := range []todos.Todo{
		{Title: "Open /api/inbox", Notes: "The todos that are not done, through a query of the app's own.", Priority: 3, Tags: []todos.Tag{work}},
		{Title: "Open /api/summary", Notes: "A report: aggregates and a join.", Priority: 2, Due: &nextWeek, Tags: []todos.Tag{work}},
		{Title: "Water the plants", Priority: 1, Due: &lastWeek, Tags: []todos.Tag{home}},
		{Title: "Read examples/todo_simple", Done: true, Tags: []todos.Tag{home, work}},
	} {
		if err := app.Todos.Create(ctx, &todo); err != nil {
			return err
		}
	}
	return nil
}
