package scheduler

import (
	"slices"
	"time"
)

// NudgeText is what docket types into the tab of a stuck run.
const NudgeText = "continue"

// Flags returns, by bead, since when the flag of each stuck run that is to be
// flagged at now stands.
func Flags(stuck []StuckRun, now time.Time) map[string]time.Time {
	flags := map[string]time.Time{}
	for _, r := range stuck {
		if at, due := r.FlagDue(now); due {
			flags[r.Bead] = at
		}
	}
	return flags
}

// Shown returns runs, each with its flag of raised, by bead, while what raised
// it still holds, as stuck tells. It writes the flags into runs.
func Shown(runs []Run, raised map[string]time.Time, stuck []StuckRun) []Run {
	for _, idle := range stuck {
		since, flagged := raised[idle.Bead]
		// Whether the flag is due was settled when it was raised; only its
		// instant tells whether it is still of this stuck run.
		at, _ := idle.FlagDue(since)
		if !flagged || !at.Equal(since) {
			continue
		}
		if i := slices.IndexFunc(runs, func(r Run) bool { return r.Bead == idle.Bead }); i >= 0 {
			runs[i].Flag = &RunFlag{Kind: "idle after nudge", At: since}
		}
	}
	return runs
}
