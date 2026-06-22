package governance_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/governance"
)

type mockBuildClient struct {
	builds  []governance.BuildInfo
	deleted []string
}

func (m *mockBuildClient) ListFailedBuilds(_ context.Context, _ string, finishedBefore time.Time) ([]governance.BuildInfo, error) {
	var out []governance.BuildInfo
	for _, b := range m.builds {
		if b.FinishedAt != nil && b.FinishedAt.Before(finishedBefore) {
			out = append(out, b)
		}
	}
	return out, nil
}

func (m *mockBuildClient) DeleteBuild(_ context.Context, id string) error {
	m.deleted = append(m.deleted, id)
	return nil
}

func TestCleanupController_DeletesOldFailedBuilds(t *testing.T) {
	t.Parallel()

	now := time.Now()
	old := now.Add(-8 * 24 * time.Hour)    // 8 days ago, beyond 7-day retention
	recent := now.Add(-1 * 24 * time.Hour) // 1 day ago, within retention

	client := &mockBuildClient{
		builds: []governance.BuildInfo{
			{ID: "build-old", Status: "failed", FinishedAt: &old},
			{ID: "build-recent", Status: "failed", FinishedAt: &recent},
		},
	}

	ctrl := governance.NewCleanupController(client, governance.FailedBuildCleanupPolicy{
		OrgID:                "test",
		FailedBuildRetention: 7 * 24 * time.Hour,
	})
	ctrl.SetClock(func() time.Time { return now })

	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.deleted, "build-old")
	require.NotContains(t, client.deleted, "build-recent")
}

func TestCleanupController_SafetyGuard(t *testing.T) {
	t.Parallel()

	old := time.Now().Add(-10 * 24 * time.Hour)
	client := &mockBuildClient{
		builds: []governance.BuildInfo{
			{ID: "build-1", Status: "failed", FinishedAt: &old},
		},
	}
	ctrl := governance.NewCleanupController(client, governance.FailedBuildCleanupPolicy{
		RequireInitialReconcile: true,
	})

	// First call: safety guard active.
	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Empty(t, client.deleted, "first call with RequireInitialReconcile must not delete")

	// Second call: proceeds normally.
	err = ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.deleted, "build-1")
}
