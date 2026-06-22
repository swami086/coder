package governance_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/governance"
)

func TestGovernancePolicyZeroValueIsSafe(t *testing.T) {
	t.Parallel()

	var p governance.GovernancePolicy

	require.False(t, p.IsDormancyEnabled(), "zero policy must not enable dormancy")
	require.False(t, p.IsQuotaEnabled(), "zero policy must not enable quota")
	require.False(t, p.AutostopRequirement, "zero policy must not enable autostop requirement")
	require.False(t, p.RequireInitialReconcile, "zero policy must not require initial reconcile guard")
}

func TestGovernancePolicyDormancyThreshold(t *testing.T) {
	t.Parallel()

	t.Run("zero threshold disables dormancy", func(t *testing.T) {
		t.Parallel()

		p := governance.GovernancePolicy{DormancyThreshold: 0}
		require.False(t, p.IsDormancyEnabled())
	})

	t.Run("positive threshold enables dormancy", func(t *testing.T) {
		t.Parallel()

		p := governance.GovernancePolicy{DormancyThreshold: 30 * 24 * time.Hour}
		require.True(t, p.IsDormancyEnabled())
	})

	t.Run("negative threshold does not enable dormancy", func(t *testing.T) {
		t.Parallel()

		p := governance.GovernancePolicy{DormancyThreshold: -1 * time.Hour}
		require.False(t, p.IsDormancyEnabled())
	})
}
