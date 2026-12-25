// Package log is the docket's session log: one JSON line per action, and the
// server's only state. A line once written is never changed; the one exception
// is a last line cut off while it was written, which Mend and Append drop.
package log

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"docket/internal/clock"
)

// Line is one action in the log. Seq counts from 1 across the file, At is UTC,
// Session is the Claude session id for a session's action and the page id for
// the owner's.
type Line struct {
	Seq     int             `json:"seq"`
	At      time.Time       `json:"at"`
	Session string          `json:"session"`
	Action  string          `json:"action"`
	Data    json.RawMessage `json:"data"`
}

// Log is an open log file holding every line read from it or appended to it.
// Before it removes or ends anything in the file it checks that the file still
// ends as it expects, without locking it. It is not safe for concurrent use.
type Log struct {
	file File
	now  func() time.Time
	// size is the length of the file up to the end of its last whole line.
	size  int64
	lines []Line
	// cutOff is the cut-off line the file still holds after size.
	cutOff []byte
	// unterminated tells that the last whole line still lacks its newline.
	unterminated bool
	// dropped is told of each cut-off line the Log drops.
	dropped func(line, size int)
}

// File is the file a Log appends to, which must write at its end whatever was
// read or truncated before; *os.File opened with os.O_APPEND satisfies it.
type File interface {
	io.Writer
	io.ReaderAt
	Sync() error
	Truncate(size int64) error
}

// Open opens the log file at path, creating it when missing, and reads every
// line, as New does, without changing what the file holds. dropped is as for
// New. It fails naming the line number of a line it cannot read. The caller
// owes no cleanup beyond exiting.
func Open(path string, dropped func(line, size int)) (*Log, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the log %s: %w", path, err)
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read the log %s: %w", path, err)
	}
	return New(file, raw, clock.System{}.Now, dropped)
}

// New returns a Log that appends to file and holds the lines of raw, the bytes
// already read from it. now gives the current time, which dates each appended
// line. A last line that has no newline and is not JSON was cut off while it
// was written, and is not among the lines. New leaves the file untouched; see
// Mend. dropped must not be nil: the Log calls it as soon as it has removed
// such a line from the file, with the line's number and its size in bytes. It
// fails naming the line number of a line it cannot read.
func New(file File, raw []byte, now func() time.Time, dropped func(line, size int)) (*Log, error) {
	cutOff, unterminated := unfinishedEnd(raw)
	whole := raw[:len(raw)-cutOff]
	l := &Log{
		file: file, now: now, size: int64(len(whole)),
		cutOff: bytes.Clone(raw[len(whole):]), unterminated: unterminated,
		dropped: dropped,
	}
	if len(whole) == 0 {
		return l, nil
	}
	for i, text := range bytes.Split(bytes.TrimSuffix(whole, []byte("\n")), []byte("\n")) {
		var line Line
		if err := json.Unmarshal(text, &line); err != nil {
			return nil, fmt.Errorf("cannot read log line %d: %w", i+1, err)
		}
		if line.Seq != i+1 {
			return nil, fmt.Errorf("cannot read log line %d: seq is %d, want %d", i+1, line.Seq, i+1)
		}
		l.lines = append(l.lines, line)
	}
	return l, nil
}

// unfinishedEnd tells how a last line without a newline ends raw: cutOff is its
// length when it is not JSON, and unterminated is true when it is.
func unfinishedEnd(raw []byte) (cutOff int, unterminated bool) {
	last := raw[bytes.LastIndexByte(raw, '\n')+1:]
	if len(last) == 0 {
		return 0, false
	}
	if json.Valid(last) {
		return 0, true
	}
	return len(last), false
}

// Mend makes the file end with a whole line: it drops a cut-off last line, or
// adds the newline a whole last line lacks, and syncs the file. As soon as it
// has dropped a line it calls the function given to New, once. On a file that
// needs neither it does nothing. It fails, leaving the file as it was, when
// the file no longer ends as it was read ("the log changed") or its end cannot
// be read. It returns the error of a truncate, write or sync that failed. It
// can be called again after a failure.
func (l *Log) Mend() error {
	if len(l.cutOff) > 0 {
		return l.dropCutOffLine()
	}
	if l.unterminated {
		return l.addNewline()
	}
	return nil
}

func (l *Log) dropCutOffLine() error {
	number := len(l.lines) + 1
	if err := l.checkEnd(l.cutOff, len(l.cutOff)); err != nil {
		return fmt.Errorf("cannot drop the cut-off log line %d: %w", number, err)
	}
	if err := l.file.Truncate(l.size); err != nil {
		return fmt.Errorf("cannot drop the cut-off log line %d by truncating the log to %d bytes: %w", number, l.size, err)
	}
	l.dropped(number, len(l.cutOff))
	l.cutOff = nil
	if err := l.file.Sync(); err != nil {
		return fmt.Errorf("cannot sync the log after dropping the cut-off line %d: %w", number, err)
	}
	return nil
}

func (l *Log) addNewline() error {
	number := len(l.lines)
	if err := l.checkEnd(nil, 0); err != nil {
		return fmt.Errorf("cannot end log line %d with a newline: %w", number, err)
	}
	newline := []byte("\n")
	if _, err := l.file.Write(newline); err != nil {
		return l.rollback(fmt.Errorf("cannot end log line %d with a newline: %w", number, err), newline)
	}
	if err := l.file.Sync(); err != nil {
		return l.rollback(fmt.Errorf("cannot sync the newline of log line %d: %w", number, err), newline)
	}
	l.size++
	l.unterminated = false
	return nil
}

// checkEnd fails unless the file still holds its first size bytes, as far as
// its length tells, followed by nothing but the start of tail, at least least
// bytes of it.
func (l *Log) checkEnd(tail []byte, least int) error {
	// From the last byte before size, to notice a file that became shorter, and
	// one byte past tail, to notice a file that became longer.
	from := max(l.size-1, 0)
	before := int(l.size - from)
	end := make([]byte, before+len(tail)+1)
	n, err := l.file.ReadAt(end, from)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("cannot read the end of the log at byte %d: %w", from, err)
	}
	if n < before+least || !bytes.HasPrefix(tail, end[before:n]) {
		return fmt.Errorf("the log changed: it no longer ends as expected after byte %d", l.size)
	}
	return nil
}

// Lines returns a copy of every line, in order.
func (l *Log) Lines() []Line {
	return append([]Line(nil), l.lines...)
}

// Append writes one line for the action, with data marshalled as JSON, and
// syncs the file before returning the line. It first mends the file as Mend
// does, telling of a line it drops as Mend does, and fails as Mend does. On
// failure nothing is recorded and the file is truncated back to its size before
// the write, unless another writer changed it ("the log changed") or its end
// cannot be read; a mend that succeeded stays.
func (l *Log) Append(session, action string, data any) (Line, error) {
	if err := l.Mend(); err != nil {
		return Line{}, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Line{}, fmt.Errorf("cannot encode %s data: %w", action, err)
	}
	line := Line{Seq: len(l.lines) + 1, At: l.now().UTC(), Session: session, Action: action, Data: raw}
	text, err := json.Marshal(line)
	if err != nil {
		return Line{}, fmt.Errorf("cannot encode log line %d: %w", line.Seq, err)
	}
	text = append(text, '\n')
	if _, err := l.file.Write(text); err != nil {
		return Line{}, l.rollback(fmt.Errorf("cannot write log line %d: %w", line.Seq, err), text)
	}
	if err := l.file.Sync(); err != nil {
		return Line{}, l.rollback(fmt.Errorf("cannot sync log line %d: %w", line.Seq, err), text)
	}
	l.size += int64(len(text))
	l.lines = append(l.lines, line)
	return line, nil
}

// rollback truncates the file to its size before the failed write of written
// and returns cause. It removes nothing when more than the start of written
// follows that size. A failed check or truncate is joined to cause.
func (l *Log) rollback(cause error, written []byte) error {
	if err := l.checkEnd(written, 0); err != nil {
		return errors.Join(cause, fmt.Errorf("cannot roll back the log to %d bytes: %w", l.size, err))
	}
	if err := l.file.Truncate(l.size); err != nil {
		return errors.Join(cause, fmt.Errorf("cannot truncate the log to %d bytes: %w", l.size, err))
	}
	return cause
}
