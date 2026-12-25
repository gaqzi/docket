package log

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/log/internal/datedname"
)

// DayPassed reports whether now is on a later date than first in zone.
func DayPassed(first, now time.Time, zone *time.Location) bool {
	return now.In(zone).Format(time.DateOnly) > first.In(zone).Format(time.DateOnly)
}

// Entry is a line to be written: Append's arguments.
type Entry struct {
	Session, Action string
	Data            any
}

// Next is a file that can follow the current one: its lines, and the rows its
// first line names, those to apply and those of repeats, each in seq order.
type Next struct {
	Apply, Repeats []Row
	Lines          []Line
	// started is the data of the first line, and text the lines as the new file
	// holds them.
	started Started
	text    []byte
}

// First returns the file's first line, and whether it has one.
func (l *Log) First() (Line, bool) {
	if len(l.lines) == 0 {
		return Line{}, false
	}
	return l.lines[0], true
}

// ClosedName returns the name in the log's folder to close the file under, for
// the date of its first line in zone: the first of datedname's numbers 1, 2,
// ... that no file has, or that the log itself has as a second name, left by a
// crash. It fails for a Log made by New, which has no path, for a file with no
// line, and when the folder cannot be looked at.
func (l *Log) ClosedName(zone *time.Location) (string, error) {
	first, ok := l.First()
	if l.path == "" || !ok {
		return "", fmt.Errorf("cannot name the closed log: path %q, %d lines", l.path, len(l.lines))
	}
	current, err := os.Lstat(l.path)
	if err != nil {
		return "", fmt.Errorf("cannot look at the log %s: %w", l.path, err)
	}
	for number := 1; ; number++ {
		name := datedname.Format(l.path, first.At, zone, number)
		taken, err := os.Lstat(filepath.Join(filepath.Dir(l.path), name))
		if errors.Is(err, fs.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", fmt.Errorf("cannot tell whether %s is taken: %w", name, err)
		}
		if os.SameFile(current, taken) {
			return name, nil
		}
	}
}

// Next returns the file that starts with a log.started line of started and then
// the entries, all dated at and with the seqs that run on. It writes nothing.
// It fails when started names a row that neither the current file, as
// started.Closed, holds nor its own first line names to apply, and when data
// cannot be encoded.
func (l *Log) Next(at time.Time, started Started, entries []Entry) (Next, error) {
	next := Next{started: started}
	var err error
	if next.Apply, err = l.rowsHeld(started.Closed, started.Apply); err != nil {
		return Next{}, fmt.Errorf("cannot name the rows to apply: %w", err)
	}
	if next.Repeats, err = l.rowsHeld(started.Closed, started.Repeats); err != nil {
		return Next{}, fmt.Errorf("cannot name the rows of repeats: %w", err)
	}
	first := Entry{Action: ActionStarted, Data: started}
	for i, entry := range append([]Entry{first}, entries...) {
		line, text, err := encodeLine(i+1, l.nextSeq()+i, at, entry)
		if err != nil {
			return Next{}, fmt.Errorf("cannot build the new log: %w", err)
		}
		next.Lines = append(next.Lines, line)
		next.text = append(next.text, text...)
	}
	return next, nil
}

// rowsHeld returns the rows named, in seq order, from the lines held, which are
// those of the file closed, and from the rows to apply.
func (l *Log) rowsHeld(closed string, named []Rows) ([]Row, error) {
	var rows []Row
	for _, of := range named {
		for _, seq := range of.Seqs {
			row, ok := l.rowHeld(closed, of.File, seq)
			if !ok {
				return nil, fmt.Errorf("the log does not hold seq %d of %q", seq, of.File)
			}
			rows = append(rows, row)
		}
	}
	slices.SortFunc(rows, func(a, b Row) int { return cmp.Compare(a.Seq, b.Seq) })
	return rows, nil
}

// rowHeld returns the row of file with the seq, and whether the Log holds it.
func (l *Log) rowHeld(closed, file string, seq int) (Row, bool) {
	if file == closed {
		place, found := slices.BinarySearchFunc(l.lines, seq, func(line Line, seq int) int { return cmp.Compare(line.Seq, seq) })
		if !found {
			return Row{}, false
		}
		return Row{File: file, Line: l.lines[place]}, true
	}
	place, found := slices.BinarySearchFunc(l.apply, seq, func(r Row, seq int) int { return cmp.Compare(r.Seq, seq) })
	if !found || l.apply[place].File != file {
		return Row{}, false
	}
	return l.apply[place], true
}

// Start closes the current file under the name next was built with and goes on
// in next, which Next of this Log returned with no line appended since. It mends
// the current file first, as Mend does. The folder is synced again, to keep the
// new file under the log's name, by the next Mend or Append.
//
// It fails, with the Log going on in the current file and no line lost, for a
// Log made by New, when another file has the closed name, and when a file or
// the folder cannot be written or synced. The closed name may then be left as a
// second name of the current file.
func (l *Log) Start(next Next) error {
	if l.path == "" {
		return errors.New("cannot start a new log: the log has no path")
	}
	if err := l.Mend(); err != nil {
		return fmt.Errorf("cannot mend the log before closing it: %w", err)
	}
	fresh := l.path + ".new"
	file, err := writeFresh(fresh, next.text)
	if err != nil {
		return fmt.Errorf("cannot write the new log %s: %w", fresh, err)
	}
	if err := replace(l.path, fresh, filepath.Join(filepath.Dir(l.path), next.started.Closed)); err != nil {
		return errors.Join(err, discard(file, fresh))
	}
	l.goOnIn(file, next)
	return nil
}

// writeFresh writes and syncs a file at path that only the owner can read, in
// place of one a crash may have left, and returns it open for appending. On
// failure it leaves no file.
func writeFresh(path string, text []byte) (*os.File, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("cannot remove the file left there: %w", err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot create it: %w", err)
	}
	if _, err := file.Write(text); err != nil {
		return nil, errors.Join(fmt.Errorf("cannot write %d bytes: %w", len(text), err), discard(file, path))
	}
	if err := file.Sync(); err != nil {
		return nil, errors.Join(fmt.Errorf("cannot sync it: %w", err), discard(file, path))
	}
	return file, nil
}

// discard closes and removes a file that is not to be used.
func discard(file io.Closer, path string) error {
	return errors.Join(file.Close(), os.Remove(path))
}

// replace gives the file at path the closed name too, then puts the one at
// fresh in its place, so that there is a whole file at path at every moment.
func replace(path, fresh, closed string) error {
	if err := linkClosed(path, closed); err != nil {
		return fmt.Errorf("cannot close the log as %s: %w", closed, err)
	}
	if err := syncFolder(filepath.Dir(path)); err != nil {
		return fmt.Errorf("cannot keep the closed log %s: %w", closed, err)
	}
	if err := os.Rename(fresh, path); err != nil {
		return fmt.Errorf("cannot put the new log at %s: %w", path, err)
	}
	return nil
}

// linkClosed makes closed a second name of the file at path, which it may be
// already. Unlike a rename it never replaces another file.
func linkClosed(path, closed string) error {
	linkErr := os.Link(path, closed)
	if !errors.Is(linkErr, fs.ErrExist) {
		return linkErr
	}
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	taken, err := os.Lstat(closed)
	if err != nil {
		return err
	}
	if !os.SameFile(current, taken) {
		return linkErr
	}
	return nil
}

// syncFolder makes the names in folder last through a crash.
func syncFolder(folder string) error {
	f, err := os.Open(folder)
	if err != nil {
		return fmt.Errorf("cannot open the folder %s: %w", folder, err)
	}
	if err := cmp.Or(f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("cannot sync the folder %s: %w", folder, err)
	}
	return nil
}

// goOnIn makes the Log hold next, written to file and now at the log's path.
func (l *Log) goOnIn(file File, next Next) {
	// Every line of the old file was synced as it was written, so a failure to
	// close it loses nothing, and the new file is in place already.
	if old, ok := l.file.(io.Closer); ok {
		_ = old.Close()
	}
	*l = Log{
		file: file, path: l.path, now: l.now, dropped: l.dropped,
		size: int64(len(next.text)), lines: slices.Clone(next.Lines),
		started: next.started, apply: slices.Clone(next.Apply), repeats: slices.Clone(next.Repeats),
		unsyncedFolder: true,
	}
}
