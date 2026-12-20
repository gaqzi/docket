package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	return report{filed: filed{ID: "r1", Build: "b", Text: text}, at: "A", index: index}
}

func TestCheckOutcome(t *testing.T) {
	tests := []struct {
		name    string
		outcome string
		want    string
	}{
		{name: "a bead id", outcome: "dk-5lb.40", want: ""},
		{name: "a bead id with two numeric parts", outcome: "dk-5lb.31.2", want: ""},
		{name: "dropped with a why", outcome: "dropped: duplicate of r1", want: ""},
		{name: "dropped with nothing", outcome: "dropped:", want: "dropped needs a why"},
		{name: "dropped with only spaces", outcome: "dropped:   ", want: "dropped needs a why"},
		{name: "neither a bead id nor dropped", outcome: "maybe later", want: `an outcome is a bead id or dropped: why, got "maybe later"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := errText(checkOutcome(tt.outcome))

			if got != tt.want {
				t.Errorf("expected checkOutcome(%q) error %q, got %q", tt.outcome, tt.want, got)
			}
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

			if got != tt.want {
				t.Errorf("expected cut to give %d bytes %q, got %d bytes %q", len(tt.want), tt.want, len(got), got)
			}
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
				"actions before it:\n",
		},
		{
			name:    "files are listed under files",
			r:       reportAt(0, "t"),
			files:   []string{"/f/r1/shot.png", "/f/r1/log.txt"},
			entries: []entry{step(1, "report.filed")},
			want: "r1 A b t\n" +
				"files:\n" +
				"  /f/r1/shot.png\n" +
				"  /f/r1/log.txt\n" +
				"actions before it:\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := block(tt.r, tt.files, tt.entries)

			if got != tt.want {
				t.Errorf("expected block %q, got %q", tt.want, got)
			}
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
			want:    "r1 A b \"x\\x1b[2J\"\nactions before it:\n",
		},
		{
			name:    "a text line after the first holding an escape sequence is quoted",
			r:       reportAt(0, "first\nbad\x1b[2J"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b first\n  \"bad\\x1b[2J\"\nactions before it:\n",
		},
		{
			name:    "a text line holding a carriage return is quoted",
			r:       reportAt(0, "a\rb"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b \"a\\rb\"\nactions before it:\n",
		},
		{
			name:    "a text line holding a line separator is quoted",
			r:       reportAt(0, "a\u2028b"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b \"a\\u2028b\"\nactions before it:\n",
		},
		{
			name:    "a text with a newline still gives an indented second line",
			r:       reportAt(0, "first\nsecond"),
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b first\n  second\nactions before it:\n",
		},
		{
			name:    "a build holding a newline is quoted",
			r:       report{filed: filed{ID: "r1", Build: "b\nr9 forged", Text: "t"}, at: "A"},
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A \"b\\nr9 forged\" t\nactions before it:\n",
		},
		{
			name:    "an at holding an escape sequence is quoted",
			r:       report{filed: filed{ID: "r1", Build: "b", Text: "t"}, at: "A\x1b[2J"},
			entries: []entry{step(1, "report.filed")},
			want:    "r1 \"A\\x1b[2J\" b t\nactions before it:\n",
		},
		{
			name:    "a file name holding a newline and an escape sequence is quoted on one line",
			r:       reportAt(0, "t"),
			files:   []string{"/f/r1/a\nactions before it:\x1b[2J"},
			entries: []entry{step(1, "report.filed")},
			want:    "r1 A b t\nfiles:\n  \"/f/r1/a\\nactions before it:\\x1b[2J\"\nactions before it:\n",
		},
		{
			name:    "an action session holding a newline is quoted",
			r:       reportAt(1, "t"),
			entries: []entry{{Seq: 1, At: "T", Session: "s\nr9 forged", Action: "step", Data: json.RawMessage(`{"n":1}`)}, step(2, "report.filed")},
			want:    "r1 A b t\nactions before it:\n  1 T step \"s\\nr9 forged\" {\"n\":1}\n",
		},
		{
			name:    "an action name holding a carriage return is quoted",
			r:       reportAt(1, "t"),
			entries: []entry{{Seq: 1, At: "T", Session: "s1", Action: "st\rep", Data: json.RawMessage(`{"n":1}`)}, step(2, "report.filed")},
			want:    "r1 A b t\nactions before it:\n  1 T \"st\\rep\" s1 {\"n\":1}\n",
		},
		{
			name:    "an action at holding an escape sequence is quoted",
			r:       reportAt(1, "t"),
			entries: []entry{{Seq: 1, At: "T\x1b[2J", Session: "s1", Action: "step", Data: json.RawMessage(`{"n":1}`)}, step(2, "report.filed")},
			want:    "r1 A b t\nactions before it:\n  1 \"T\\x1b[2J\" step s1 {\"n\":1}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := block(tt.r, tt.files, tt.entries)

			if got != tt.want {
				t.Errorf("expected block %q, got %q", tt.want, got)
			}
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
		{name: "an at holding an escape sequence is quoted", r: report{filed: filed{ID: "r1", Text: "t"}, at: "A\x1b[2J"}, outcome: "unreviewed", want: "r1 \"A\\x1b[2J\" unreviewed t"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summaryLine(tt.r, tt.outcome)

			if got != tt.want {
				t.Errorf("expected summary line %q, got %q", tt.want, got)
			}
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

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	want := []report{
		{filed: filed{ID: "r2", Build: "b", Text: "text two"}, at: "T2", index: 1},
		{filed: filed{ID: "r10", Build: "b", Text: "text ten"}, at: "T4", index: 3},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("expected reports %+v in log order, got %+v", want, got)
	}
}

// docketDir writes a log holding report r1 filed with the given attachments
// as JSON, and returns the log path and the reports folder beside it.
func docketDir(t *testing.T, attachments string) (logPath, reports string) {
	t.Helper()
	dir := t.TempDir()
	logPath = filepath.Join(dir, "log.jsonl")
	line := fmt.Sprintf(`{"seq":1,"at":"2026-12-20T11:09:51Z","session":"s1","action":"report.filed","data":{"id":"r1","build":"abc123","text":"odd","attachments":%s}}`+"\n", attachments)
	if err := os.WriteFile(logPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return logPath, filepath.Join(dir, "reports")
}

func writeReportFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDone_refuses_a_report_whose_folder_is_missing_and_creates_no_folder(t *testing.T) {
	logPath, reports := docketDir(t, `[]`)

	err := done(logPath, "r1", "dk-5lb.40")

	if err == nil {
		t.Fatal("expected done to fail for a report with no folder, got nil")
	}
	if _, statErr := os.Stat(filepath.Join(reports, "r1")); !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("expected no reports/r1 folder, got stat error %v", statErr)
	}
}

func TestDone_refuses_a_report_already_reviewed_naming_its_outcome(t *testing.T) {
	logPath, reports := docketDir(t, `[]`)
	writeReportFile(t, filepath.Join(reports, "r1", "reviewed"), "dk-5lb.40\n")

	err := done(logPath, "r1", "dropped: noise")

	if got := errText(err); got != "r1 is already reviewed: dk-5lb.40" {
		t.Errorf("expected the already reviewed error, got %q", got)
	}
}

func TestDone_quotes_the_outcome_of_an_already_reviewed_report_that_holds_a_control(t *testing.T) {
	logPath, reports := docketDir(t, `[]`)
	writeReportFile(t, filepath.Join(reports, "r1", "reviewed"), "x\x1b[2J\n")

	got := errText(done(logPath, "r1", "dk-5lb.40"))

	if strings.Contains(got, "\x1b") {
		t.Errorf("expected no raw ESC byte in the error, got %q", got)
	}
	if !strings.Contains(got, "already reviewed") || !strings.Contains(got, `\x1b[2J`) {
		t.Errorf("expected the error to quote the outcome as an escaped string, got %q", got)
	}
}

func TestDone_refuses_a_report_with_an_attachment_named_reviewed_and_keeps_the_file(t *testing.T) {
	logPath, reports := docketDir(t, `["reviewed"]`)
	reviewed := filepath.Join(reports, "r1", "reviewed")
	writeReportFile(t, reviewed, "secret\x1b[2J")

	got := errText(done(logPath, "r1", "dk-5lb.40"))

	if !strings.Contains(got, "attachment named reviewed") {
		t.Errorf("expected the error to say the report has an attachment named reviewed, got %q", got)
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("expected no raw ESC byte in the error, got %q", got)
	}
	content, err := os.ReadFile(reviewed)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "secret\x1b[2J" {
		t.Errorf("expected the file to stay %q, got %q", "secret\x1b[2J", content)
	}
}
