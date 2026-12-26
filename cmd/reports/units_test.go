package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func step(seq int, action string) entry {
	return entry{Seq: seq, At: "T", Session: "s1", Action: action, Data: json.RawMessage(`{"n":1}`)}
}

func reportAt(index int, text string) report {
	return report{ID: "r1", Build: "b", Text: text, at: "A", index: index}
}

// requireOutcomeError checks that err, from checkOutcome(outcome), names each
// of the facts, and that there is no error where there are none.
func requireOutcomeError(t *testing.T, err error, outcome string, facts []string) {
	t.Helper()
	if len(facts) == 0 {
		require.NoError(t, err, "expected checkOutcome(%q) to pass", outcome)
		return
	}
	for _, fact := range facts {
		require.ErrorContains(t, err, fact, "expected the error of checkOutcome(%q) to name %q", outcome, fact)
	}
}

func TestCheckOutcome(t *testing.T) {
	tests := []struct {
		name    string
		outcome string
		names   []string
	}{
		{name: "a bead id", outcome: "dk-5lb.40", names: nil},
		{name: "a bead id with two numeric parts", outcome: "dk-5lb.31.2", names: nil},
		{name: "dropped with a why", outcome: "dropped: duplicate of r1", names: nil},
		{name: "dropped with nothing", outcome: "dropped:", names: []string{"dropped", "needs", "why"}},
		{name: "dropped with only spaces", outcome: "dropped:   ", names: []string{"dropped", "needs", "why"}},
		{name: "neither a bead id nor dropped", outcome: "maybe later", names: []string{"bead id", "dropped", `"maybe later"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkOutcome(tt.outcome)

			requireOutcomeError(t, err, tt.outcome, tt.names)
		})
	}
}

func TestCut(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want string
	}{
		{name: "a short string is unchanged", s: "short", want: "short"},
		{name: "exactly the limit is unchanged", s: strings.Repeat("x", 200), want: strings.Repeat("x", 200)},
		{name: "one over the limit loses the last byte", s: strings.Repeat("x", 201), want: strings.Repeat("x", 200)},
		{name: "a rune ending at the limit stays", s: strings.Repeat("x", 198) + "é" + "yy", want: strings.Repeat("x", 198) + "é"},
		{name: "a rune straddling the limit is dropped whole", s: strings.Repeat("x", 199) + "é" + "yy", want: strings.Repeat("x", 199)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cut(tt.s, 200)

			require.Equal(t, tt.want, got, "expected cut to give %d bytes, got %d", len(tt.want), len(got))
		})
	}
}

func TestBlock(t *testing.T) {
	six := []entry{step(1, "one"), step(2, "two"), step(3, "three"), step(4, "four"), step(5, "five"), step(6, "six")}
	tests := []struct {
		name    string
		r       report
		files   []string
		entries []entry
		want    string
	}{
		{
			name:    "five actions before the report leave out the sixth before",
			r:       reportAt(6, "t"),
			entries: append(six, step(7, "report.filed")),
			want: "r1 A b t\n" +
				"page commit: unknown\nconnection: not recorded\n" +
				"actions before it:\n" +
				"  2 T two s1 {\"n\":1}\n" +
				"  3 T three s1 {\"n\":1}\n" +
				"  4 T four s1 {\"n\":1}\n" +
				"  5 T five s1 {\"n\":1}\n" +
				"  6 T six s1 {\"n\":1}\n",
		},
		{
			name:    "fewer actions than the window show all of them",
			r:       reportAt(1, "t"),
			entries: []entry{step(1, "one"), step(2, "report.filed")},
			want: "r1 A b t\n" +
				"page commit: unknown\nconnection: not recorded\n" +
				"actions before it:\n" +
				"  1 T one s1 {\"n\":1}\n",
		},
		{
			name:    "multi-line text gives indented lines after the header",
			r:       reportAt(0, "first\nsecond\nthird"),
			entries: []entry{step(1, "report.filed")},
			want: "r1 A b first\n" +
				"  second\n" +
				"  third\n" +
				"page commit: unknown\nconnection: not recorded\n" +
				"actions before it:\n",
		},
		{
			name:    "files are listed under files",
			r:       reportAt(0, "t"),
			files:   []string{"/f/r1/shot.png", "/f/r1/log.txt"},
			entries: []entry{step(1, "report.filed")},
			want: "r1 A b t\n" +
				"page commit: unknown\nconnection: not recorded\n" +
				"files:\n" +
				"  /f/r1/shot.png\n" +
				"  /f/r1/log.txt\n" +
				"actions before it:\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := block(tt.r, tt.files, tt.entries)

			require.Equal(t, tt.want, got, "expected the block of the report")
		})
	}
}

func TestBlock_escapes_values_that_could_start_a_line_or_carry_a_control(t *testing.T) {
	tests := []struct {
		name    string
		r       report
		files   []string
		entries []entry
		want    string
	}{
		{
			name:    "a text holding an escape sequence is quoted",
			r:       reportAt(0, "x\x1b[2J"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b \"x\\x1b[2J\"\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "a text line after the first holding an escape sequence is quoted",
			r:       reportAt(0, "first\nbad\x1b[2J"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b first\n  \"bad\\x1b[2J\"\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "a text line holding a carriage return is quoted",
			r:       reportAt(0, "a\rb"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b \"a\\rb\"\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "a text line holding a line separator is quoted",
			r:       reportAt(0, "a\u2028b"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b \"a\\u2028b\"\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "a text with a newline still gives an indented second line",
			r:       reportAt(0, "first\nsecond"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b first\n  second\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "a build holding a newline is quoted",
			r:       report{ID: "r1", Build: "b\nr9 forged", Text: "t", at: "A"},
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A \"b\\nr9 forged\" t\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "an at holding an escape sequence is quoted",
			r:       report{ID: "r1", Build: "b", Text: "t", at: "A\x1b[2J"},
			entries: []entry{step(1, "report.filed")},
			want:    "r1 \"A\\x1b[2J\" b t\npage commit: unknown\nconnection: not recorded\nactions before it:\n",
		},
		{
			name:    "a file name holding a newline and an escape sequence is quoted on one line",
			r:       reportAt(0, "t"),
			files:   []string{"/f/r1/a\nactions before it:\x1b[2J"},
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b t\npage commit: unknown\nconnection: not recorded\nfiles:\n  \"/f/r1/a\\nactions before it:\\x1b[2J\"\nactions before it:\n",
		},
		{
			name:    "an action session holding a newline is quoted",
			r:       reportAt(1, "t"),
			entries: []entry{{Seq: 1, At: "T", Session: "s\nr9 forged", Action: "step", Data: json.RawMessage(`{"n":1}`)}, step(2, "report.filed")},
			want:    "r1 A b t\npage commit: unknown\nconnection: not recorded\nactions before it:\n  1 T step \"s\\nr9 forged\" {\"n\":1}\n",
		},
		{
			name:    "an action name holding a carriage return is quoted",
			r:       reportAt(1, "t"),
			entries: []entry{{Seq: 1, At: "T", Session: "s1", Action: "st\rep", Data: json.RawMessage(`{"n":1}`)}, step(2, "report.filed")},
			want:    "r1 A b t\npage commit: unknown\nconnection: not recorded\nactions before it:\n  1 T \"st\\rep\" s1 {\"n\":1}\n",
		},
		{
			name:    "an action at holding an escape sequence is quoted",
			r:       reportAt(1, "t"),
			entries: []entry{{Seq: 1, At: "T\x1b[2J", Session: "s1", Action: "step", Data: json.RawMessage(`{"n":1}`)}, step(2, "report.filed")},
			want:    "r1 A b t\npage commit: unknown\nconnection: not recorded\nactions before it:\n  1 \"T\\x1b[2J\" step s1 {\"n\":1}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := block(tt.r, tt.files, tt.entries)

			require.Equal(t, tt.want, got, "expected the escaped block of the report")
		})
	}
}

func TestSummaryLine(t *testing.T) {
	tests := []struct {
		name    string
		r       report
		outcome string
		want    string
	}{
		{name: "an unreviewed report with one line", r: reportAt(0, "text"), outcome: "unreviewed", want: "r1 A unreviewed text"},
		{name: "a multi-line text shows only its first line", r: reportAt(0, "first\nsecond\nthird"), outcome: "dk-5lb.40", want: "r1 A dk-5lb.40 first"},
		{name: "a text holding an escape sequence is quoted", r: reportAt(0, "x\x1b[2J"), outcome: "unreviewed", want: "r1 A unreviewed \"x\\x1b[2J\""},
		{name: "an outcome holding a newline is quoted", r: reportAt(0, "t"), outcome: "dropped: a\nr9 forged", want: "r1 A \"dropped: a\\nr9 forged\" t"},
		{name: "an outcome holding a carriage return is quoted", r: reportAt(0, "t"), outcome: "dropped: a\rb", want: "r1 A \"dropped: a\\rb\" t"},
		{name: "an at holding an escape sequence is quoted", r: report{ID: "r1", Text: "t", at: "A\x1b[2J"}, outcome: "unreviewed", want: "r1 \"A\\x1b[2J\" unreviewed t"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summaryLine(tt.r, tt.outcome)

			require.Equal(t, tt.want, got, "expected the summary line of the report")
		})
	}
}

func TestReportsIn(t *testing.T) {
	entries := []entry{
		step(1, "step.one"),
		{Seq: 2, At: "T2", Session: "s1", Action: "report.filed", Data: json.RawMessage(`{"id":"r2","build":"b","text":"text two","attachments":[]}`)},
		step(3, "step.three"),
		{Seq: 4, At: "T4", Session: "s1", Action: "report.filed", Data: json.RawMessage(`{"id":"r10","build":"b","text":"text ten","attachments":[]}`)},
	}

	got, err := reportsIn(entries)

	require.NoError(t, err, "expected the reports of the entries")
	want := []report{
		{ID: "r2", Build: "b", Text: "text two", at: "T2", index: 1},
		{ID: "r10", Build: "b", Text: "text ten", at: "T4", index: 3},
	}
	require.Equal(t, want, got, "expected the reports in log order")
}

// A dangling link is listed as a closed file and is gone when opened, as a file
// is that docket deletes between the two.
func TestReadLogs_leaves_out_a_closed_file_deleted_after_it_was_listed(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "log.jsonl")
	require.NoError(t, os.Symlink(filepath.Join(dir, "deleted"), filepath.Join(dir, "log-2026-03-09.jsonl")), "setup: link to no file")
	writeReportFile(t, filepath.Join(dir, "log-2026-03-10.jsonl"), `{"seq":1,"at":"T","session":"s1","action":"step","data":{"n":1}}`+"\n")
	writeReportFile(t, logPath, `{"seq":2,"at":"T","session":"s1","action":"step","data":{"n":1}}`+"\n")

	got, err := readLogs(logPath)

	require.NoError(t, err, "expected readLogs to read on without the file")
	require.Equal(t, []logFile{{entries: []entry{step(1, "step")}}, {entries: []entry{step(2, "step")}}}, got, "expected the files that are there, the log last")
}

// docketDir writes a log holding report r1 filed with the given attachments
// as JSON, and returns the log path and the reports folder beside it.
func docketDir(t *testing.T, attachments string) (logPath, reports string) {
	t.Helper()
	dir := t.TempDir()
	logPath = filepath.Join(dir, "log.jsonl")
	line := fmt.Sprintf(`{"seq":1,"at":"2026-12-20T11:09:51Z","session":"s1","action":"report.filed","data":{"id":"r1","build":"abc123","text":"odd","attachments":%s}}`+"\n", attachments)
	err := os.WriteFile(logPath, []byte(line), 0o600)
	require.NoError(t, err, "expected the log %s to be written", logPath)
	return logPath, filepath.Join(dir, "reports")
}

func writeReportFile(t *testing.T, path, content string) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	require.NoError(t, err, "expected the folder of %s", path)
	err = os.WriteFile(path, []byte(content), 0o600)
	require.NoError(t, err, "expected the file %s to be written", path)
}

func TestDone_refuses_a_report_whose_folder_is_missing_and_creates_no_folder(t *testing.T) {
	logPath, reports := docketDir(t, `[]`)

	err := done(logPath, "r1", "dk-5lb.40")

	require.Error(t, err, "expected done to fail for a report with no folder")
	_, statErr := os.Stat(filepath.Join(reports, "r1"))
	require.ErrorIs(t, statErr, fs.ErrNotExist, "expected no reports/r1 folder")
}

func TestDone_refuses_a_report_already_reviewed_naming_its_outcome(t *testing.T) {
	logPath, reports := docketDir(t, `[]`)
	writeReportFile(t, filepath.Join(reports, "r1", "reviewed"), "dk-5lb.40\n")

	err := done(logPath, "r1", "dropped: noise")

	require.ErrorContains(t, err, "r1", "expected the error to name the report")
	require.ErrorContains(t, err, "already reviewed", "expected the error to say the report is reviewed")
	require.ErrorContains(t, err, "dk-5lb.40", "expected the error to name the outcome it has")
}

func TestDone_quotes_the_outcome_of_an_already_reviewed_report_that_holds_a_control(t *testing.T) {
	logPath, reports := docketDir(t, `[]`)
	writeReportFile(t, filepath.Join(reports, "r1", "reviewed"), "x\x1b[2J\n")

	got := errText(done(logPath, "r1", "dk-5lb.40"))

	require.NotContains(t, got, "\x1b", "expected no raw ESC byte in the error")
	require.Contains(t, got, "already reviewed", "expected the error to say the report is reviewed")
	require.Contains(t, got, `\x1b[2J`, "expected the error to quote the outcome as an escaped string")
}

func TestDone_refuses_a_report_with_an_attachment_named_reviewed_and_keeps_the_file(t *testing.T) {
	logPath, reports := docketDir(t, `["reviewed"]`)
	reviewed := filepath.Join(reports, "r1", "reviewed")
	writeReportFile(t, reviewed, "secret\x1b[2J")

	got := errText(done(logPath, "r1", "dk-5lb.40"))

	require.Contains(t, got, "attachment named reviewed", "expected the error to say the report has an attachment named reviewed")
	require.NotContains(t, got, "\x1b", "expected no raw ESC byte in the error")
	content, err := os.ReadFile(reviewed)
	require.NoError(t, err, "expected the attachment to be read")
	require.Equal(t, "secret\x1b[2J", string(content), "expected the file to stay as it was")
}

// failingStdout records what is written to it and fails every write.
type failingStdout struct{ written []string }

var errStdout = errors.New("stdout is closed")

func (w *failingStdout) Write(p []byte) (int, error) {
	w.written = append(w.written, string(p))
	return len(p), errStdout
}

// twoReportsLog writes a log holding reports r1 and r2 and returns its path,
// with no reports folder beside it.
func twoReportsLog(t *testing.T) string {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "log.jsonl")
	writeReportFile(t, logPath,
		`{"seq":1,"at":"2026-12-20T11:09:51Z","session":"s1","action":"report.filed","data":{"id":"r1","build":"abc123","text":"odd"}}`+"\n"+
			`{"seq":2,"at":"2026-12-20T11:10:00Z","session":"s1","action":"report.filed","data":{"id":"r2","build":"abc123","text":"even"}}`+"\n")
	return logPath
}

// requireNoUsageError checks that err is not taken for a mistake in the command
// line, which would exit with status 2.
func requireNoUsageError(t *testing.T, err error) {
	t.Helper()
	_, isUsage := errors.AsType[usageError](err)
	require.False(t, isUsage, "expected no usageError, got %v", err)
}

func TestRun_stops_at_the_first_write_to_stdout_that_fails_and_returns_its_error(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		want  []string
	}{
		{
			name:  "the default listing tries only the first report's block",
			flags: []string{},
			want: []string{
				"r1 2026-12-20T11:09:51Z abc123 odd\n" +
					"page commit: unknown\nconnection: not recorded\n" +
					"actions before it:\n",
			},
		},
		{
			name:  "the --all listing tries only the first report's line",
			flags: []string{"--all"},
			want:  []string{"r1 2026-12-20T11:09:51Z unreviewed odd\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := twoReportsLog(t)
			stdout := &failingStdout{}

			err := run(append([]string{"--log", logPath}, tt.flags...), stdout, io.Discard)

			require.ErrorIs(t, err, errStdout, "expected run to wrap the error of the write")
			require.ErrorContains(t, err, "cannot write the listing: ", "expected the error of run to say what failed")
			requireNoUsageError(t, err)
			require.Equal(t, tt.want, stdout.written, "expected no write after the one that failed")
		})
	}
}

func TestRun_succeeds_with_nothing_to_list_although_stdout_refuses_every_write(t *testing.T) {
	logPath := twoReportsLog(t)
	reports := filepath.Join(filepath.Dir(logPath), "reports")
	writeReportFile(t, filepath.Join(reports, "r1", "reviewed"), "dk-5lb.40\n")
	writeReportFile(t, filepath.Join(reports, "r2", "reviewed"), "dk-5lb.41\n")
	var stderr bytes.Buffer

	err := run([]string{"--log", logPath}, &failingStdout{}, &stderr)

	require.NoError(t, err, "expected run to succeed with nothing to write")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func TestPageCommitLine(t *testing.T) {
	tests := []struct {
		name   string
		server string
		page   string
		want   string
	}{
		{"the same commit", "abc123", "abc123", "page commit: abc123 (same as the server's)"},
		{"an older page", "def456", "abc123", "page commit: abc123 (differs from the server's def456)"},
		{"a modified server", "abc123-modified", "abc123", "page commit: abc123 (differs from the server's abc123-modified)"},
		{"both modified", "abc123-modified", "abc123-modified", "page commit: abc123-modified (same as the server's)"},
		{"an unknown server", "unknown", "abc123", "page commit: abc123"},
		{"an unknown server and a page commit holding a newline", "unknown", "abc123\nr9 forged", "page commit: \"abc123\\nr9 forged\""},
		{"an unknown page", "abc123", "unknown", "page commit: unknown"},
		{"both unknown", "unknown", "unknown", "page commit: unknown"},
		{"no page commit", "abc123", "", "page commit: unknown"},
		{"a page commit holding a newline", "abc123", "abc123\nr9 forged", "page commit: \"abc123\\nr9 forged\" (differs from the server's abc123)"},
		{"a server commit holding an escape", "def\x1b", "abc123", "page commit: abc123 (differs from the server's \"def\\x1b\")"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, pageCommitLine(tt.server, tt.page), "expected the page commit line")
		})
	}
}

func TestRun_shows_the_pages_commit_from_the_line(t *testing.T) {
	tests := []struct {
		name string
		// pageCommit is the report's pageCommit field, left out when empty.
		pageCommit string
		want       string
	}{
		{"with a page commit", `,"pageCommit":"abc123"`, "r1 A def456 cards jump\npage commit: abc123 (differs from the server's def456)\nconnection: not recorded\n"},
		{"without a page commit", ``, "r1 A def456 cards jump\npage commit: unknown\nconnection: not recorded\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "log.jsonl")
			writeReportFile(t, logPath, `{"seq":1,"at":"A","session":"s1","action":"report.filed","data":{"id":"r1","text":"cards jump","build":"def456"`+tt.pageCommit+`}}`+"\n")
			var stdout bytes.Buffer

			err := run([]string{"--log", logPath}, &stdout, io.Discard)

			require.NoError(t, err, "expected the listing")
			require.Equal(t, tt.want+"actions before it:\n", stdout.String(), "expected the report's block")
		})
	}
}
