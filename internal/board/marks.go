package board

import (
	"docket/internal/log"
	"docket/internal/logline"
)

// marks is what is kept of the lines of the current log file themselves. No state
// file holds it: its projection Holds it, for CheckSame to compare.
type marks struct {
	// lineIDs holds the LineID of each line applied, by seq.
	lineIDs map[int]string
	// runMarks holds, by session, the seq of the scheduler.started line that
	// named it, which changed what is shown of it.
	runMarks map[string]int
}

func newMarks() marks { return marks{lineIDs: map[int]string{}, runMarks: map[string]int{}} }

// planOpened takes a log.opened line, which starts a log file.
func (m *marks) planOpened(log.Line) (func(), error) {
	return func() { *m = newMarks() }, nil
}

// planRunMarked takes a scheduler.started line, which changes what is shown of
// the session it names.
func (m *marks) planRunMarked(l log.Line) (func(), error) {
	var d logline.SchedulerStarted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Session == "" {
		return nil, nil
	}
	return func() { m.runMarks[d.Session] = l.Seq }, nil
}
