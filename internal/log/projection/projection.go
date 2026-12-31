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
// of them from the newest log file it can trust. Files goes on in a new log file
// once the day is over and no projection needs the current one. A Keeper puts
// these behind the log's Door, for each line written while docket runs.
package projection

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"docket/internal/log"
)

// Plan looks at a line and at what its projection knows, changes nothing, and
// returns the change the line makes, nil for none, or a *log.RefusalError.
type Plan func(log.Line) (change func(), err error)

// File is a state file whose parts several projections hold. Its parts have
// always come equally far: its seq is the highest of theirs, and a line at or
// below it is told to none of them. So, the one exception to "nothing is passed"
// between projections, they may ask each other while a line is being looked at,
// before anything changes, and never in a change: each replay gets the same
// answer. What a plan asks it keeps in a variable for its change.
type File struct {
	Name   string
	Format int
	// Added and Older are as in Projection.
	Added bool
	Older func(state jsontext.Value) (jsontext.Value, error)
	// Empty returns a pointer to a new, empty value of what the file holds.
	Empty func() any
	// Join returns a pointer to such a value made of what the parts hold now.
	Join func() any
	// Deal gives each part its share of what was read.
	Deal func(read any)
	// Whole is as in Projection.
	Whole func() error
}

// Projection takes the lines of some kinds, in log order.
type Projection struct {
	// In is the file the projection holds a part of, nil for none. The parts of
	// one file stand next to each other in the list, at the file's place, and
	// leave Name, Format, Added, Older, Whole and Holds empty. New panics otherwise.
	In *File
	// Name is that of its own state file, "" for a part of a File and for one in
	// no file, whose lines are all in the current log file.
	Name string
	// Format is the format its own state file is written in.
	Format int
	// Holds points to what its own state file holds. One in no file may point it
	// to what it knows, which CheckSame then compares.
	Holds any
	// Takes holds the plan for each kind the projection asks for. A plan of a
	// projection with a state file reads nothing but the line and what that file
	// holds, so that the same lines always give the same file.
	Takes map[string]Plan
	// Every takes the kinds not in Takes; nil for most. A kind that only an
	// Every takes is still one nobody takes.
	Every Plan
	// Open says that the projection still needs the current log file; nil says no.
	Open func() bool
	// Added says that a docket from before its own state file left it out.
	Added bool
	// Older turns the state of its own state file of an older format, which holds
	// no name twice and nothing that is not UTF-8, into one of this format; nil
	// when a state of an older format is already one. An error refuses the file
	// and is not told.
	Older func(state jsontext.Value) (jsontext.Value, error)
	// Whole says what is wrong with what was read from its own state file, to
	// stand after the name of the file; nil when nothing can be.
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
