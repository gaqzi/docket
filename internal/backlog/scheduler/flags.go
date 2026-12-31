package scheduler

import (
	"slices"
	"time"
)

// NudgeText is what docket types into the tab of a stalled run.
const NudgeText = "continue"

// flagIdle is the kind of the flag of a run still idle after its nudge.
const flagIdle = "idle after nudge"

// Flags returns, by bead, since when the flag of each stalled run that is to be
// flagged at now stands.
func Flags(stalled []StalledRun, now time.Time) map[string]time.Time {
	flags := map[string]time.Time{}
	for _, r := range stalled {
		if at, due := r.FlagDue(now); due {
			flags[r.Bead] = at
		}
	}
	return flags
}

// Shown returns runs, each with its flag of raised, by bead, while what raised
// it still holds, as stalled tells. It writes the flags into runs.
func Shown(runs []Run, raised map[string]time.Time, stalled []StalledRun) []Run {
	for _, idle := range stalled {
		since, flagged := raised[idle.Bead]
		// Whether the flag is due was settled when it was raised; only its
		// instant tells whether it is still of this stalled run.
		at, _ := idle.FlagDue(since)
		if !flagged || !at.Equal(since) {
			continue
		}
		if i := slices.IndexFunc(runs, func(r Run) bool { return r.Bead == idle.Bead }); i >= 0 {
			runs[i].Flag = &RunFlag{Kind: flagIdle, At: since}
		}
	}
	return runs
}
