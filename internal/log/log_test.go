package log_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docket/internal/log"

	"github.com/stretchr/testify/require"
)

func logPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "log.jsonl")
}

// appendFile opens path for log.New the way log.Open does.
func appendFile(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	require.NoError(t, err, "setup: open the log file")
	return file
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err, "expected to read the log file")
	return string(b)
}

func rawLines(t *testing.T, path string) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(readFile(t, path), "\n"), "\n")
}

type wireLine struct {
	Seq     int             `json:"seq"`
	At      string          `json:"at"`
	Session string          `json:"session"`
	Action  string          `json:"action"`
	Data    json.RawMessage `json:"data"`
}

// wireLines decodes every line of the file, checks that its at is RFC 3339 in
// UTC, and returns the lines with at cleared, since it differs from run to run.
func wireLines(t *testing.T, path string) []wireLine {
	t.Helper()
	var lines []wireLine
	for _, raw := range rawLines(t, path) {
		var w wireLine
		require.NoError(t, json.Unmarshal([]byte(raw), &w), "expected each line to be one JSON object")
		at, err := time.Parse(time.RFC3339, w.At)
		require.NoError(t, err, "expected at in RFC 3339 UTC, got %q", w.At)
		require.True(t, strings.HasSuffix(w.At, "Z"), "expected at in RFC 3339 UTC, got %q", w.At)
		require.Equal(t, time.UTC, at.Location(), "expected at in RFC 3339 UTC, got %q", w.At)
		w.At = ""
		lines = append(lines, w)
	}
	return lines
}

func TestOpen_creates_a_missing_file_and_holds_no_lines(t *testing.T) {
	path := logPath(t)

	l, err := log.Open(path)

	require.NoError(t, err, "expected Open on a missing file to succeed")
	require.FileExists(t, path, "expected Open to create the log file")
	require.Empty(t, l.Lines(), "expected no lines in a new log")
}

func TestOpen_names_the_line_number_of_an_unreadable_line(t *testing.T) {
	path := logPath(t)
	good := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}`
	require.NoError(t, os.WriteFile(path, []byte(good+"\nnot json\n"), 0o600), "setup: write the log file")

	_, err := log.Open(path)

	require.Error(t, err, "expected Open to refuse the unreadable line")
	require.Regexp(t, "^cannot read log line 2: ", err.Error(), "expected the error from Open to begin with the line number")
}

func TestLog_Append_writes_one_flushed_json_line_per_call_and_never_rewrites(t *testing.T) {
	path := logPath(t)
	l, err := log.Open(path)
	require.NoError(t, err, "setup: open the log")

	first, err := l.Append("s1", "asks.posted", map[string]string{"source": "story-1"})
	require.NoError(t, err, "expected the first Append to succeed")
	afterFirst := readFile(t, path)
	second, err := l.Append("p1", "card.answered", map[string]string{"card": "c1"})
	require.NoError(t, err, "expected the second Append to succeed")
	afterSecond := readFile(t, path)

	want := []wireLine{
		{Seq: 1, At: "", Session: "s1", Action: "asks.posted", Data: json.RawMessage(`{"source":"story-1"}`)},
		{Seq: 2, At: "", Session: "p1", Action: "card.answered", Data: json.RawMessage(`{"card":"c1"}`)},
	}
	require.Equal(t, want, wireLines(t, path), "expected two lines, seq 1 and 2, in append order")
	require.Equal(t, 1, first.Seq, "expected the first Append to return seq 1")
	require.Equal(t, 2, second.Seq, "expected the second Append to return seq 2")
	require.True(t, strings.HasPrefix(afterSecond, afterFirst),
		"expected the second append to leave the first line as it was\nfirst  %q\nsecond %q", afterFirst, afterSecond)
}

func TestLog_Append_dates_the_line_with_the_time_handed_in(t *testing.T) {
	tests := []struct {
		name string
		now  time.Time
	}{
		{name: "a UTC time is written as it is", now: time.Date(2026, 12, 17, 10, 0, 0, 123456789, time.UTC)},
		{name: "a time east of UTC is written as the same instant in UTC", now: time.Date(2026, 12, 17, 10, 0, 0, 123456789, time.UTC).In(time.FixedZone("east", 2*60*60))},
		{name: "a time west of UTC is written as the same instant in UTC", now: time.Date(2026, 12, 17, 10, 0, 0, 123456789, time.UTC).In(time.FixedZone("west", -5*60*60))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := logPath(t)
			file := appendFile(t, path)
			l, err := log.New(file, nil, func() time.Time { return tt.now })
			require.NoError(t, err, "setup: open the log")

			_, err = l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"})

			require.NoError(t, err, "expected Append to succeed")
			require.Equal(t,
				[]string{`{"seq":1,"at":"2026-12-17T10:00:00.123456789Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}`},
				rawLines(t, path), "expected the line on disk to hold the time handed in, in UTC")
			require.NoError(t, file.Close(), "expected the log file to close")
		})
	}
}

func TestOpen_dates_an_appended_line_with_the_current_time(t *testing.T) {
	l, err := log.Open(logPath(t))
	require.NoError(t, err, "setup: open the log")

	before := time.Now()
	line, err := l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"})
	after := time.Now()

	require.NoError(t, err, "expected Append to succeed")
	require.WithinRange(t, line.At, before, after, "expected Append to date the line with the current time")
}

func TestOpen_reads_back_the_lines_and_seq_continues(t *testing.T) {
	path := logPath(t)
	l, err := log.Open(path)
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("s1", "asks.posted", map[string]string{"source": "story-1"})
	require.NoError(t, err, "setup: append the first line")

	reopened, err := log.Open(path)
	require.NoError(t, err, "expected the file to reopen")
	next, err := reopened.Append("p1", "card.answered", map[string]string{"card": "c1"})
	require.NoError(t, err, "expected Append after reopening to succeed")

	lines := reopened.Lines()
	require.Len(t, lines, 2, "expected the first line to be read back, got %+v", lines)
	require.Equal(t, 1, lines[0].Seq, "expected the first line's seq read back")
	require.Equal(t, "s1", lines[0].Session, "expected the first line's session read back")
	require.Equal(t, "asks.posted", lines[0].Action, "expected the first line's action read back")
	require.True(t, bytes.Equal([]byte(`{"source":"story-1"}`), lines[0].Data), "expected the first line's data read back, got %s", lines[0].Data)
	require.Equal(t, 2, next.Seq, "expected seq to continue at 2 after reopening")
}

var (
	errDiskFull   = errors.New("disk full")
	errSyncFailed = errors.New("sync failed")
)

// flakyFile wraps the real file; while failWrite or failSync is set, the
// matching call fails, a failed Write after putting half its bytes on disk.
type flakyFile struct {
	log.File

	failWrite bool
	failSync  bool
}

func (f *flakyFile) Write(p []byte) (int, error) {
	if !f.failWrite {
		return f.File.Write(p)
	}
	n, err := f.File.Write(p[:len(p)/2])
	return n, errors.Join(errDiskFull, err)
}

func (f *flakyFile) Sync() error {
	if f.failSync {
		return errSyncFailed
	}
	return f.File.Sync()
}

func TestLog_Append_a_failed_write_leaves_the_file_as_it_was(t *testing.T) {
	tests := []struct {
		name string
		fail func(f *flakyFile)
	}{
		{name: "a partial write", fail: func(f *flakyFile) { f.failWrite = true }},
		{name: "a failed sync", fail: func(f *flakyFile) { f.failSync = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := logPath(t)
			file := appendFile(t, path)
			flaky := &flakyFile{File: file, failWrite: false, failSync: false}
			l, err := log.New(flaky, nil, func() time.Time { return time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) })
			require.NoError(t, err, "setup: open the log")
			_, err = l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"})
			require.NoError(t, err, "setup: append the first line")
			before := readFile(t, path)
			tt.fail(flaky)

			_, failed := l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})
			flaky.failWrite, flaky.failSync = false, false
			after := readFile(t, path)
			retried, retryErr := l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})
			reopened, reopenErr := log.Open(path)

			require.Error(t, failed, "expected Append to return an error when the write fails")
			require.True(t, bytes.Equal([]byte(before), []byte(after)),
				"expected the file bytes as before the failed Append\nbefore %q\nafter  %q", before, after)
			require.NoError(t, retryErr, "expected the next Append to succeed")
			require.Equal(t, 2, retried.Seq, "expected the retried line to take seq 2")
			require.NoError(t, reopenErr, "expected the file to reopen")
			require.Len(t, reopened.Lines(), 2, "expected two lines after reopening")
			require.NoError(t, file.Close(), "expected the log file to close")
		})
	}
}

func TestLog_Append_a_failed_first_write_keeps_the_lines_the_log_was_opened_with(t *testing.T) {
	path := logPath(t)
	good := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(good), 0o600), "setup: write the log file")
	file := appendFile(t, path)
	flaky := &flakyFile{File: file, failWrite: true, failSync: false}
	l, err := log.New(flaky, []byte(good), func() time.Time { return time.Date(2026, 12, 17, 11, 0, 0, 0, time.UTC) })
	require.NoError(t, err, "setup: open the log")

	_, err = l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})

	require.ErrorIs(t, err, errDiskFull, "expected Append to return the failed write")
	require.Equal(t, good, readFile(t, path), "expected the file bytes as before the failed Append")
	require.NoError(t, file.Close(), "expected the log file to close")
}
