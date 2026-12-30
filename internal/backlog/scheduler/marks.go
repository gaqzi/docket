package scheduler

import (
	"slices"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// marks holds the seq of the last scheduler.started line that named a session,
// by session, and of the last one of a bead, by bead.
type marks struct {
	sessions, beads map[string]int
}

func newMarks() marks { return marks{sessions: map[string]int{}, beads: map[string]int{}} }

// Marks returns what the Runs take of the log for what no state file holds: the
// lines that started runs.
func (rs *Runs) Marks() projection.Projection {
	return projection.Projection{Holds: &rs.marks, Takes: map[string]projection.Plan{
		log.ActionOpened: rs.planOpened, logline.ActionSchedulerStarted: rs.planRunMarked,
	}}
}

// MarkedAfter reports whether a scheduler.started line after seq named the
// session, or took its run out.
func (rs *Runs) MarkedAfter(session string, seq int) bool {
	return rs.marks.sessions[session] > seq || slices.ContainsFunc(rs.kept.TakenOut, func(r run) bool {
		return rs.marks.beads[r.Bead] > seq && slices.Contains(r.Sessions, session)
	})
}

// planOpened takes a log.opened line, which starts a log file.
func (rs *Runs) planOpened(log.Line) (func(), error) {
	return func() { rs.marks = newMarks() }, nil
}

// planRunMarked takes a scheduler.started line, which changes what is shown of
// the session it names and of those of the run it takes out. It marks the bead
// for the latter, as the state files, which hold them, can be ahead of the line.
func (rs *Runs) planRunMarked(l log.Line) (func(), error) {
	var d logline.SchedulerStarted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		rs.marks.beads[d.Bead] = l.Seq
		if d.Session != "" {
			rs.marks.sessions[d.Session] = l.Seq
		}
	}, nil
}
