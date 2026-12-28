package board

import "time"

// toSecond is the instant in UTC, to the second.
func toSecond(at time.Time) time.Time { return at.UTC().Truncate(time.Second) }

// MaxRuns is how many runs the scheduler has unfinished at once on a machine
// with the CPUs: half of them, rounded down, and at least one.
func MaxRuns(cpus int) int {
	return max(cpus/2, 1)
}

// IdleWait is how long a run sits idle before it is nudged, and, after its
// nudge, before it is flagged.
const IdleWait = 20 * time.Minute

// LiveUnit is what the live scan says of the unit of a run: whether it has a
// record of it, and what a blocked one waits on.
type LiveUnit struct {
	Found     bool
	WaitingOn string
}

// IdleRun is a run that sits idle with nothing on the docket and no dispatcher
// working. Session, Token and Window are those of its last tab, Since is when
// the session went idle and Nudged when docket nudged the run, zero before
// that. Block is the block that holds a pasted and unsubmitted nudge, "" when
// there is none.
type IdleRun struct {
	Epic, Session, Token, Window string
	Since, Nudged                time.Time
	Block                        string
}

// NudgeDue reports whether the run is to be nudged at now: it has not been, and
// it has been idle for IdleWait.
func (r IdleRun) NudgeDue(now time.Time) bool {
	return r.Nudged.IsZero() && now.Sub(r.Since) >= IdleWait
}

// FlagDue reports whether the run is to be flagged at now, IdleWait after the
// later of its nudge and its going idle. That later instant is returned, in UTC
// and to the second, also while the flag is not yet due. A run not nudged gives
// the zero time and false.
func (r IdleRun) FlagDue(now time.Time) (time.Time, bool) {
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

// IdleRuns returns the runs that are idle-stuck, in the order they started. unit
// is asked what the live scan says of the unit of a run.
func (s *State) IdleRuns(unit func(project, epic string) LiveUnit) []IdleRun {
	var idle []IdleRun
	for _, r := range s.Scheduler.NotOver() {
		session := s.Session.LinkedFrom(r.Token)
		_, waits := s.Prompts.NextBatch(session)
		since := s.Session.IdleWithNothingDue(session, waits, s.Thread.HasOutstanding, s.hidesIdle)
		awaits := func(live LiveUnit) bool { return r.AwaitsNobody(live.Found, live.WaitingOn) }
		if since.IsZero() || !awaits(unit(r.Project, r.Epic)) {
			continue
		}
		idle = append(idle, IdleRun{Epic: r.Epic, Session: session, Token: r.Token, Window: r.Window,
			Since: since, Nudged: r.Nudged, Block: r.Block})
	}
	return idle
}
