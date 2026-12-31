package log_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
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
	Seq     int            `json:"seq"`
	At      string         `json:"at"`
	Session string         `json:"session"`
	Action  string         `json:"action"`
	Data    jsontext.Value `json:"data"`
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

	l, err := log.Open(path, ignoreDropped)

	require.NoError(t, err, "expected Open on a missing file to succeed")
	require.FileExists(t, path, "expected Open to create the log file")
	require.Empty(t, l.Lines(), "expected no lines in a new log")
}

// logLine is the whole line seq of a log, without its newline.
func logLine(seq int) string {
	return fmt.Sprintf(`{"seq":%d,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b%d"}}`, seq, seq)
}

var (
	threeLines = logLine(1) + "\n" + logLine(2) + "\n" + logLine(3) + "\n"
	// cutOff is what is left of a 4th line whose write was cut off.
	cutOff = logLine(4)[:40]
	// unterminated is three whole lines, the last one lacking its newline.
	unterminated = strings.TrimSuffix(threeLines, "\n")
)

func writeLogFile(t *testing.T, content string) string {
	t.Helper()
	path := logPath(t)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "setup: write the log file")
	return path
}

func TestOpen_refuses_a_line_it_cannot_read_and_leaves_the_file_as_it_was(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "the 2nd line", content: logLine(1) + "\nnot json\n" + logLine(3) + "\n", want: `^cannot read log line 2: jsontext: invalid character 'o' in literal null \(expecting 'u'\) after offset 1$`},
		{name: "a last line that has its newline", content: logLine(1) + "\n" + logLine(2) + "\n" + logLine(3)[:40] + "\n", want: "^cannot read log line 3: jsontext: unexpected EOF after offset 40$"},
		{name: "an earlier line before a cut-off last line", content: logLine(1) + "\nnot json\n" + logLine(3) + "\n" + cutOff, want: `^cannot read log line 2: jsontext: invalid character 'o' in literal null \(expecting 'u'\) after offset 1$`},
		{name: "a last line that is JSON and lacks its newline", content: threeLines + logLine(9), want: "^cannot read log line 4: seq is 9, want 4$"},
		{name: "a last line that is JSON but not a log line and lacks its newline", content: threeLines + `{"seq":"four"}`, want: `^cannot read log line 4: json: (cannot|unable to) unmarshal JSON string into Go int within "/seq"$`},
		{name: "a whole last line with a byte that is not UTF-8 is not dropped", content: threeLines + strings.Replace(logLine(4), "s1", "s\xff", 1),
			want: "^cannot read log line 4: jsontext: invalid UTF-8"},
		{name: "a whole last line with a name twice is not dropped", content: threeLines + strings.Replace(logLine(4), `"session":"s1"`, `"session":"s1","session":"s2"`, 1),
			want: "^cannot read log line 4: jsontext: duplicate object member name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeLogFile(t, tt.content)

			_, err := log.Open(path, ignoreDropped)

			require.Error(t, err, "expected Open to refuse the unreadable line")
			require.Regexp(t, tt.want, err.Error(), "expected the error from Open to name the line")
			require.Equal(t, tt.content, readFile(t, path), "expected Open to leave the file as it was")
		})
	}
}

func TestOpen_reads_the_whole_lines_of_an_unfinished_log_without_touching_it(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "a cut-off last line is not among them", content: threeLines + cutOff},
		{name: "a last line that lacks its newline is among them", content: unterminated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeLogFile(t, tt.content)

			l, err := log.Open(path, ignoreDropped)

			require.NoError(t, err, "expected Open to succeed")
			require.Equal(t, []int{1, 2, 3}, seqs(l.Lines()), "expected the three whole lines")
			require.Equal(t, tt.content, readFile(t, path), "expected Open to leave the file as it was")
		})
	}
}

func seqs(lines []log.Line) []int {
	var out []int
	for _, line := range lines {
		out = append(out, line.Seq)
	}
	return out
}

// droppedCall is one call of a Log's dropped function.
type droppedCall struct{ line, size int }

// recordDropped returns a dropped function for a Log that adds each call to
// calls. What Mend and Append return cannot show a drop: Append drops too, and
// the Log tells of a drop as soon as the truncate succeeds, before a sync that
// can fail.
func recordDropped(calls *[]droppedCall) func(line, size int) {
	return func(line, size int) {
		*calls = append(*calls, droppedCall{line: line, size: size})
	}
}

// ignoreDropped is the dropped function of a Log whose test does not look at it.
func ignoreDropped(int, int) {}

// openOn returns a Log on a file holding content, through a flakyFile that
// fails nothing yet. dropped is as for log.New.
func openOn(t *testing.T, content string, dropped func(line, size int)) (l *log.Log, flaky *flakyFile, path string) {
	t.Helper()
	path = writeLogFile(t, content)
	file := appendFile(t, path)
	t.Cleanup(func() { require.NoError(t, file.Close(), "expected the log file to close") })
	flaky = &flakyFile{File: file, failWrite: false, failSync: false, failTruncate: false, failRead: false, meanwhile: nil}
	l, err := log.New(flaky, []byte(content), func() time.Time { return time.Date(2026, 12, 17, 11, 0, 0, 0, time.UTC) }, dropped)
	require.NoError(t, err, "setup: open the log")
	return l, flaky, path
}

// line1 is the line appendLine4 writes to an empty log.
const line1 = `{"v":3,"seq":1,"at":"2026-12-17T11:00:00Z","session":"s1","action":"asks.posted","data":{"source":"story-1"}}` + "\n"

// line4 is the line appendLine4 writes to a log of three lines.
const line4 = `{"v":3,"seq":4,"at":"2026-12-17T11:00:00Z","session":"s1","action":"asks.posted","data":{"source":"story-1"}}` + "\n"

func appendLine4(l *log.Log) error {
	_, err := l.Append("s1", "asks.posted", map[string]string{"source": "story-1"})
	return err
}

func TestLog_Mend_leaves_only_whole_lines_and_the_next_line_follows_them(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantDropped []droppedCall
		wantMended  string
		wantNext    string
	}{
		{name: "a cut-off last line is dropped and reported", content: threeLines + cutOff, wantDropped: []droppedCall{{line: 4, size: 40}}, wantMended: threeLines, wantNext: line4},
		{name: "a cut-off only line is dropped and reported", content: logLine(1)[:40], wantDropped: []droppedCall{{line: 1, size: 40}}, wantMended: "", wantNext: line1},
		{name: "a whole last line gets its newline", content: unterminated, wantDropped: nil, wantMended: threeLines, wantNext: line4},
		{name: "a file of whole lines is left as it is", content: threeLines, wantDropped: nil, wantMended: threeLines, wantNext: line4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dropped []droppedCall
			l, _, path := openOn(t, tt.content, recordDropped(&dropped))

			err := l.Mend()
			mended := readFile(t, path)
			appendErr := appendLine4(l)

			require.NoError(t, err, "expected Mend to succeed")
			require.Equal(t, tt.wantDropped, dropped, "expected Mend to tell of these dropped lines")
			require.Equal(t, tt.wantMended, mended, "expected Mend to leave only the whole lines")
			require.NoError(t, appendErr, "expected Append after Mend to succeed")
			require.Equal(t, tt.wantMended+tt.wantNext, readFile(t, path), "expected the next line on a line of its own")
		})
	}
}

func TestLog_Mend_after_a_failed_call_returns_it_and_reports_a_dropped_line_once(t *testing.T) {
	line4Dropped := []droppedCall{{line: 4, size: 40}}
	tests := []struct {
		name               string
		content            string
		fail               func(f *flakyFile)
		want               error
		wantDropped        []droppedCall
		wantFile           string
		wantDroppedRetried []droppedCall
	}{
		{name: "a cut-off line that cannot be truncated", content: threeLines + cutOff, fail: func(f *flakyFile) { f.failTruncate = true }, want: errTruncateFailed, wantDropped: nil, wantFile: threeLines + cutOff, wantDroppedRetried: line4Dropped},
		{name: "an end of the file that cannot be read", content: threeLines + cutOff, fail: func(f *flakyFile) { f.failRead = true }, want: errReadFailed, wantDropped: nil, wantFile: threeLines + cutOff, wantDroppedRetried: line4Dropped},
		{name: "a truncation that cannot be synced", content: threeLines + cutOff, fail: func(f *flakyFile) { f.failSync = true }, want: errSyncFailed, wantDropped: line4Dropped, wantFile: threeLines, wantDroppedRetried: line4Dropped},
		{name: "a missing newline that cannot be written", content: unterminated, fail: func(f *flakyFile) { f.failWrite = true }, want: errDiskFull, wantDropped: nil, wantFile: unterminated, wantDroppedRetried: nil},
		{name: "a newline that cannot be synced", content: unterminated, fail: func(f *flakyFile) { f.failSync = true }, want: errSyncFailed, wantDropped: nil, wantFile: unterminated, wantDroppedRetried: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dropped []droppedCall
			l, flaky, path := openOn(t, tt.content, recordDropped(&dropped))
			tt.fail(flaky)

			err := l.Mend()
			told, left := dropped, readFile(t, path)
			flaky.failWrite, flaky.failSync, flaky.failTruncate, flaky.failRead = false, false, false, false
			retryErr := l.Mend()

			require.ErrorIs(t, err, tt.want, "expected Mend to return the failed call")
			require.NotContains(t, err.Error(), "the log changed", "expected the failed Mend to report no change to the file")
			require.Equal(t, tt.wantDropped, told, "expected the failed Mend to tell of these dropped lines")
			require.Equal(t, tt.wantFile, left, "expected this file after the failed Mend")
			require.NoError(t, retryErr, "expected the next Mend to succeed")
			require.Equal(t, tt.wantDroppedRetried, dropped, "expected both Mend calls to tell of these dropped lines")
			require.Equal(t, threeLines, readFile(t, path), "expected the next Mend to leave the whole lines")
		})
	}
}

// otherWrites appends text to the file at path through a handle of its own.
func otherWrites(t *testing.T, path, text string) {
	t.Helper()
	other := appendFile(t, path)
	_, err := other.WriteString(text)
	require.NoError(t, err, "setup: write to the log through another handle")
	require.NoError(t, other.Close(), "setup: close the other handle")
}

// otherLeaves makes the file at path hold content, as another writer would.
func otherLeaves(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "setup: change the log behind the Log's back")
}

func TestLog_Mend_changes_nothing_in_a_file_that_changed_since_it_was_read(t *testing.T) {
	tests := []struct {
		name    string
		content string
		changed string
	}{
		{name: "a cut-off line that was ended and followed by another", content: threeLines + cutOff, changed: threeLines + logLine(4) + "\n" + logLine(5) + "\n"},
		{name: "a cut-off line replaced by as many other bytes", content: threeLines + cutOff, changed: threeLines + strings.Repeat("x", 40)},
		{name: "a cut-off line that is already gone", content: threeLines + cutOff, changed: threeLines},
		{name: "a cut-off line of which all but the last byte is left", content: threeLines + cutOff, changed: threeLines + cutOff[:39]},
		{name: "a missing newline that another writer added", content: unterminated, changed: threeLines},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dropped []droppedCall
			l, _, path := openOn(t, tt.content, recordDropped(&dropped))
			otherLeaves(t, path, tt.changed)

			err := l.Mend()

			require.ErrorContains(t, err, "the log changed", "expected Mend to refuse the changed file")
			require.Empty(t, dropped, "expected Mend to tell of no dropped line")
			require.Equal(t, tt.changed, readFile(t, path), "expected the file as the other writer left it")
		})
	}
}

func TestLog_does_not_roll_back_a_failed_write_in_a_file_another_writer_changed(t *testing.T) {
	mend := func(l *log.Log) error { return l.Mend() }
	tests := []struct {
		name      string
		content   string
		write     func(l *log.Log) error
		meanwhile func(t *testing.T, path string)
		want      string
	}{
		{
			name: "a line followed by another writer's", content: threeLines, write: appendLine4,
			meanwhile: func(t *testing.T, path string) {
				t.Helper()
				otherWrites(t, path, logLine(5)+"\n")
			},
			want: threeLines + line4 + logLine(5) + "\n",
		},
		{
			name: "a line replaced by fewer bytes", content: threeLines, write: appendLine4,
			meanwhile: func(t *testing.T, path string) {
				t.Helper()
				otherLeaves(t, path, threeLines+cutOff)
			},
			want: threeLines + cutOff,
		},
		{
			name: "a newline followed by another writer's line", content: unterminated, write: mend,
			meanwhile: func(t *testing.T, path string) {
				t.Helper()
				otherWrites(t, path, logLine(4)+"\n")
			},
			want: threeLines + logLine(4) + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, flaky, path := openOn(t, tt.content, ignoreDropped)
			flaky.failSync = true
			flaky.meanwhile = func() { tt.meanwhile(t, path) }

			err := tt.write(l)

			require.ErrorIs(t, err, errSyncFailed, "expected the cause of the rollback")
			require.ErrorContains(t, err, "the log changed", "expected the rollback to refuse the changed file")
			require.Equal(t, tt.want, readFile(t, path), "expected nothing removed from the file")
		})
	}
}

func TestLog_Append_mends_the_file_before_it_writes_and_reports_a_dropped_line_once(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantDropped []droppedCall
	}{
		{name: "a cut-off last line", content: threeLines + cutOff, wantDropped: []droppedCall{{line: 4, size: 40}}},
		{name: "a last line that lacks its newline", content: unterminated, wantDropped: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dropped []droppedCall
			l, _, path := openOn(t, tt.content, recordDropped(&dropped))

			err := appendLine4(l)
			mendErr := l.Mend()

			require.NoError(t, err, "expected Append to succeed")
			require.NoError(t, mendErr, "expected Mend after Append to succeed")
			require.Equal(t, tt.wantDropped, dropped, "expected Append and Mend to tell of these dropped lines")
			require.Equal(t, threeLines+line4, readFile(t, path), "expected line 4 on a line of its own")
		})
	}
}

func TestLog_Append_writes_nothing_after_a_cut_off_line_it_cannot_drop(t *testing.T) {
	l, flaky, path := openOn(t, threeLines+cutOff, ignoreDropped)
	flaky.failTruncate = true

	err := appendLine4(l)

	require.ErrorIs(t, err, errTruncateFailed, "expected Append to return the failed truncation")
	require.Equal(t, threeLines+cutOff, readFile(t, path), "expected the file as it was")
}

func TestLog_Append_a_failed_write_after_a_mend_leaves_the_mended_file(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "after a dropped line", content: threeLines + cutOff},
		{name: "after an added newline", content: unterminated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, flaky, path := openOn(t, tt.content, ignoreDropped)
			require.NoError(t, l.Mend(), "setup: mend the log")
			flaky.failWrite = true

			err := appendLine4(l)

			require.ErrorIs(t, err, errDiskFull, "expected Append to return the failed write")
			require.Equal(t, threeLines, readFile(t, path), "expected the mended file")
		})
	}
}

func TestLog_Append_writes_one_flushed_json_line_per_call_and_never_rewrites(t *testing.T) {
	path := logPath(t)
	l, err := log.Open(path, ignoreDropped)
	require.NoError(t, err, "setup: open the log")

	first, err := l.Append("s1", "asks.posted", map[string]string{"source": "story-1"})
	require.NoError(t, err, "expected the first Append to succeed")
	afterFirst := readFile(t, path)
	second, err := l.Append("p1", "card.answered", map[string]string{"card": "c1"})
	require.NoError(t, err, "expected the second Append to succeed")
	afterSecond := readFile(t, path)

	want := []wireLine{
		{Seq: 1, At: "", Session: "s1", Action: "asks.posted", Data: jsontext.Value(`{"source":"story-1"}`)},
		{Seq: 2, At: "", Session: "p1", Action: "card.answered", Data: jsontext.Value(`{"card":"c1"}`)},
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
			l, err := log.New(file, nil, func() time.Time { return tt.now }, ignoreDropped)
			require.NoError(t, err, "setup: open the log")

			_, err = l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"})

			require.NoError(t, err, "expected Append to succeed")
			require.Equal(t,
				[]string{`{"v":3,"seq":1,"at":"2026-12-17T10:00:00.123456789Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}`},
				rawLines(t, path), "expected the line on disk to hold the time handed in, in UTC")
			require.NoError(t, file.Close(), "expected the log file to close")
		})
	}
}

func TestOpen_dates_an_appended_line_with_the_current_time(t *testing.T) {
	l, err := log.Open(logPath(t), ignoreDropped)
	require.NoError(t, err, "setup: open the log")

	before := time.Now()
	line, err := l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"})
	after := time.Now()

	require.NoError(t, err, "expected Append to succeed")
	require.WithinRange(t, line.At, before, after, "expected Append to date the line with the current time")
}

func TestOpen_reads_back_the_lines_and_seq_continues(t *testing.T) {
	path := logPath(t)
	l, err := log.Open(path, ignoreDropped)
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("s1", "asks.posted", map[string]string{"source": "story-1"})
	require.NoError(t, err, "setup: append the first line")

	reopened, err := log.Open(path, ignoreDropped)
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
	errDiskFull       = errors.New("disk full")
	errSyncFailed     = errors.New("sync failed")
	errTruncateFailed = errors.New("truncate failed")
	errReadFailed     = errors.New("read failed")
)

// flakyFile wraps the real file; while failWrite, failSync, failTruncate or
// failRead is set, the matching call fails, a failed Write after putting half
// its bytes on disk. meanwhile, when set, runs before a Sync fails.
type flakyFile struct {
	log.File

	failWrite    bool
	failSync     bool
	failTruncate bool
	failRead     bool
	meanwhile    func()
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
		if f.meanwhile != nil {
			f.meanwhile()
		}
		return errSyncFailed
	}
	return f.File.Sync()
}

func (f *flakyFile) ReadAt(p []byte, off int64) (int, error) {
	if f.failRead {
		return 0, errReadFailed
	}
	return f.File.ReadAt(p, off)
}

func (f *flakyFile) Truncate(size int64) error {
	if f.failTruncate {
		return errTruncateFailed
	}
	return f.File.Truncate(size)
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
			flaky := &flakyFile{File: file, failWrite: false, failSync: false, failTruncate: false, failRead: false, meanwhile: nil}
			l, err := log.New(flaky, nil, func() time.Time { return time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) }, ignoreDropped)
			require.NoError(t, err, "setup: open the log")
			_, err = l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"})
			require.NoError(t, err, "setup: append the first line")
			before := readFile(t, path)
			tt.fail(flaky)

			_, failed := l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})
			flaky.failWrite, flaky.failSync = false, false
			after := readFile(t, path)
			retried, retryErr := l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})
			reopened, reopenErr := log.Open(path, ignoreDropped)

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
	flaky := &flakyFile{File: file, failWrite: true, failSync: false, failTruncate: false, failRead: false, meanwhile: nil}
	l, err := log.New(flaky, []byte(good), func() time.Time { return time.Date(2026, 12, 17, 11, 0, 0, 0, time.UTC) }, ignoreDropped)
	require.NoError(t, err, "setup: open the log")

	_, err = l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})

	require.ErrorIs(t, err, errDiskFull, "expected Append to return the failed write")
	require.Equal(t, good, readFile(t, path), "expected the file bytes as before the failed Append")
	require.NoError(t, file.Close(), "expected the log file to close")
}
