package scheduler

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Marks returns what the Runs take of the log for what no state file holds: the
// line that named each session's run.
func (rs *Runs) Marks() projection.Projection {
	return projection.Projection{Holds: &rs.marks, Takes: map[string]projection.Plan{
		log.ActionOpened: rs.planOpened, logline.ActionSchedulerStarted: rs.planRunMarked,
	}}
}

// MarkedAfter reports whether a scheduler.started line after seq named the
// session.
func (rs *Runs) MarkedAfter(session string, seq int) bool {
	return rs.marks[session] > seq
}

// planOpened takes a log.opened line, which starts a log file.
func (rs *Runs) planOpened(log.Line) (func(), error) {
	return func() { rs.marks = map[string]int{} }, nil
}

// planRunMarked takes a scheduler.started line, which changes what is shown of
// the session it names.
func (rs *Runs) planRunMarked(l log.Line) (func(), error) {
	var d logline.SchedulerStarted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Session == "" {
		return nil, nil
	}
	return func() { rs.marks[d.Session] = l.Seq }, nil
}
