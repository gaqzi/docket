// Package log is the docket's session log: one JSON line per action, and the
// server's only state.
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
// It is not safe for concurrent use.
type Log struct {
	file  File
	now   func() time.Time
	size  int64
	lines []Line
}

// File is the file a Log appends to; *os.File satisfies it.
type File interface {
	io.Writer
	Sync() error
	Truncate(size int64) error
}

// Open opens the log file at path, creating it when missing, and reads every
// line. It fails naming the line number of a line it cannot read. The caller
// owes no cleanup beyond exiting.
func Open(path string) (*Log, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the log %s: %w", path, err)
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("cannot read the log %s: %w", path, err)
	}
	return New(file, raw, clock.System{}.Now)
}

// New returns a Log that appends to file and holds the lines of raw, the bytes
// already read from it. now gives the current time, which dates each appended
// line. It fails naming the line number of a line it cannot read.
func New(file File, raw []byte, now func() time.Time) (*Log, error) {
	l := &Log{file: file, now: now, size: int64(len(raw))}
	if len(raw) == 0 {
		return l, nil
	}
	for i, text := range bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) {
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

// Lines returns a copy of every line, in order.
func (l *Log) Lines() []Line {
	return append([]Line(nil), l.lines...)
}

// Append writes one line for the action, with data marshalled as JSON, and
// syncs the file before returning the line. On failure nothing is recorded and
// the file is truncated back to its size before the call.
func (l *Log) Append(session, action string, data any) (Line, error) {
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
		return Line{}, l.rollback(fmt.Errorf("cannot write log line %d: %w", line.Seq, err))
	}
	if err := l.file.Sync(); err != nil {
		return Line{}, l.rollback(fmt.Errorf("cannot sync log line %d: %w", line.Seq, err))
	}
	l.size += int64(len(text))
	l.lines = append(l.lines, line)
	return line, nil
}

// rollback truncates the file to its size before the failed append and returns
// cause, joined with the truncate error when that fails too.
func (l *Log) rollback(cause error) error {
	if err := l.file.Truncate(l.size); err != nil {
		return errors.Join(cause, fmt.Errorf("cannot truncate the log to %d bytes: %w", l.size, err))
	}
	return cause
}
