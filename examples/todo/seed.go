package main

import (
	"context"
	"time"

	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/auth/local"
	"github.com/go-gorf/gorf/examples/todo/todos"
)

// The groups a new project starts with. A group is a set of permissions;
// a user is put in one with `gorf addtogroup <email> <group>` or in the
// admin.
var groups = map[string][]string{
	// members keep lists of their own.
	"members": {"view_list", "add_list", "change_list", "delete_list"},
	// readers may look at their lists and change nothing.
	"readers": {"view_list"},
}

// seed gives a new project something to look at: the groups, and a few
// todos. It does nothing to a project that already has either, so it is
// safe on every start.
func seed(ctx context.Context, users *local.App, st stores) error {
	if found, err := st.Users.Groups.List(ctx, gorf.Query{Limit: 1}); err != nil {
		return err
	} else if len(found.Items) == 0 {
		for name, permissions := range groups {
			if _, err := users.CreateGroup(ctx, name, permissions...); err != nil {
				return err
			}
		}
	}

	found, err := st.Todos.List(ctx, gorf.Query{Limit: 1})
	if err != nil || len(found.Items) > 0 {
		return err
	}
	nextWeek, lastWeek := time.Now().AddDate(0, 0, 7), time.Now().AddDate(0, 0, -7)
	for _, todo := range []todos.Todo{
		{Title: "Open /api/todos in a browser", Notes: "The browsable API shows the reply and a form for each method.", Priority: 3},
		{Title: "Sign in to the admin at /admin", Notes: "Staff manage todos, lists, users and groups there.", Priority: 2, Due: &nextWeek},
		{Title: "Read the API's description at /docs", Done: true},
		{Title: "Put a user in the members group", Notes: "gorf addtogroup <email> members: they can then keep lists.", Priority: 1, Due: &lastWeek},
	} {
		if err := st.Todos.Create(ctx, &todo); err != nil {
			return err
		}
	}
	return nil
}
