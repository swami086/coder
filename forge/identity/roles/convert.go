// Package roles provides custom-role conversion mirroring AGPL sdkPermissionToDB.
package roles

import (
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/rbac/policy"
	"github.com/coder/coder/v2/codersdk"
)

// toDBPermissions converts SDK permissions to DB format, mirroring the AGPL
// sdkPermissionToDB used in enterprise/coderd/roles.go.
// Invalid action/resource combinations are silently filtered.
func toDBPermissions(perms []codersdk.Permission) database.CustomRolePermissions {
	out := make(database.CustomRolePermissions, 0, len(perms))
	for _, p := range perms {
		if !validAction(p.Action) || !validResource(string(p.ResourceType)) {
			continue
		}
		out = append(out, database.CustomRolePermission{
			Negate:       p.Negate,
			ResourceType: string(p.ResourceType),
			Action:       policy.Action(p.Action),
		})
	}
	return out
}

func validAction(a codersdk.RBACAction) bool {
	switch a {
	case codersdk.ActionCreate, codersdk.ActionRead, codersdk.ActionUpdate, codersdk.ActionDelete:
		return true
	default:
		return false
	}
}

func validResource(resource string) bool {
	return resource != ""
}
