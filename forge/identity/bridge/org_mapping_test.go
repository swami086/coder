package bridge_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/identity/bridge"
)

func TestLoadOrgMapping_Empty(t *testing.T) {
	t.Parallel()

	defaultOrg := uuid.New()
	m, err := bridge.LoadOrgMapping(defaultOrg, "")
	require.NoError(t, err)
	require.Equal(t, defaultOrg, m.DefaultOrgID)
	require.Empty(t, m.GroupOrgMap)
}

func TestLoadOrgMapping_YAML(t *testing.T) {
	t.Parallel()

	orgA := uuid.New()
	orgB := uuid.New()
	content := `
default_org_id: "` + orgA.String() + `"
group_orgs:
  platform-team: "` + orgA.String() + `"
  security-team: "` + orgB.String() + `"
`
	dir := t.TempDir()
	f := filepath.Join(dir, "orgs.yaml")
	require.NoError(t, os.WriteFile(f, []byte(content), 0o600))

	m, err := bridge.LoadOrgMapping(uuid.New(), f)
	require.NoError(t, err)
	require.Equal(t, orgA, m.DefaultOrgID)
	require.Equal(t, orgA, m.GroupOrgMap["platform-team"])
	require.Equal(t, orgB, m.GroupOrgMap["security-team"])
}

func TestOrgIDsForGroups_DefaultFallback(t *testing.T) {
	t.Parallel()

	defaultOrg := uuid.New()
	m := &bridge.OrgMapping{
		DefaultOrgID: defaultOrg,
		GroupOrgMap:  map[string]uuid.UUID{},
	}
	// No matching groups — should return just default.
	orgs := m.OrgIDsForGroups([]string{"unknown-group"})
	require.Len(t, orgs, 1)
	require.Equal(t, defaultOrg, orgs[0])
}

func TestOrgIDsForGroups_Mapped(t *testing.T) {
	t.Parallel()

	orgA := uuid.New()
	orgB := uuid.New()
	m := &bridge.OrgMapping{
		DefaultOrgID: uuid.New(),
		GroupOrgMap: map[string]uuid.UUID{
			"platform": orgA,
			"security": orgB,
		},
	}
	orgs := m.OrgIDsForGroups([]string{"platform", "security", "other"})
	require.Len(t, orgs, 2, "only mapped orgs, no default since at least one match")
	require.Contains(t, orgs, orgA)
	require.Contains(t, orgs, orgB)
}

func TestParseEnvMapping(t *testing.T) {
	t.Parallel()

	orgID := uuid.New()
	m, err := bridge.ParseEnvMapping("platform=" + orgID.String())
	require.NoError(t, err)
	require.Equal(t, orgID, m["platform"])
}

func TestParseEnvMapping_Invalid(t *testing.T) {
	t.Parallel()

	_, err := bridge.ParseEnvMapping("noequalssign")
	require.Error(t, err)
}
