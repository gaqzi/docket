package projection

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"docket/internal/log"
)

// Current is the log as a new file starts; *log.Log is one.
type Current interface {
	Source
	// ClosedName returns the name to close the current file under.
	ClosedName(zone *time.Location) (string, error)
	// Next returns the file that can follow the current one, and writes nothing.
	Next(at time.Time, closed string) (log.Next, error)
	// Start closes the current file and goes on in next.
	Start(next log.Next) error
}

// keptFiles is what a new file takes of the state files, beside what a start
// reads and a Saver writes, as a Folder does.
type keptFiles interface {
	fileReader
	// KeepStart keeps the state files as they are for the file whose first line
	// has the seq.
	KeepStart(seq int) error
	// DropStart deletes what KeepStart kept for the seq.
	DropStart(seq int) error
}

// Files are the log and the state files of T.
type Files[T Kept[T]] struct {
	Log   Current
	State keptFiles // nil for a log kept in one file
	Saver *Saver    // made with State
	Zone  *time.Location
	Fresh func() T
}

// Due reports whether a new file is to start: the day of the first line is
// over and nothing is open. Never without state files or without a line.
func (f *Files[T]) Due(kept T, now time.Time) bool {
	if f.State == nil {
		return false
	}
	first, ok := f.Log.First()
	return ok && log.DayPassed(first.At, now, f.Zone) && !kept.Set().Open()
}

// StartNew closes the log's file and goes on in a new one, dated now, and returns
// the things a start on the new file gives. On an error the log goes on in the
// current file, and nothing is left of the state files kept for the new one.
func (f *Files[T]) StartNew(kept T, now time.Time) (T, error) {
	var none T
	closed, err := f.Log.ClosedName(f.Zone)
	if err != nil {
		return none, err
	}
	// Every one, as somebody may have deleted or changed what was written.
	f.Saver.Forget()
	if err := f.Saver.Save(kept.Set()); err != nil {
		return none, err
	}
	next, err := f.Log.Next(now, closed)
	if err != nil {
		return none, err
	}
	restarted, err := f.replaceFile(next)
	if err != nil {
		return none, errors.Join(err, f.State.DropStart(next.Line.Seq))
	}
	return restarted, nil
}

// replaceFile keeps a copy of the state files for next and puts next in the log
// file's place, only once a start on that copy gives what a start on the current
// file gives. It returns what such a start gives.
func (f *Files[T]) replaceFile(next log.Next) (T, error) {
	var none T
	if err := f.State.KeepStart(next.Line.Seq); err != nil {
		return none, err
	}
	restarted, err := f.tryRestart(next.Line)
	if err != nil {
		return none, err
	}
	if err := f.Log.Start(next); err != nil {
		return none, err
	}
	return restarted, nil
}

// tryRestart returns what a start gives on a new file that holds the line opened.
// It fails unless that is what the state files kept from the start of the current
// file and all its lines give.
func (f *Files[T]) tryRestart(opened log.Line) (T, error) {
	var none T
	copied, err := f.State.ReadStart(opened.Seq)
	if err != nil {
		return none, err
	}
	s := starting[T]{log: f.Log, stateFiles: f.State, fresh: f.Fresh}
	restarted, usable, damaged, err := s.load(copied, 0, opened.Seq-1)
	if err != nil {
		return none, err
	}
	if !usable {
		return none, fmt.Errorf("the state files, read back, are not whole: %s", strings.Join(damaged, ", "))
	}
	replayed, err := s.rebuild()
	if err != nil {
		return none, err
	}
	for _, state := range []T{restarted, replayed} {
		if err := state.Apply(opened); err != nil {
			return none, fmt.Errorf("cannot apply line %d of the new file: %w", opened.Seq, err)
		}
	}
	if err := replayed.CheckSame(restarted); err != nil {
		return none, err
	}
	return restarted, nil
}
