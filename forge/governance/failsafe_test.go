package governance_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/governance"
)

// TestDormancyController_FailSafe verifies that RequireInitialReconcile
// prevents workspace deletion on the first reconcile cycle.
func TestDormancyController_FailSafe(t *testing.T) {
	t.Parallel()

	now := time.Now()
	// Workspace idle for 35 days, well beyond the 30d threshold.
	oldWS := governance.WorkspaceInfo{
		ID:         "ws-old",
		LastUsedAt: now.Add(-35 * 24 * time.Hour),
	}
	client := &mockWorkspaceClientFS{workspaces: []governance.WorkspaceInfo{oldWS}}

	ctrl := governance.NewDormancyController(client, governance.GovernancePolicy{
		OrgID:                   "test",
		DormancyThreshold:       30 * 24 * time.Hour,
		GracePeriod:             24 * time.Hour,
		RequireInitialReconcile: true,
	})
	ctrl.SetClock(func() time.Time { return now })

	// First call with RequireInitialReconcile: must NOT delete.
	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Empty(t, client.deleted, "RequireInitialReconcile must prevent deletion on first cycle")

	// Second call: permitted to act.
	err = ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.deleted, "ws-old")
}

// TestUpdateController_FailSafe verifies the same pattern for the update controller.
func TestUpdateController_FailSafe(t *testing.T) {
	t.Parallel()

	now := time.Now()
	staleWS := governance.TemplateUpdateInfo{
		WorkspaceID:      "ws-stale",
		CurrentVersionID: "v1",
		LatestVersionID:  "v2",
		UpdatedAt:        now.Add(-48 * time.Hour),
	}
	client := &mockUpdateClientFS{workspaces: []governance.TemplateUpdateInfo{staleWS}}

	ctrl := governance.NewUpdateController(client, governance.GovernancePolicy{
		RequireInitialReconcile: true,
	}, 24*time.Hour)
	ctrl.SetClock(func() time.Time { return now })

	// First call: no-op.
	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Empty(t, client.rebuilt, "RequireInitialReconcile must prevent rebuild on first cycle")

	// Second call: acts.
	err = ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.Contains(t, client.rebuilt, "ws-stale")
}

// TestQuotaEnforcer_FailOpen verifies that QuotaEnforcer propagates client errors
// rather than silently permitting or blocking workspace creation.
func TestQuotaEnforcer_FailOpen(t *testing.T) {
	t.Parallel()

	failingClient := &failingQuotaClient{}
	enforcer := governance.NewQuotaEnforcer(failingClient, governance.GovernancePolicy{
		MaxWorkspacesPerUser: 5,
	})

	// A client error must propagate so the caller can decide what to do.
	err := enforcer.Check(context.Background(), "user-1", "org-1")
	require.Error(t, err, "expected error from failing client to propagate")
}

// mockWorkspaceClientFS is a test double for WorkspaceClient used in failsafe tests.
// Named with FS suffix to avoid collision with fakeWorkspaceClient in dormancy_test.go.
type mockWorkspaceClientFS struct {
	workspaces []governance.WorkspaceInfo
	deleted    []string
	warned     []string
}

func (m *mockWorkspaceClientFS) ListWorkspaces(_ context.Context, _ string) ([]governance.WorkspaceInfo, error) {
	return m.workspaces, nil
}

func (m *mockWorkspaceClientFS) DeleteWorkspace(_ context.Context, id string) error {
	m.deleted = append(m.deleted, id)
	return nil
}

func (m *mockWorkspaceClientFS) SendWarning(_ context.Context, id string, _ string) error {
	m.warned = append(m.warned, id)
	return nil
}

// mockUpdateClientFS is a test double for UpdateClient used in failsafe tests.
// Named with FS suffix to avoid collision with mockUpdateClient in updates_test.go.
type mockUpdateClientFS struct {
	workspaces []governance.TemplateUpdateInfo
	rebuilt    []string
	warned     []string
}

func (m *mockUpdateClientFS) ListOutdatedWorkspaces(_ context.Context, _ string) ([]governance.TemplateUpdateInfo, error) {
	return m.workspaces, nil
}

func (m *mockUpdateClientFS) StartWorkspaceBuild(_ context.Context, id string) error {
	m.rebuilt = append(m.rebuilt, id)
	return nil
}

func (m *mockUpdateClientFS) SendUpdateWarning(_ context.Context, id string, _ string) error {
	m.warned = append(m.warned, id)
	return nil
}

type failingQuotaClient struct{}

func (f *failingQuotaClient) CountWorkspacesByUser(_ context.Context, _, _ string) (int, error) {
	return 0, fmt.Errorf("database unavailable")
}
