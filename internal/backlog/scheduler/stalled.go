package scheduler

import (
	"time"

	"docket/internal/logline"
)

// IdleWait is how long a run sits idle before it is nudged, and, after its
// nudge, before it is flagged.
const IdleWait = 20 * time.Minute

// LiveUnit is what the live scan says of the unit of a run: whether it has a
// record of it, and what a blocked one waits on.
type LiveUnit struct {
	Found     bool
	WaitingOn string
}

// StalledRun is a run that sits idle with nothing on the docket and no dispatcher
// working. Session and TabLabel are those of its last tab, and Tab is the id Rex
// gave that tab. Since is when the session went idle and Nudged when docket
// nudged the run, zero before that. Block is the block that holds a pasted and
// unsubmitted nudge, "" when there is none.
type StalledRun struct {
	Bead, Session, TabLabel, Tab string
	Since, Nudged                time.Time
	Block                        string
}

// NudgeDue reports whether the run is to be nudged at now: it has not been, and
// it has been idle for IdleWait.
func (r StalledRun) NudgeDue(now time.Time) bool {
	return r.Nudged.IsZero() && now.Sub(r.Since) >= IdleWait
}

// FlagDue reports whether the run is to be flagged at now, IdleWait after the
// later of its nudge and its going idle. That later instant is returned, in UTC
// and to the second, also while the flag is not yet due. A run not nudged gives
// the zero time and false.
func (r StalledRun) FlagDue(now time.Time) (time.Time, bool) {
	if r.Nudged.IsZero() {
		return time.Time{}, false
	}
	at := r.Nudged
	if r.Since.After(at) {
		at = r.Since
	}
	at = toSecond(at)
	return at, now.Sub(at) >= IdleWait
}

// Stalled returns the runs that are stalled, in the order they started. unit is
// asked what the live scan says of the unit of a run that builds its bead.
func (rs *Runs) Stalled(unit func(project, bead string) LiveUnit) []StalledRun {
	var stalled []StalledRun
	for _, r := range rs.kept.Runs {
		if r.over() {
			continue
		}
		tab := r.lastTab()
		session := rs.linkedFrom(tab.TabLabel)
		since := rs.idleSince(session)
		// A run that writes stories has no work record, so no unit is its own.
		if since.IsZero() || r.For != logline.ForStories && !r.awaitsNobody(unit(r.Project, r.Bead)) {
			continue
		}
		stalled = append(stalled, StalledRun{Bead: r.Bead, Session: session, TabLabel: tab.TabLabel, Tab: tab.Tab,
			Since: since, Nudged: r.Nudged, Block: r.Block})
	}
	return stalled
}

// awaitsNobody reports whether the unit of the run shows no work under way and
// nothing that docket or dispatch will take further: it is absent, done with no
// thread posted since, or blocked waiting on the owner.
func (r run) awaitsNobody(live LiveUnit) bool {
	switch {
	case r.Status.State == "failed":
		return false
	case r.Status.Standing == "":
		return !live.Found
	case r.Status.Standing == "done":
		return !r.ThreadSinceDone
	}
	return r.Status.Standing == "blocked" && live.WaitingOn == "human"
}
