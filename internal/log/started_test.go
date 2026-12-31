package log_test

import (
	"encoding/json/jsontext"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/logline"

	"github.com/stretchr/testify/require"
)

// startedLine is the log.started line seq of a file that follows one ending at
// last, without its newline. It carries a field the Log does not know.
func startedLine(seq, last int, apply, repeats string) string {
	return fmt.Sprintf(`{"seq":%d,"at":"2026-12-17T10:00:00Z","session":"","action":"log.started","data":{"closed":"log-2026-03-10.jsonl","seq":%d,"apply":%s,"repeats":%s,"projects":["/work/shop"]}}`, seq, last, apply, repeats)
}

// logLines is the whole lines from to to, each with its newline.
func logLines(from, to int) string {
	var text strings.Builder
	for seq := from; seq <= to; seq++ {
		text.WriteString(logLine(seq) + "\n")
	}
	return text.String()
}

// writeFiles writes each file under its name in folder.
func writeFiles(t *testing.T, folder string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(folder, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700), "setup: make the folder of %s", name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "setup: write %s", name)
	}
}

// filesUnder is the content of every file under root, by path.
func filesUnder(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[path] = readFile(t, path)
		}
		return err
	})
	require.NoError(t, err, "expected to read the folder")
	return files
}

// namedRow is the row logLine(seq) of file.
func namedRow(file string, seq int) log.Row {
	return log.Row{
		File: file,
		Seq:  seq, At: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC), Session: "s1", Action: "batch.claimed",
		Data: jsontext.Value(fmt.Sprintf(`{"batch":"b%d"}`, seq)),
	}
}

func TestOpen_reads_only_the_rows_the_first_line_names(t *testing.T) {
	const older, newer = "log-2026-03-09.jsonl", "log-2026-03-10.jsonl"
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		older: logLines(1, 2) + "not json\n" + logLines(4, 4),
		newer: startedLine(5, 4, "[]", "[]") + "\n" + logLines(6, 6) + "not json\n" + logLines(8, 8),
		"log.jsonl": startedLine(9, 8,
			`[{"file":"`+newer+`","seqs":[8]},{"file":"`+older+`","seqs":[4,1]}]`,
			`[{"file":"`+newer+`","seqs":[6]},{"file":"`+older+`","seqs":[2]}]`) + "\n" + logLines(10, 10),
	})

	l, err := log.Open(filepath.Join(folder, "log.jsonl"), logline.Turn, ignoreDropped)

	require.NoError(t, err, "expected Open to read no row that is not named")
	apply, repeats := l.Named()
	require.Equal(t, []log.Row{namedRow(older, 1), namedRow(older, 4), namedRow(newer, 8)}, apply, "expected the rows to apply, in seq order")
	require.Equal(t, []log.Row{namedRow(older, 2), namedRow(newer, 6)}, repeats, "expected the rows of repeats, in seq order")
	require.Equal(t, []int{9, 10}, seqs(l.Lines()), "expected the lines of the file itself only")
}

func TestLog_Named_is_empty_for_a_log_with_no_started_line(t *testing.T) {
	l, err := log.Open(writeLogFile(t, threeLines), logline.Turn, ignoreDropped)
	require.NoError(t, err, "setup: open the log")

	apply, repeats := l.Named()

	require.Empty(t, apply, "expected no rows to apply")
	require.Empty(t, repeats, "expected no rows of repeats")
}

func TestOpen_refuses_a_row_it_cannot_follow_and_changes_no_file(t *testing.T) {
	const closed = "log-2026-03-10.jsonl"
	seq17 := func(file string) string { return `[{"file":"` + file + `","seqs":[17]}]` }
	tests := []struct {
		name    string
		file    string
		apply   string
		repeats string
		beside  map[string]string
	}{
		{name: "a missing file", file: closed, apply: seq17(closed), repeats: "[]", beside: nil},
		{name: "a missing file of a row read for repeats", file: closed, apply: "[]", repeats: seq17(closed), beside: nil},
		{name: "no line with the seq", file: closed, apply: seq17(closed), repeats: "[]", beside: map[string]string{closed: logLines(1, 16)}},
		{name: "a line that is not JSON", file: closed, apply: seq17(closed), repeats: "[]", beside: map[string]string{closed: logLines(1, 16) + "not json\n" + logLines(18, 18)}},
		{name: "a first line of its file that is not JSON", file: closed, apply: seq17(closed), repeats: "[]", beside: map[string]string{closed: "not json\n" + logLines(2, 18)}},
		{name: "a line with another seq", file: closed, apply: seq17(closed), repeats: "[]", beside: map[string]string{closed: logLines(1, 16) + logLines(18, 18)}},
		{name: "a name that leads into a folder", file: "old/" + closed, apply: seq17("old/" + closed), repeats: "[]", beside: map[string]string{"old/" + closed: logLines(1, 20)}},
		{name: "a name that leads out of the folder", file: "../" + closed, apply: seq17("../" + closed), repeats: "[]", beside: map[string]string{"../" + closed: logLines(1, 20)}},
		{name: "a name that is the parent folder", file: "..", apply: seq17(".."), repeats: "[]", beside: nil},
		{name: "an empty name", file: "", apply: seq17(""), repeats: "[]", beside: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			folder := filepath.Join(root, "docket")
			writeFiles(t, folder, map[string]string{"log.jsonl": startedLine(41, 40, tt.apply, tt.repeats) + "\n" + logLine(42)[:40]})
			writeFiles(t, folder, tt.beside)
			before := filesUnder(t, root)

			_, err := log.Open(filepath.Join(folder, "log.jsonl"), logline.Turn, ignoreDropped)

			require.ErrorContains(t, err, tt.file, "expected the error to name the file")
			require.ErrorContains(t, err, "seq 17", "expected the error to name the seq")
			require.Equal(t, before, filesUnder(t, root), "expected no file changed")
		})
	}
}

func TestOpen_refuses_seqs_that_do_not_run_on_from_a_started_line(t *testing.T) {
	first := startedLine(41, 40, "[]", "[]") + "\n"
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "a gap after the first line", content: first + logLines(43, 43), want: "^cannot read log line 2: "},
		{name: "a first line that is not one past the seq it follows", content: startedLine(41, 39, "[]", "[]") + "\n", want: "^cannot read log line 1: "},
		{name: "a started line after another line", content: logLines(1, 1) + startedLine(2, 1, "[]", "[]") + "\n", want: "^cannot read log line 2: "},
		{name: "a second started line", content: first + startedLine(42, 41, "[]", "[]") + "\n", want: "^cannot read log line 2: "},
		{name: "a file from seq 41 with no started line", content: logLines(41, 41), want: "^cannot read log line 1: seq is 41, want 1$"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeLogFile(t, tt.content)

			_, err := log.Open(path, logline.Turn, ignoreDropped)

			require.Error(t, err, "expected Open to refuse the log")
			require.Regexp(t, tt.want, err.Error(), "expected the error to name the line by its place")
			require.Equal(t, tt.content, readFile(t, path), "expected Open to leave the file as it was")
		})
	}
}

func TestLog_Append_goes_on_from_the_seqs_of_a_started_file(t *testing.T) {
	first := startedLine(41, 40, "[]", "[]") + "\n"
	line42 := `{"v":2,"seq":42,"at":"2026-12-17T11:00:00Z","session":"s1","action":"asks.posted","data":{"source":"story-1"}}` + "\n"
	line43 := `{"v":2,"seq":43,"at":"2026-12-17T11:00:00Z","session":"s1","action":"asks.posted","data":{"source":"story-1"}}` + "\n"
	tests := []struct {
		name        string
		content     string
		wantDropped []droppedCall
		wantFile    string
	}{
		{name: "after the first line alone", content: first, wantDropped: nil, wantFile: first + line42},
		{name: "after a later line", content: first + logLines(42, 42), wantDropped: nil, wantFile: first + logLines(42, 42) + line43},
		{name: "after a cut-off line, reported by its place in the file", content: first + logLine(42)[:40], wantDropped: []droppedCall{{line: 2, size: 40}}, wantFile: first + line42},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dropped []droppedCall
			l, _, path := openOn(t, tt.content, recordDropped(&dropped))

			mendErr := l.Mend()
			appendErr := appendLine4(l)

			require.NoError(t, mendErr, "expected Mend to succeed")
			require.NoError(t, appendErr, "expected Append to succeed")
			require.Equal(t, tt.wantDropped, dropped, "expected these dropped lines")
			require.Equal(t, tt.wantFile, readFile(t, path), "expected the next seq on a line of its own")
		})
	}
}

func TestLog_Append_names_a_failed_line_of_a_started_file_by_its_place(t *testing.T) {
	l, flaky, _ := openOn(t, startedLine(41, 40, "[]", "[]")+"\n", ignoreDropped)
	flaky.failWrite = true

	err := appendLine4(l)

	require.ErrorContains(t, err, "log line 2", "expected the line's place in the file, not its seq")
}
