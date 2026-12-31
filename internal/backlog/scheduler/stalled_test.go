// When a stalled run is nudged and when it is flagged.

package scheduler_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
)

func TestIdleRun_NudgeDue_waits_20_minutes_from_the_idle_state_and_nudges_once(t *testing.T) {
	t.Parallel()
	since := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		nudged time.Time
		now    time.Time
		want   bool
	}{
		{"idle for 19 min 59 s", time.Time{}, time.Date(2020, 1, 1, 10, 19, 59, 0, time.UTC), false},
		{"idle for 20 min", time.Time{}, time.Date(2020, 1, 1, 10, 20, 0, 0, time.UTC), true},
		{"nudged before", since, time.Date(2020, 1, 1, 11, 0, 0, 0, time.UTC), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := scheduler.StalledRun{Since: since, Nudged: tt.nudged}

			got := run.NudgeDue(tt.now)

			require.Equal(t, tt.want, got, "expected NudgeDue at %v", tt.now)
		})
	}
}

// flagAt is when FlagDue says the flag stands from, zero when it is not due.
func flagAt(run scheduler.StalledRun, now time.Time) time.Time {
	at, due := run.FlagDue(now)
	if !due {
		return time.Time{}
	}
	return at
}

func TestIdleRun_FlagDue_waits_20_minutes_from_the_later_of_the_nudge_and_the_idle_state(t *testing.T) {
	t.Parallel()
	ten := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	past := time.Date(2020, 1, 1, 10, 5, 0, 0, time.UTC)
	tests := []struct {
		name          string
		since, nudged time.Time
		now, want     time.Time
	}{
		{"never nudged", ten, time.Time{}, time.Date(2020, 1, 1, 11, 0, 0, 0, time.UTC), time.Time{}},
		{"19 min 59 s after the nudge", ten.Add(-time.Hour), ten, time.Date(2020, 1, 1, 10, 19, 59, 0, time.UTC), time.Time{}},
		{"20 min after the nudge", ten.Add(-time.Hour), ten, time.Date(2020, 1, 1, 10, 20, 0, 0, time.UTC), ten},
		{"19 min 59 s after going idle again", past, ten, time.Date(2020, 1, 1, 10, 24, 59, 0, time.UTC), time.Time{}},
		{"20 min after going idle again", past, ten, time.Date(2020, 1, 1, 10, 25, 0, 0, time.UTC), past},
		{"a time to the second, in UTC", ten.Add(-time.Hour), ten.Add(700 * time.Millisecond).In(time.FixedZone("CET", 3600)), time.Date(2020, 1, 1, 10, 21, 0, 0, time.UTC), ten},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := scheduler.StalledRun{Since: tt.since, Nudged: tt.nudged}

			got := flagAt(run, tt.now)

			require.Equal(t, tt.want, got, "expected this flag at %v", tt.now)
		})
	}
}
