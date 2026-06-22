// Package governance implements the Forge Resource Governance controller.
package governance

import "time"

// GovernancePolicy defines workspace lifecycle rules for one organization.
type GovernancePolicy struct {
	OrgID string

	// Dormancy settings (S6-1)
	DormancyThreshold time.Duration   // e.g. 30 * 24 * time.Hour
	WarnAt            []time.Duration // e.g. [7d, 2d, 1d]
	GracePeriod       time.Duration   // after dormancy threshold
	RetentionWindow   time.Duration   // restore window after delete

	// Autostop requirement (S6-2)
	AutostopRequirement bool
	QuietHoursStart     int // hour 0-23 UTC
	QuietHoursEnd       int // hour 0-23 UTC

	// Quota (S6-3)
	MaxWorkspacesPerUser int
	MaxCPUCredits        int64

	// Safety guard (S6-6)
	// When true, the controller refuses to take destructive actions
	// until it has completed at least one full healthy reconcile.
	RequireInitialReconcile bool
}

// IsDormancyEnabled reports whether dormancy enforcement is configured.
// A zero DormancyThreshold means dormancy is disabled.
func (p GovernancePolicy) IsDormancyEnabled() bool {
	return p.DormancyThreshold > 0
}

// IsQuotaEnabled reports whether workspace quota enforcement is configured.
// A zero MaxWorkspacesPerUser means unlimited (disabled).
func (p GovernancePolicy) IsQuotaEnabled() bool {
	return p.MaxWorkspacesPerUser > 0
}
