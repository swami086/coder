package governance_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/coder/coder/v2/forge/governance"
)

func fixedClock(hour int) func() time.Time {
	return func() time.Time {
		return time.Date(2026, 6, 21, hour, 0, 0, 0, time.UTC)
	}
}

func TestAutostopController_OutsideQuietHours_ShouldStop(t *testing.T) {
	t.Parallel()

	// Quiet hours 22:00-06:00 UTC. Current time: 14:00 (outside quiet hours).
	ctrl := governance.NewAutostopController(governance.GovernancePolicy{
		AutostopRequirement: true,
		QuietHoursStart:     22,
		QuietHoursEnd:       6,
	})
	ctrl.SetClock(fixedClock(14))

	assert.True(t, ctrl.ShouldStop(), "outside quiet hours: ShouldStop must return true")
}

func TestAutostopController_InsideQuietHours_NoStop(t *testing.T) {
	t.Parallel()

	// Quiet hours 22:00-06:00 UTC. Current time: 02:00 (inside quiet hours).
	ctrl := governance.NewAutostopController(governance.GovernancePolicy{
		AutostopRequirement: true,
		QuietHoursStart:     22,
		QuietHoursEnd:       6,
	})
	ctrl.SetClock(fixedClock(2))

	assert.False(t, ctrl.ShouldStop(), "inside quiet hours: ShouldStop must return false")
}

func TestAutostopController_StartOfQuietHours_NoStop(t *testing.T) {
	t.Parallel()

	// Current time: exactly 22:00 (start of quiet hours, inside window).
	ctrl := governance.NewAutostopController(governance.GovernancePolicy{
		AutostopRequirement: true,
		QuietHoursStart:     22,
		QuietHoursEnd:       6,
	})
	ctrl.SetClock(fixedClock(22))

	assert.False(t, ctrl.ShouldStop(), "at quiet-hours start: ShouldStop must return false")
}

func TestAutostopController_Disabled_NeverStops(t *testing.T) {
	t.Parallel()

	ctrl := governance.NewAutostopController(governance.GovernancePolicy{
		AutostopRequirement: false,
	})
	ctrl.SetClock(fixedClock(14))

	assert.False(t, ctrl.ShouldStop(), "autostop disabled: ShouldStop must always return false")
}

func TestAutostopController_NonMidnightSpanning_SameDay(t *testing.T) {
	t.Parallel()

	// Quiet hours 9-17 UTC (business hours, non-midnight-spanning).
	ctrl := governance.NewAutostopController(governance.GovernancePolicy{
		AutostopRequirement: true,
		QuietHoursStart:     9,
		QuietHoursEnd:       17,
	})

	ctrl.SetClock(fixedClock(10))
	assert.False(t, ctrl.ShouldStop(), "10:00 inside 9-17 window: must not stop")

	ctrl.SetClock(fixedClock(18))
	assert.True(t, ctrl.ShouldStop(), "18:00 outside 9-17 window: must stop")
}
