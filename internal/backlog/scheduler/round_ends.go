// The end of the runs that failed or lost their tab.

package scheduler

import (
	"context"
	"fmt"
	"slices"

	"docket/internal/logline"
)

// endRuns logs the end of each unfinished run that has failed or whose tab Rex no
// longer lists. It asks Rex only while a run is unfinished. It ends none when Rex
// cannot list its tabs, and fails with the error of RefuseStep once the server
// is stopping.
func (rd *Round) endRuns(ctx context.Context) error {
	// Held so that no tab of a successor is logged between the listing and the
	// decision.
	rd.StartLock.Lock()
	defer rd.StartLock.Unlock()
	if !rd.hasUnfinishedRun() {
		return nil
	}
	ctx, cancel := rd.Limited(ctx, "a check of the tabs of runs")
	defer cancel()
	if err := rd.RefuseStep(); err != nil {
		return err
	}
	tabs, err := rd.Tabs(ctx)
	// Without the session there is none of its tabs.
	if err != nil && !rd.NoSession(err) {
		return err
	}
	rd.Look(func(held Held) { err = logEndedRuns(held, tabs) })
	return err
}

// hasUnfinishedRun is Runs.HasUnfinished. It takes a look.
func (rd *Round) hasUnfinishedRun() (unfinished bool) {
	rd.Look(func(held Held) { unfinished = held.Runs.HasUnfinished() })
	return unfinished
}

// logEndedRuns logs the end of each unfinished run that has ended, given the
// tabs Rex lists. The caller is in a look, which gave it held, and is between
// Limited and the call of its func.
func logEndedRuns(held Held, tabs []string) error {
	for _, r := range held.Runs.Unfinished() {
		open := func(tab string) bool { return slices.Contains(tabs, tab) }
		why, ended := Ended(r, open)
		if !ended {
			continue
		}
		if err := held.RecordBegun(Session, logline.ActionSchedulerEnded, logline.SchedulerEnded{Bead: r.Bead, Why: why}); err != nil {
			return fmt.Errorf("log the end of the run of %s: %w", r.Bead, err)
		}
	}
	return nil
}
