package governance

import (
	"context"
	"errors"
	"fmt"
)

// ErrQuotaExceeded is returned when a user has reached their workspace limit.
var ErrQuotaExceeded = errors.New("forge: workspace quota exceeded")

// QuotaClient is a narrow interface for the quota operations we need.
type QuotaClient interface {
	CountWorkspacesByUser(ctx context.Context, userID, orgID string) (int, error)
}

// QuotaEnforcer checks whether a new workspace build is allowed under the quota.
type QuotaEnforcer struct {
	client QuotaClient
	policy GovernancePolicy
}

// NewQuotaEnforcer returns a QuotaEnforcer using the given client and policy.
func NewQuotaEnforcer(client QuotaClient, policy GovernancePolicy) *QuotaEnforcer {
	return &QuotaEnforcer{client: client, policy: policy}
}

// Check returns ErrQuotaExceeded if the user has reached MaxWorkspacesPerUser.
// Returns nil if MaxWorkspacesPerUser is 0 (unlimited).
func (q *QuotaEnforcer) Check(ctx context.Context, userID, orgID string) error {
	if !q.policy.IsQuotaEnabled() {
		return nil
	}

	count, err := q.client.CountWorkspacesByUser(ctx, userID, orgID)
	if err != nil {
		return fmt.Errorf("governance: count workspaces for user %s: %w", userID, err)
	}

	if count >= q.policy.MaxWorkspacesPerUser {
		return ErrQuotaExceeded
	}
	return nil
}
