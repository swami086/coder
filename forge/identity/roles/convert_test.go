package roles

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/coder/coder/v2/coderd/rbac/policy"
	"github.com/coder/coder/v2/codersdk"
)

func TestToDBPermissions_ValidRoundTrip(t *testing.T) {
	t.Parallel()

	input := []codersdk.Permission{
		{Negate: false, ResourceType: "workspace", Action: codersdk.ActionCreate},
		{Negate: true, ResourceType: "template", Action: codersdk.ActionRead},
		{Negate: false, ResourceType: "user", Action: codersdk.ActionUpdate},
		{Negate: false, ResourceType: "organization", Action: codersdk.ActionDelete},
	}

	got := toDBPermissions(input)

	assert.Len(t, got, 4)
	assert.Equal(t, false, got[0].Negate)
	assert.Equal(t, "workspace", got[0].ResourceType)
	assert.Equal(t, policy.Action("create"), got[0].Action)
	assert.Equal(t, true, got[1].Negate)
	assert.Equal(t, "template", got[1].ResourceType)
	assert.Equal(t, policy.Action("read"), got[1].Action)
}

func TestToDBPermissions_InvalidActionsFiltered(t *testing.T) {
	t.Parallel()

	input := []codersdk.Permission{
		{Negate: false, ResourceType: "workspace", Action: codersdk.ActionCreate},
		{Negate: false, ResourceType: "workspace", Action: codersdk.ActionSSH},
		{Negate: false, ResourceType: "workspace", Action: codersdk.ActionUse},
	}

	got := toDBPermissions(input)

	// Only ActionCreate passes the validAction check.
	assert.Len(t, got, 1)
	assert.Equal(t, policy.Action("create"), got[0].Action)
}

func TestToDBPermissions_EmptyResourceFiltered(t *testing.T) {
	t.Parallel()

	input := []codersdk.Permission{
		{Negate: false, ResourceType: "", Action: codersdk.ActionCreate},
		{Negate: false, ResourceType: "workspace", Action: codersdk.ActionRead},
	}

	got := toDBPermissions(input)

	assert.Len(t, got, 1)
	assert.Equal(t, "workspace", got[0].ResourceType)
}
