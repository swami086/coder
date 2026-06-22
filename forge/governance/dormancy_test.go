package governance_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/governance"
)

// fakeWorkspaceClient is a test double for WorkspaceClient.
type fakeWorkspaceClient struct {
	workspaces []governance.WorkspaceInfo
	deleted    []string
	warnings   map[string][]string
	listErr    error
}

func newFakeClient(ws ...governance.WorkspaceInfo) *fakeWorkspaceClient {
	return &fakeWorkspaceClient{
		workspaces: ws,
		warnings:   make(map[string][]string),
	}
}

func (f *fakeWorkspaceClient) ListWorkspaces(_ context.Context, _ string) ([]governance.WorkspaceInfo, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.workspaces, nil
}

func (f *fakeWorkspaceClient) DeleteWorkspace(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeWorkspaceClient) SendWarning(_ context.Context, id string, msg string) error {
	f.warnings[id] = append(f.warnings[id], msg)
	return nil
}

func (f *fakeWorkspaceClient) wasDeleted(id string) bool {
	for _, d := range f.deleted {
		if d == id {
			return true
		}
	}
	return false
}

func TestDormancyController_DeletesIdleWorkspace(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	threshold := 30 * 24 * time.Hour
	grace := 7 * 24 * time.Hour

	ws := governance.WorkspaceInfo{
		ID:         "ws-idle",
		OwnerID:    "user-1",
		LastUsedAt: now.Add(-(threshold + grace + time.Hour)),
	}

	client := newFakeClient(ws)
	policy := governance.GovernancePolicy{
		OrgID:             "org-1",
		DormancyThreshold: threshold,
		GracePeriod:       grace,
	}

	ctrl := governance.NewDormancyController(client, policy)
	ctrl.SetClock(func() time.Time { return now })

	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.True(t, client.wasDeleted("ws-idle"), "workspace idle past threshold+grace must be deleted")
}

func TestDormancyController_WarnBeforeThreshold(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	threshold := 30 * 24 * time.Hour
	warnBefore := 7 * 24 * time.Hour

	// Workspace has been idle for exactly (threshold - warnBefore).
	ws := governance.WorkspaceInfo{
		ID:         "ws-warn",
		OwnerID:    "user-1",
		LastUsedAt: now.Add(-(threshold - warnBefore)),
	}

	client := newFakeClient(ws)
	policy := governance.GovernancePolicy{
		OrgID:             "org-1",
		DormancyThreshold: threshold,
		WarnAt:            []time.Duration{warnBefore},
		GracePeriod:       0,
	}

	ctrl := governance.NewDormancyController(client, policy)
	ctrl.SetClock(func() time.Time { return now })

	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.False(t, client.wasDeleted("ws-warn"), "workspace not yet past threshold must not be deleted")
	require.NotEmpty(t, client.warnings["ws-warn"], "workspace at warning threshold must receive a warning")
}

func TestDormancyController_RequireInitialReconcile_BlocksDestructiveAction(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	threshold := 30 * 24 * time.Hour

	ws := governance.WorkspaceInfo{
		ID:         "ws-danger",
		OwnerID:    "user-1",
		LastUsedAt: now.Add(-(threshold + 24*time.Hour)),
	}

	client := newFakeClient(ws)
	policy := governance.GovernancePolicy{
		OrgID:                   "org-1",
		DormancyThreshold:       threshold,
		RequireInitialReconcile: true,
	}

	ctrl := governance.NewDormancyController(client, policy)
	ctrl.SetClock(func() time.Time { return now })

	// First call: safety guard active, no action expected.
	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.False(t, client.wasDeleted("ws-danger"), "must not delete on first reconcile with safety guard")

	// Second call: guard cleared, deletion should proceed.
	err = ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.True(t, client.wasDeleted("ws-danger"), "must delete after safety guard clears")
}

func TestDormancyController_DoesNotDeleteUnderThreshold(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	threshold := 30 * 24 * time.Hour

	// Workspace only idle for 5 days, well under the 30-day threshold.
	ws := governance.WorkspaceInfo{
		ID:         "ws-active",
		OwnerID:    "user-1",
		LastUsedAt: now.Add(-5 * 24 * time.Hour),
	}

	client := newFakeClient(ws)
	policy := governance.GovernancePolicy{
		OrgID:             "org-1",
		DormancyThreshold: threshold,
	}

	ctrl := governance.NewDormancyController(client, policy)
	ctrl.SetClock(func() time.Time { return now })

	err := ctrl.Reconcile(context.Background())
	require.NoError(t, err)
	require.False(t, client.wasDeleted("ws-active"), "workspace under threshold must not be deleted")
}
