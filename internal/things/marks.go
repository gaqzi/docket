package things

import "docket/internal/log"

// marks is what is kept of the lines of the current log file themselves. No state
// file holds it: its projection Holds it, for CheckSame to compare.
type marks struct {
	// lineIDs holds the LineID of each line applied, by seq.
	lineIDs map[int]string
}

func newMarks() marks { return marks{lineIDs: map[int]string{}} }

// planOpened takes a log.opened line, which starts a log file.
func (m *marks) planOpened(log.Line) (func(), error) {
	return func() { *m = newMarks() }, nil
}
