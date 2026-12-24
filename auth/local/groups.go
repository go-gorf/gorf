package local

import (
	"context"
	"slices"
	"strings"

	"github.com/go-gorf/gorf"
	"github.com/go-gorf/gorf/admin"
)

// Admin registers the users and the groups with an admin site, with boxes
// to tick for a user's groups and for the permissions of a user or a
// group. The permissions offered are those of every model the site has
// when its pages are opened, so the order of registering does not matter.
func (a *App) Admin(site *admin.Site) {
	perms := func(context.Context) ([]string, error) { return site.Permissions(), nil }
	admin.Register(site, a.Repo, admin.ModelOptions{
		ListFields: []string{"id", "email", "name", "staff", "superuser", "active"},
		Choices:    map[string]admin.Choices{"groups": a.groupNames, "permissions": perms},
		// A password is typed into the form and kept only as a hash.
		Secrets: []admin.Secret{{
			Name: "password",
			Help: "At least 8 characters. It is kept as a hash and cannot be read back.",
			Set:  a.setPasswordOf,
		}},
	})
	admin.Register(site, a.Groups, admin.ModelOptions{
		ListFields: []string{"id", "name"},
		Choices:    map[string]admin.Choices{"permissions": perms},
	})
}

// groupNames lists the names of all groups, in order.
func (a *App) groupNames(ctx context.Context) ([]string, error) {
	var names []string
	err := a.db.WithContext(ctx).Model(&Group{}).Order("name").Pluck("name", &names).Error
	return names, err
}

// CreateGroup adds a group with those permissions.
func (a *App) CreateGroup(ctx context.Context, name string, permissions ...string) (*Group, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, gorf.Invalid(map[string]string{"name": "is required"})
	}
	if _, err := a.group(ctx, name); err == nil {
		return nil, gorf.Invalid(map[string]string{"name": "is already in use"})
	}
	group := &Group{Name: name, Permissions: permissions}
	if err := a.Groups.Create(ctx, group); err != nil {
		return nil, err
	}
	return group, nil
}

func (a *App) group(ctx context.Context, name string) (*Group, error) {
	var found []Group
	if err := a.db.WithContext(ctx).Where(&Group{Name: name}).Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, gorf.ErrNotFound
	}
	return &found[0], nil
}

// AddToGroup puts a user in a group. It returns gorf.ErrNotFound if
// either is not there.
func (a *App) AddToGroup(ctx context.Context, email, group string) error {
	user, err := a.byEmail(ctx, email)
	if err != nil {
		return err
	}
	if _, err := a.group(ctx, group); err != nil {
		return err
	}
	if slices.Contains(user.Groups, group) {
		return nil
	}
	user.Groups = append(user.Groups, group)
	return a.Repo.Update(ctx, user.ID(), user)
}
