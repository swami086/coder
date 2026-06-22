package governance_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/governance"
)

type mockUpdateClient struct {
	workspaces []governance.TemplateUpdateInfo
	rebuilt    []string
	warned     []string
}

func (m *mockUpdateClient) ListOutdatedWorkspaces(_ context.Context, _ string) ([]governance.TemplateUpdateInfo, error) {
	return m.workspaces, nil
}

func (m *mockUpdateClient) StartWorkspaceBuild(_ context.Context, wsID string) error {
	m.rebuilt = append(m.rebuilt, wsID)
	return nil
}

func (m *mockUpdateClient) SendUpdateWarning(_ context.Context, wsID string, _ string) error {
	m.warned = append(m.warned, wsID)
	return nil
}

func TestUpdateController_Reconcile_ForcesAfterGrace(t *testing.T) {
	t.Parallel()

	now := time.Now()
	client := &mockUpdateClient{
		workspaces: []governance.TemplateUpdateInfo{
			{
				WorkspaceID:      "ws-stale",
				LatestVersionID:  "v2",
				CurrentVersionID: "v1",
				UpdatedAt:        now.Add(-25 * time.Hour), // grace exceeded
			},
		},
	}

	ctrl := governance.NewUpdateController(client, governance.GovernancePolicy{}, 24*time.Hour)
	ctrl.SetClock(func() time.Time { return now })

	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.rebuilt, "ws-stale")
}

func TestUpdateController_Reconcile_WarnsDuringGrace(t *testing.T) {
	t.Parallel()

	now := time.Now()
	client := &mockUpdateClient{
		workspaces: []governance.TemplateUpdateInfo{
			{
				WorkspaceID:      "ws-warn",
				LatestVersionID:  "v2",
				CurrentVersionID: "v1",
				UpdatedAt:        now.Add(-20 * time.Hour), // past half-grace (12h), before grace (24h)
			},
		},
	}

	ctrl := governance.NewUpdateController(client, governance.GovernancePolicy{}, 24*time.Hour)
	ctrl.SetClock(func() time.Time { return now })

	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.warned, "ws-warn")
	require.Empty(t, client.rebuilt, "should not rebuild within grace period")
}

func TestUpdateController_Reconcile_RequireInitialReconcile(t *testing.T) {
	t.Parallel()

	client := &mockUpdateClient{
		workspaces: []governance.TemplateUpdateInfo{
			{WorkspaceID: "ws-1", UpdatedAt: time.Now().Add(-48 * time.Hour)},
		},
	}

	ctrl := governance.NewUpdateController(client, governance.GovernancePolicy{
		RequireInitialReconcile: true,
	}, 24*time.Hour)

	// First call: safety guard active.
	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Empty(t, client.rebuilt, "first call should be no-op")

	// Second call: acts normally.
	err = ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.rebuilt, "ws-1")
}
