package governance

import (
	"context"
	"fmt"
	"time"
)

// WorkspaceClient is a narrow interface for the workspace operations we need.
type WorkspaceClient interface {
	ListWorkspaces(ctx context.Context, orgID string) ([]WorkspaceInfo, error)
	DeleteWorkspace(ctx context.Context, workspaceID string) error
	SendWarning(ctx context.Context, workspaceID string, msg string) error
}

// WorkspaceInfo holds the fields required by the dormancy controller.
type WorkspaceInfo struct {
	ID         string
	OwnerID    string
	LastUsedAt time.Time
	DeletedAt  *time.Time
}

// DormancyController checks workspaces against the policy and:
//   - emits warnings at WarnAt intervals before the auto-delete threshold
//   - auto-deletes after DormancyThreshold + GracePeriod
//   - never takes action if RequireInitialReconcile is true and no reconcile has completed
type DormancyController struct {
	client        WorkspaceClient
	policy        GovernancePolicy
	hasReconciled bool
	clock         func() time.Time
}

// NewDormancyController returns a DormancyController using the given client and policy.
func NewDormancyController(client WorkspaceClient, policy GovernancePolicy) *DormancyController {
	return &DormancyController{
		client: client,
		policy: policy,
		clock:  time.Now,
	}
}

// SetClock replaces the time source. Intended for use in tests.
func (c *DormancyController) SetClock(fn func() time.Time) {
	c.clock = fn
}

// Reconcile evaluates all workspaces and applies the dormancy policy.
// Safe to call repeatedly; idempotent within a reconcile interval.
func (c *DormancyController) Reconcile(ctx context.Context) error {
	if c.policy.RequireInitialReconcile && !c.hasReconciled {
		// Safety guard: refuse destructive action until the first full reconcile completes.
		// Mark reconciled so subsequent calls proceed normally.
		c.hasReconciled = true
		return nil
	}

	if !c.policy.IsDormancyEnabled() {
		c.hasReconciled = true
		return nil
	}

	workspaces, err := c.client.ListWorkspaces(ctx, c.policy.OrgID)
	if err != nil {
		return fmt.Errorf("governance: list workspaces: %w", err)
	}

	now := c.clock()
	deleteAfter := c.policy.DormancyThreshold + c.policy.GracePeriod

	for _, ws := range workspaces {
		if ws.DeletedAt != nil {
			continue
		}

		idle := now.Sub(ws.LastUsedAt)

		if idle >= deleteAfter {
			if err := c.client.DeleteWorkspace(ctx, ws.ID); err != nil {
				return fmt.Errorf("governance: delete workspace %s: %w", ws.ID, err)
			}
			continue
		}

		// Emit warnings for each configured threshold that has been crossed.
		for _, warnBefore := range c.policy.WarnAt {
			warnThreshold := c.policy.DormancyThreshold - warnBefore
			if idle >= warnThreshold && idle < warnThreshold+warnBefore {
				msg := fmt.Sprintf(
					"Your workspace has been idle for %s and will be deleted in %s unless used.",
					idle.Round(time.Hour),
					(deleteAfter - idle).Round(time.Hour),
				)
				// Warning delivery failures are non-fatal.
				_ = c.client.SendWarning(ctx, ws.ID, msg)
			}
		}
	}

	c.hasReconciled = true
	return nil
}
