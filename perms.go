package gorf

import "github.com/gin-gonic/gin"

// PermissionHolder is a user who can be asked whether they hold a named
// permission, as Django's users can with has_perm. The users of package
// auth/local are, whether they sign in with a password or through an
// outside provider.
type PermissionHolder interface {
	HasPerm(perm string) bool
}

// PermissionName is the name of the permission an action on a model
// needs, as Django names them: view_todo, add_todo, change_todo and
// delete_todo for the model "todo".
func PermissionName(action Action, model string) string {
	verb := "view"
	switch action {
	case ActionCreate:
		verb = "add"
	case ActionUpdate:
		verb = "change"
	case ActionDelete:
		verb = "delete"
	}
	return verb + "_" + model
}

// HasPerm allows a request only from a signed-in user who holds the
// permission.
func HasPerm(perm string) Permission {
	return func(c *gin.Context, _ Action) error {
		return holds(c, perm)
	}
}

// ModelPermissions allows each action on a model only to users who hold
// the permission for it, in the manner of Django REST framework's
// DjangoModelPermissions: listing and retrieving need view_<model>,
// creating add_<model>, updating change_<model> and deleting
// delete_<model>.
//
//	&gorf.ViewSet[Todo]{
//		Repo:        repo,
//		Permissions: []gorf.Permission{gorf.ModelPermissions("todo")},
//	}
func ModelPermissions(model string) Permission {
	return func(c *gin.Context, action Action) error {
		return holds(c, PermissionName(action, model))
	}
}

func holds(c *gin.Context, perm string) error {
	user, ok := CurrentUser(c)
	if !ok {
		return Unauthorized("authentication required")
	}
	if holder, ok := user.(PermissionHolder); !ok || !holder.HasPerm(perm) {
		return Forbidden("you do not have the permission " + perm)
	}
	return nil
}
