package log

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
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

// Next is a file that can follow the current one: its one line, and the name the
// current one is closed under.
type Next struct {
	Line   Line
	closed string
	// text is the line as the new file holds it.
	text []byte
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

// Next returns the file that holds a log.opened line, dated at and with the seq
// after the last, and that closes the current one as closed. It writes nothing.
func (l *Log) Next(at time.Time, closed string) (Next, error) {
	line, text, err := encodeLine(1, l.nextSeq(), at, Entry{Action: ActionOpened, Data: struct{}{}})
	if err != nil {
		return Next{}, fmt.Errorf("cannot build the new log: %w", err)
	}
	return Next{Line: line, closed: closed, text: text}, nil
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
	if err := replace(l.path, fresh, filepath.Join(filepath.Dir(l.path), next.closed)); err != nil {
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
		file: file, path: l.path, now: l.now, turn: l.turn, dropped: l.dropped,
		size: int64(len(next.text)), lines: []Line{next.Line},
		unsyncedFolder: true,
	}
}
