package roles

import (
	"context"

	"github.com/google/uuid"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/codersdk"
)

// ForgeCustomRole describes a custom role managed by the Forge parity layer.
type ForgeCustomRole struct {
	Name        string
	DisplayName string
	OrgID       uuid.UUID
	Permissions []codersdk.Permission
}

// RoleStore is the narrow DB interface used by Reconciler.
type RoleStore interface {
	CustomRoles(ctx context.Context, arg database.CustomRolesParams) ([]database.CustomRole, error)
	InsertCustomRole(ctx context.Context, arg database.InsertCustomRoleParams) (database.CustomRole, error)
	UpdateCustomRole(ctx context.Context, arg database.UpdateCustomRoleParams) (database.CustomRole, error)
	DeleteCustomRole(ctx context.Context, arg database.DeleteCustomRoleParams) error
}

// Reconciler ensures the DB state matches the desired set of ForgeCustomRole
// specs for an organization. It is idempotent: re-running with the same specs
// is a no-op.
type Reconciler struct {
	db RoleStore
}

// NewReconciler creates a Reconciler backed by db.
func NewReconciler(db RoleStore) *Reconciler {
	return &Reconciler{db: db}
}

// Reconcile upserts roles present in specs and deletes roles in the DB that
// are absent from specs.
func (r *Reconciler) Reconcile(ctx context.Context, orgID uuid.UUID, specs []ForgeCustomRole) error {
	existing, err := r.db.CustomRoles(ctx, database.CustomRolesParams{
		OrganizationID:     orgID,
		ExcludeOrgRoles:    false,
		IncludeSystemRoles: false,
	})
	if err != nil {
		return err
	}

	existingByName := make(map[string]database.CustomRole, len(existing))
	for _, role := range existing {
		existingByName[role.Name] = role
	}

	specNames := make(map[string]struct{}, len(specs))
	for _, spec := range specs {
		specNames[spec.Name] = struct{}{}
		dbPerms := toDBPermissions(spec.Permissions)
		nullOrgID := uuid.NullUUID{UUID: orgID, Valid: true}

		if _, exists := existingByName[spec.Name]; exists {
			_, err = r.db.UpdateCustomRole(ctx, database.UpdateCustomRoleParams{
				Name:           spec.Name,
				DisplayName:    spec.DisplayName,
				OrganizationID: nullOrgID,
				OrgPermissions: dbPerms,
			})
		} else {
			_, err = r.db.InsertCustomRole(ctx, database.InsertCustomRoleParams{
				Name:           spec.Name,
				DisplayName:    spec.DisplayName,
				OrganizationID: nullOrgID,
				OrgPermissions: dbPerms,
				IsSystem:       false,
			})
		}
		if err != nil {
			return err
		}
	}

	// Delete roles in DB that are no longer in specs.
	for name := range existingByName {
		if _, keep := specNames[name]; !keep {
			nullOrgID := uuid.NullUUID{UUID: orgID, Valid: true}
			if err := r.db.DeleteCustomRole(ctx, database.DeleteCustomRoleParams{
				Name:           name,
				OrganizationID: nullOrgID,
			}); err != nil {
				return err
			}
		}
	}

	return nil
}
