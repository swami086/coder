package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadRolesFile(t *testing.T) {
	t.Parallel()
	content := `- name: forge-dev
  display_name: Forge Developer
  org_id: test-org
  permissions:
    - workspace:read
    - workspace:create
`
	dir := t.TempDir()
	f := filepath.Join(dir, "roles.yaml")
	require.NoError(t, os.WriteFile(f, []byte(content), 0o600))

	got, err := loadRolesFile(f)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, ForgeRole{
		Name:        "forge-dev",
		DisplayName: "Forge Developer",
		OrgID:       "test-org",
		Permissions: []string{"workspace:read", "workspace:create"},
	}, got[0])
}

func TestLoadRolesFile_NotFound(t *testing.T) {
	t.Parallel()
	_, err := loadRolesFile("/does/not/exist.yaml")
	require.Error(t, err)
}

func TestLoadRolesFile_InvalidYAML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(f, []byte("not: valid: yaml: ["), 0o600))

	_, err := loadRolesFile(f)
	require.Error(t, err)
}

func TestSpecToRole(t *testing.T) {
	t.Parallel()
	spec := ForgeRole{
		Name:        "forge-dev",
		DisplayName: "Forge Developer",
		OrgID:       "test-org",
		Permissions: []string{"workspace:read", "workspace:create", "!template:delete"},
	}
	role := specToRole(spec, "test-org")
	require.Equal(t, "forge-dev", role.Name)
	require.Equal(t, "Forge Developer", role.DisplayName)
	require.Len(t, role.OrganizationPermissions, 3)
	require.False(t, role.OrganizationPermissions[0].Negate)
	require.Equal(t, "workspace", string(role.OrganizationPermissions[0].ResourceType))
	require.Equal(t, "read", string(role.OrganizationPermissions[0].Action))
	require.True(t, role.OrganizationPermissions[2].Negate)
	require.Equal(t, "template", string(role.OrganizationPermissions[2].ResourceType))
}
