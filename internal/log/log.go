// Package log is the docket's session log: one JSON line per action. A file that
// follows a closed one starts with a log.opened line, or, from before the state
// files, with a log.started line, which names the rows of closed files that are
// state too. A line once written is never changed; the one exception is a last
// line cut off while it was written, which Mend and Append drop. A Log is what
// has been written, and is read without more. A new line goes through a Door,
// which asks before it writes and tells after.
package log

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"docket/internal/clock"
	"docket/internal/logjson"
)

// Line is one action in the log. Seq is one past that of the line before it,
// across closed files too, and starts at 1; At is UTC, Session is the Claude
// session id for a session's action and the page id for the owner's.
type Line struct {
	Seq     int            `json:"seq"`
	At      time.Time      `json:"at"`
	Session string         `json:"session"`
	Action  string         `json:"action"`
	Data    jsontext.Value `json:"data"`
}

// ReadLine returns the line stored as text, which may end in its newline. Every
// line docket stores on its own is read here. One kept inside a state file is
// decoded with that file, by Line's fields alone. The error is the decoder's,
// which may quote the text.
func ReadLine(text []byte) (Line, error) {
	var line Line
	err := json.Unmarshal(text, &line, logjson.Reading)
	return line, err
}

// Log is an open log file holding every line read from it or appended to it.
// After Start that is the new file, and the lines are the new file's. Before it
// removes or ends anything in the file it checks that the file still ends as it
// expects, without locking it. It is not safe for concurrent use.
type Log struct {
	file File
	// path is where Open found the file, "" for a Log made by New.
	path string
	// unsyncedFolder tells that Start has renamed a file over path and the folder
	// has not been synced since.
	unsyncedFolder bool
	now            func() time.Time
	// size is the length of the file up to the end of its last whole line.
	size  int64
	lines []Line
	// started is the data of the file's log.started line, and apply and repeats
	// the rows it names; zero without such a line.
	started        Started
	apply, repeats []Row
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
// line, as New does, without changing what the file holds. It also reads the
// rows a log.started line names, from the folder of path, for Named. dropped is
// as for New. It fails naming the line number of a line it cannot read, and the
// file and seq of a named row it cannot read. The caller owes no cleanup beyond
// exiting.
func Open(path string, dropped func(line, size int)) (*Log, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the log %s: %w", path, err)
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read the log %s: %w", path, err)
	}
	return read(path, file, raw, dropped)
}

// read returns the Log of the file at path, which holds raw, with the rows its
// first line names.
func read(path string, file File, raw []byte, dropped func(line, size int)) (*Log, error) {
	l, err := New(file, raw, clock.System{}.Now, dropped)
	if err != nil {
		return nil, err
	}
	l.path = path
	folder := filepath.Dir(path)
	if l.apply, err = readRows(folder, l.started.Apply); err != nil {
		return nil, err
	}
	if l.repeats, err = readRows(folder, l.started.Repeats); err != nil {
		return nil, err
	}
	return l, nil
}

// New returns a Log that appends to file and holds the lines of raw, the bytes
// already read from it. now gives the current time, which dates each appended
// line. A last line that has no newline and is not JSON was cut off while it
// was written, and is not among the lines. New leaves the file untouched; see
// Mend. dropped must not be nil: the Log calls it as soon as it has removed
// such a line from the file, with the line's number and its size in bytes. The
// first line's seq is 1, or for a log.started line one past the seq it follows,
// or for a log.opened line any, and only the first line may be one of these. New
// reads no other file. It fails naming the line number, its place in the file,
// of a line it cannot read.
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
		line, err := ReadLine(text)
		if err != nil {
			return nil, fmt.Errorf("cannot read log line %d: %w", i+1, err)
		}
		if err := l.checkNext(line); err != nil {
			return nil, fmt.Errorf("cannot read log line %d: %w", i+1, err)
		}
		l.lines = append(l.lines, line)
	}
	return l, nil
}

// checkNext fails unless line can follow the lines held. For a first line it
// also keeps the data of a log.started line.
func (l *Log) checkNext(line Line) error {
	if len(l.lines) == 0 {
		started, err := readStarted(line)
		l.started = started
		return err
	}
	if line.Action == ActionStarted || line.Action == ActionOpened {
		return fmt.Errorf("%s is not the first line", line.Action)
	}
	if want := l.nextSeq(); line.Seq != want {
		return fmt.Errorf("seq is %d, want %d", line.Seq, want)
	}
	return nil
}

// nextSeq is the seq of the line after those held.
func (l *Log) nextSeq() int {
	if len(l.lines) == 0 {
		return 1
	}
	return l.lines[len(l.lines)-1].Seq + 1
}

// unfinishedEnd tells how a last line without a newline ends raw: cutOff is its
// length when it is not JSON, and unterminated is true when it is.
func unfinishedEnd(raw []byte) (cutOff int, unterminated bool) {
	last := raw[bytes.LastIndexByte(raw, '\n')+1:]
	if len(last) == 0 {
		return 0, false
	}
	if jsontext.Value(last).IsValid(logjson.Reading) {
		return 0, true
	}
	return len(last), false
}

// Mend makes the file end with a whole line: it drops a cut-off last line, or
// adds the newline a whole last line lacks, and syncs the file. As soon as it
// has dropped a line it calls the function given to New, once. On a file that
// needs neither it does nothing. The first Mend after Start syncs the folder
// before anything else, and fails while it cannot. It fails, leaving the file as
// it was, when the file no longer ends as it was read ("the log changed") or its
// end cannot be read. It returns the error of a truncate, write or sync that
// failed. It can be called again after a failure.
func (l *Log) Mend() error {
	if l.unsyncedFolder {
		if err := syncFolder(filepath.Dir(l.path)); err != nil {
			return fmt.Errorf("cannot keep the new log %s: %w", l.path, err)
		}
		l.unsyncedFolder = false
	}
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
// cannot be read; a mend that succeeded stays. The line's seq is one past the
// last line's; errors name the line by its place in the file.
func (l *Log) Append(session, action string, data any) (Line, error) {
	if err := l.Mend(); err != nil {
		return Line{}, err
	}
	number := len(l.lines) + 1
	line, text, err := encodeLine(number, l.nextSeq(), l.now(), Entry{Session: session, Action: action, Data: data})
	if err != nil {
		return Line{}, err
	}
	if _, err := l.file.Write(text); err != nil {
		return Line{}, l.rollback(fmt.Errorf("cannot write log line %d: %w", number, err), text)
	}
	if err := l.file.Sync(); err != nil {
		return Line{}, l.rollback(fmt.Errorf("cannot sync log line %d: %w", number, err), text)
	}
	l.size += int64(len(text))
	l.lines = append(l.lines, line)
	return line, nil
}

// encodeLine returns the line of the entry, and its text in the file with the
// newline. number is its place in the file, which errors name.
func encodeLine(number, seq int, at time.Time, e Entry) (Line, []byte, error) {
	raw, err := encodeData(e.Action, e.Data)
	if err != nil {
		return Line{}, nil, err
	}
	line := Line{Seq: seq, At: at.UTC(), Session: e.Session, Action: e.Action, Data: raw}
	text, err := json.Marshal(line, logjson.Writing)
	if err != nil {
		return Line{}, nil, fmt.Errorf("cannot encode log line %d: %w", number, err)
	}
	return line, append(text, '\n'), nil
}

// encodeData returns the data of a line of the action as it goes in the file.
func encodeData(action string, data any) (jsontext.Value, error) {
	raw, err := json.Marshal(data, logjson.Writing)
	if err != nil {
		return nil, fmt.Errorf("cannot encode %s data: %w", action, err)
	}
	return raw, nil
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
