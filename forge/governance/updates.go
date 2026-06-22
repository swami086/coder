package governance

import (
	"context"
	"fmt"
	"time"
)

// TemplateUpdateInfo describes a workspace's update status.
type TemplateUpdateInfo struct {
	WorkspaceID      string
	WorkspaceName    string
	OwnerID          string
	CurrentVersionID string
	LatestVersionID  string
	UpdatedAt        time.Time // when the template was last updated to the latest version
}

// UpdateClient provides workspace and template information needed by
// the update enforcement controller.
type UpdateClient interface {
	// ListOutdatedWorkspaces returns workspaces running a non-latest template version.
	ListOutdatedWorkspaces(ctx context.Context, orgID string) ([]TemplateUpdateInfo, error)
	// StartWorkspaceBuild triggers a rebuild of the workspace to the latest template version.
	StartWorkspaceBuild(ctx context.Context, workspaceID string) error
	// SendUpdateWarning notifies the workspace owner that a forced update is imminent.
	SendUpdateWarning(ctx context.Context, workspaceID string, msg string) error
}

// UpdateController enforces that workspaces run the latest template version.
// After TemplateUpdateGrace elapses since the template was updated, workspaces
// still running the old version are force-rebuilt.
type UpdateController struct {
	client              UpdateClient
	policy              GovernancePolicy
	templateUpdateGrace time.Duration
	clock               func() time.Time
	hasReconciled       bool
}

// NewUpdateController constructs an UpdateController.
// templateUpdateGrace is how long to wait before forcing an update after a
// template version change.
func NewUpdateController(client UpdateClient, policy GovernancePolicy, templateUpdateGrace time.Duration) *UpdateController {
	if templateUpdateGrace <= 0 {
		templateUpdateGrace = 24 * time.Hour // default: 1 day grace
	}
	return &UpdateController{
		client:              client,
		policy:              policy,
		templateUpdateGrace: templateUpdateGrace,
		clock:               time.Now,
	}
}

// SetClock replaces the time source. Intended for use in tests.
func (c *UpdateController) SetClock(fn func() time.Time) {
	c.clock = fn
}

// Reconcile checks all outdated workspaces and force-rebuilds those that
// have exceeded the grace period.
//
// Safety guard: if RequireInitialReconcile is set and this is the first call,
// it records the reconcile and returns without acting.
func (c *UpdateController) Reconcile(ctx context.Context) error {
	if c.policy.RequireInitialReconcile && !c.hasReconciled {
		c.hasReconciled = true
		return nil
	}

	outdated, err := c.client.ListOutdatedWorkspaces(ctx, c.policy.OrgID)
	if err != nil {
		return fmt.Errorf("governance: list outdated workspaces: %w", err)
	}

	now := c.clock()

	for _, ws := range outdated {
		timeSinceUpdate := now.Sub(ws.UpdatedAt)

		if timeSinceUpdate < c.templateUpdateGrace {
			// Still within grace period: warn if halfway to the deadline.
			halfGrace := c.templateUpdateGrace / 2
			if timeSinceUpdate >= halfGrace {
				remaining := c.templateUpdateGrace - timeSinceUpdate
				msg := fmt.Sprintf(
					"Your workspace is running an outdated template version and will be automatically updated in %s.",
					remaining.Round(time.Minute),
				)
				// Warning is best-effort; errors are not fatal.
				_ = c.client.SendUpdateWarning(ctx, ws.WorkspaceID, msg)
			}
			continue
		}

		// Grace period exceeded: force rebuild.
		if err := c.client.StartWorkspaceBuild(ctx, ws.WorkspaceID); err != nil {
			return fmt.Errorf("governance: force update workspace %s: %w", ws.WorkspaceID, err)
		}
	}

	c.hasReconciled = true
	return nil
}
