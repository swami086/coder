package governance

import (
	"context"
	"fmt"
	"time"
)

// BuildInfo describes a workspace build.
type BuildInfo struct {
	ID          string
	WorkspaceID string
	Status      string // "succeeded", "failed", "canceled"
	FinishedAt  *time.Time
}

// BuildClient provides workspace build operations for the cleanup controller.
type BuildClient interface {
	// ListFailedBuilds returns builds with Status=="failed" that finished before cutoff.
	ListFailedBuilds(ctx context.Context, orgID string, finishedBefore time.Time) ([]BuildInfo, error)
	// DeleteBuild deletes a build and its artifacts.
	DeleteBuild(ctx context.Context, buildID string) error
}

// FailedBuildCleanupPolicy configures the cleanup window and safety guard.
type FailedBuildCleanupPolicy struct {
	OrgID                   string
	FailedBuildRetention    time.Duration // delete failed builds older than this (default 7 days)
	RequireInitialReconcile bool
}

// CleanupController deletes failed workspace builds after the configured retention window.
type CleanupController struct {
	client        BuildClient
	policy        FailedBuildCleanupPolicy
	hasReconciled bool
	clock         func() time.Time
}

// NewCleanupController constructs a CleanupController.
func NewCleanupController(client BuildClient, policy FailedBuildCleanupPolicy) *CleanupController {
	if policy.FailedBuildRetention <= 0 {
		policy.FailedBuildRetention = 7 * 24 * time.Hour
	}
	return &CleanupController{
		client: client,
		policy: policy,
		clock:  time.Now,
	}
}

// SetClock replaces the time source. For testing.
func (c *CleanupController) SetClock(fn func() time.Time) {
	c.clock = fn
}

// Reconcile deletes failed builds older than FailedBuildRetention.
// Safety guard: if RequireInitialReconcile is true and this is the first call,
// it records the reconcile and returns without acting.
func (c *CleanupController) Reconcile(ctx context.Context) error {
	if c.policy.RequireInitialReconcile && !c.hasReconciled {
		c.hasReconciled = true
		return nil
	}

	cutoff := c.clock().Add(-c.policy.FailedBuildRetention)
	builds, err := c.client.ListFailedBuilds(ctx, c.policy.OrgID, cutoff)
	if err != nil {
		return fmt.Errorf("governance cleanup: list failed builds: %w", err)
	}

	for _, b := range builds {
		if err := c.client.DeleteBuild(ctx, b.ID); err != nil {
			return fmt.Errorf("governance cleanup: delete build %s: %w", b.ID, err)
		}
	}

	c.hasReconciled = true
	return nil
}
