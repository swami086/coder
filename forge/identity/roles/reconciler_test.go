package roles

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/codersdk"
)

// fakeRoleStore is an in-memory RoleStore for tests.
type fakeRoleStore struct {
	roles map[string]database.CustomRole
}

func newFakeRoleStore() *fakeRoleStore {
	return &fakeRoleStore{roles: make(map[string]database.CustomRole)}
}

func (f *fakeRoleStore) CustomRoles(_ context.Context, arg database.CustomRolesParams) ([]database.CustomRole, error) {
	var out []database.CustomRole
	for _, r := range f.roles {
		if r.OrganizationID.UUID == arg.OrganizationID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRoleStore) InsertCustomRole(_ context.Context, arg database.InsertCustomRoleParams) (database.CustomRole, error) {
	role := database.CustomRole{
		Name:           arg.Name,
		DisplayName:    arg.DisplayName,
		OrganizationID: arg.OrganizationID,
		OrgPermissions: arg.OrgPermissions,
	}
	f.roles[arg.Name] = role
	return role, nil
}

func (f *fakeRoleStore) UpdateCustomRole(_ context.Context, arg database.UpdateCustomRoleParams) (database.CustomRole, error) {
	role := f.roles[arg.Name]
	role.DisplayName = arg.DisplayName
	role.OrgPermissions = arg.OrgPermissions
	f.roles[arg.Name] = role
	return role, nil
}

func (f *fakeRoleStore) DeleteCustomRole(_ context.Context, arg database.DeleteCustomRoleParams) error {
	delete(f.roles, arg.Name)
	return nil
}

func TestReconciler_InsertNewRole(t *testing.T) {
	t.Parallel()

	store := newFakeRoleStore()
	rec := NewReconciler(store)
	orgID := uuid.New()

	specs := []ForgeCustomRole{
		{
			Name:        "forge-dev",
			DisplayName: "Forge Developer",
			OrgID:       orgID,
			Permissions: []codersdk.Permission{
				{ResourceType: "workspace", Action: codersdk.ActionCreate},
			},
		},
	}

	err := rec.Reconcile(context.Background(), orgID, specs)
	require.NoError(t, err)
	assert.Contains(t, store.roles, "forge-dev")
}

func TestReconciler_Idempotent(t *testing.T) {
	t.Parallel()

	store := newFakeRoleStore()
	rec := NewReconciler(store)
	orgID := uuid.New()

	specs := []ForgeCustomRole{
		{
			Name:        "forge-dev",
			DisplayName: "Forge Developer",
			OrgID:       orgID,
		},
	}

	require.NoError(t, rec.Reconcile(context.Background(), orgID, specs))
	require.NoError(t, rec.Reconcile(context.Background(), orgID, specs))

	assert.Len(t, store.roles, 1, "second reconcile must not duplicate the role")
}

func TestReconciler_DeleteRemovedSpec(t *testing.T) {
	t.Parallel()

	store := newFakeRoleStore()
	rec := NewReconciler(store)
	orgID := uuid.New()

	// Seed two roles.
	specs := []ForgeCustomRole{
		{Name: "forge-dev", OrgID: orgID},
		{Name: "forge-admin", OrgID: orgID},
	}
	require.NoError(t, rec.Reconcile(context.Background(), orgID, specs))
	require.Len(t, store.roles, 2)

	// Remove forge-admin from specs.
	require.NoError(t, rec.Reconcile(context.Background(), orgID, specs[:1]))
	assert.Contains(t, store.roles, "forge-dev")
	assert.NotContains(t, store.roles, "forge-admin")
}
