// Package projection is what makes something a projection of the log: the kinds
// of line it asks for, what a line changes in it, and what its state file holds.
// A Set tells each projection the lines it asked for. The package knows no kind
// of line but the two a log file can start with, log.opened and log.started, and
// nothing that asks for one. A Set also makes and reads the text of its
// projections' state files, and a Saver writes those a line has changed. A
// Folder keeps the state files of a log: in the folder projection beside it, one
// JSON file for each kind of thing still open, and beside each log file kept, in
// a folder of their own, the same files as they stood when it was started. Start
// tells the lines again when docket starts: those after the state files, or all
// of them from the newest log file it can trust.
package projection

import (
	"encoding/json"

	"docket/internal/log"
)

// Plan looks at a line and at what its projection knows, changes nothing, and
// returns the change the line makes, nil for none, or a *log.RefusalError.
type Plan func(log.Line) (change func(), err error)

// Projection takes the lines of some kinds, in log order.
type Projection struct {
	// Name is that of its state file, "" for one whose lines are all in the
	// current log file.
	Name string
	// Format is the format its state file is written in.
	Format int
	// Holds points to what the file holds.
	Holds any
	// Takes holds the plan for each kind the projection asks for. A plan of a
	// projection with a Name reads nothing but the line and what Holds points
	// to, so that the same lines always give the same file.
	Takes map[string]Plan
	// Every takes the kinds not in Takes; nil for most. A kind that only an
	// Every takes is still one nobody takes.
	Every Plan
	// Added says that a docket from before this file left it out.
	Added bool
	// Whole says what is wrong with what was read, to stand after the name of
	// the file; nil when nothing can be.
	Whole func() error
}

// Nothing is the Plan of a line that changes nothing its projection holds. It
// refuses data that is not a JSON object.
func Nothing(l log.Line) (func(), error) {
	var data map[string]any
	if err := json.Unmarshal(l.Data, &data); err != nil {
		return nil, log.Refuse(log.Invalid, "data of %s is not valid: %v", l.Action, err)
	}
	return func() {}, nil
}
