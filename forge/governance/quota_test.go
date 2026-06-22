package governance_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/coder/coder/v2/forge/governance"
)

// fakeQuotaClient is a test double for QuotaClient.
type fakeQuotaClient struct {
	count    int
	countErr error
}

func (f *fakeQuotaClient) CountWorkspacesByUser(_ context.Context, _, _ string) (int, error) {
	return f.count, f.countErr
}

func TestQuotaEnforcer_UnderLimit(t *testing.T) {
	t.Parallel()

	client := &fakeQuotaClient{count: 2}
	policy := governance.GovernancePolicy{MaxWorkspacesPerUser: 5}
	enforcer := governance.NewQuotaEnforcer(client, policy)

	err := enforcer.Check(context.Background(), "user-1", "org-1")
	require.NoError(t, err)
}

func TestQuotaEnforcer_AtLimit(t *testing.T) {
	t.Parallel()

	client := &fakeQuotaClient{count: 5}
	policy := governance.GovernancePolicy{MaxWorkspacesPerUser: 5}
	enforcer := governance.NewQuotaEnforcer(client, policy)

	err := enforcer.Check(context.Background(), "user-1", "org-1")
	require.ErrorIs(t, err, governance.ErrQuotaExceeded)
}

func TestQuotaEnforcer_ZeroLimitUnlimited(t *testing.T) {
	t.Parallel()

	// count=100 but limit=0 means unlimited.
	client := &fakeQuotaClient{count: 100}
	policy := governance.GovernancePolicy{MaxWorkspacesPerUser: 0}
	enforcer := governance.NewQuotaEnforcer(client, policy)

	err := enforcer.Check(context.Background(), "user-1", "org-1")
	require.NoError(t, err)
}

func TestQuotaEnforcer_ClientErrorPropagated(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("db connection refused")
	client := &fakeQuotaClient{countErr: sentinel}
	policy := governance.GovernancePolicy{MaxWorkspacesPerUser: 5}
	enforcer := governance.NewQuotaEnforcer(client, policy)

	err := enforcer.Check(context.Background(), "user-1", "org-1")
	require.ErrorIs(t, err, sentinel)
}
