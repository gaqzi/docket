package log

import "fmt"

// Told is asked before a line is written and told after.
type Told interface {
	// Check returns the refusal of the line, changing nothing. The line has no
	// Seq and no At yet.
	Check(line Line) error
	// Apply takes the line, which is on disk.
	Apply(line Line) error
	// Written is called once the line is told: files are saved, a new log file
	// may start. It cannot fail the line. It may write lines of its own through
	// the same Door.
	Written(line Line)
}

// appender is what a Door asks of the log; *Log is one.
type appender interface {
	Append(session, action string, data any) (Line, error)
}

// Door is the one way to write a line, so that no writer can leave out asking,
// telling or saving. It is not safe for concurrent use.
type Door struct {
	log  appender
	told Told
}

// NewDoor returns a Door that writes to log, and asks and tells told.
func NewDoor(log appender, told Told) *Door {
	return &Door{log: log, told: told}
}

// Write asks whether the line can be written, writes it and only then tells it.
// It returns the line as Append did, or the first failure: data that does not
// encode, the refusal of Check, the error of gate, a *WriteError when nothing
// was written, or that of Apply, for a line that is written but not told. gate
// has the last word on a line that Check takes; nil lets every one through.
func (d *Door) Write(session, kind string, data any, gate func() error) (Line, error) {
	raw, err := encodeData(kind, data)
	if err != nil {
		return Line{}, err
	}
	if err := d.told.Check(Line{Session: session, Action: kind, Data: raw}); err != nil {
		return Line{}, err
	}
	if gate != nil {
		if err := gate(); err != nil {
			return Line{}, err
		}
	}
	line, err := d.log.Append(session, kind, data)
	if err != nil {
		return Line{}, &WriteError{err: err}
	}
	if err := d.told.Apply(line); err != nil {
		return Line{}, fmt.Errorf("cannot apply logged line %d: %w", line.Seq, err)
	}
	d.told.Written(line)
	return line, nil
}

// WriteError marks a failed write of the log.
type WriteError struct{ err error }

func (e *WriteError) Error() string { return "cannot write the log: " + e.err.Error() }

func (e *WriteError) Unwrap() error { return e.err }
