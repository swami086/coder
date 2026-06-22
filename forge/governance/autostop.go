package governance

import "time"

// AutostopController decides whether a workspace should be stopped based on
// the autostop-requirement policy and the current time.
//
// When autostop-requirement is enabled and the current time is outside the
// configured quiet-hours window, the controller returns true from ShouldStop,
// indicating the workspace must be stopped regardless of idle connections.
type AutostopController struct {
	policy GovernancePolicy
	clock  func() time.Time
}

// NewAutostopController creates an AutostopController using the given policy.
func NewAutostopController(policy GovernancePolicy) *AutostopController {
	return &AutostopController{
		policy: policy,
		clock:  time.Now,
	}
}

// SetClock replaces the time source. Intended for use in tests.
func (a *AutostopController) SetClock(fn func() time.Time) {
	a.clock = fn
}

// ShouldStop returns true when the autostop-requirement is enabled AND the
// current UTC hour is outside the quiet-hours window [QuietHoursStart, QuietHoursEnd).
//
// Quiet hours span midnight when QuietHoursStart > QuietHoursEnd (e.g. 22-6).
func (a *AutostopController) ShouldStop() bool {
	if !a.policy.AutostopRequirement {
		return false
	}
	hour := a.clock().UTC().Hour()
	return !inQuietHours(hour, a.policy.QuietHoursStart, a.policy.QuietHoursEnd)
}

// inQuietHours returns true if hour falls within [start, end), handling the
// midnight-spanning case where start > end.
func inQuietHours(hour, start, end int) bool {
	if start <= end {
		return hour >= start && hour < end
	}
	// Spans midnight: quiet hours are [start, 24) union [0, end).
	return hour >= start || hour < end
}
