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
)

func requireEqual(t *testing.T, want, got any, msg string) {
	t.Helper()
	wj, _ := json.Marshal(want)
	gj, _ := json.Marshal(got)
	if !bytes.Equal(wj, gj) {
		t.Fatalf("expected %s\nwant %s\ngot  %s", msg, wj, gj)
	}
}

func logPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "log.jsonl")
}

func rawLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func TestOpen_creates_a_missing_file_and_holds_no_lines(t *testing.T) {
	path := logPath(t)

	l, err := log.Open(path)

	if err != nil {
		t.Fatalf("expected Open on a missing file to succeed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected Open to create the log file: %v", err)
	}
	if got := len(l.Lines()); got != 0 {
		t.Fatalf("expected no lines in a new log, got %d", got)
	}
}

func TestOpen_names_the_line_number_of_an_unreadable_line(t *testing.T) {
	path := logPath(t)
	good := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b1"}}`
	if err := os.WriteFile(path, []byte(good+"\nnot json\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := log.Open(path)

	if err == nil || !strings.HasPrefix(err.Error(), "cannot read log line 2: ") {
		t.Fatalf("expected error beginning %q, got %v", "cannot read log line 2: ", err)
	}
}

func TestLog_Append_writes_one_flushed_json_line_per_call_and_never_rewrites(t *testing.T) {
	path := logPath(t)
	l, err := log.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	first, err := l.Append("s1", "asks.posted", map[string]string{"source": "story-1"})
	if err != nil {
		t.Fatal(err)
	}
	afterFirst, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := l.Append("p1", "card.answered", map[string]string{"card": "c1"})
	if err != nil {
		t.Fatal(err)
	}
	afterSecond, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	type wireLine struct {
		Seq     int             `json:"seq"`
		At      string          `json:"at"`
		Session string          `json:"session"`
		Action  string          `json:"action"`
		Data    json.RawMessage `json:"data"`
	}
	var got []wireLine
	for _, raw := range rawLines(t, path) {
		var w wireLine
		if err := json.Unmarshal([]byte(raw), &w); err != nil {
			t.Fatalf("expected each line to be one JSON object: %v", err)
		}
		at, err := time.Parse(time.RFC3339, w.At)
		if err != nil || !strings.HasSuffix(w.At, "Z") || at.Location() != time.UTC {
			t.Fatalf("expected at in RFC 3339 UTC, got %q (%v)", w.At, err)
		}
		w.At = ""
		got = append(got, w)
	}
	want := []wireLine{
		{Seq: 1, Session: "s1", Action: "asks.posted", Data: json.RawMessage(`{"source":"story-1"}`)},
		{Seq: 2, Session: "p1", Action: "card.answered", Data: json.RawMessage(`{"card":"c1"}`)},
	}
	requireEqual(t, want, got, "two lines, seq 1 and 2, in append order")
	if first.Seq != 1 || second.Seq != 2 {
		t.Fatalf("expected Append to return seq 1 then 2, got %d and %d", first.Seq, second.Seq)
	}
	if !bytes.HasPrefix(afterSecond, afterFirst) {
		t.Fatalf("expected the second append to leave the first line as it was\nfirst  %q\nsecond %q", afterFirst, afterSecond)
	}
}

func TestOpen_reads_back_the_lines_and_seq_continues(t *testing.T) {
	path := logPath(t)
	l, err := log.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append("s1", "asks.posted", map[string]string{"source": "story-1"}); err != nil {
		t.Fatal(err)
	}

	reopened, err := log.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	next, err := reopened.Append("p1", "card.answered", map[string]string{"card": "c1"})
	if err != nil {
		t.Fatal(err)
	}

	lines := reopened.Lines()
	if len(lines) != 2 || lines[0].Seq != 1 || lines[0].Session != "s1" || lines[0].Action != "asks.posted" {
		t.Fatalf("expected the first line to be read back, got %+v", lines)
	}
	requireEqual(t, `{"source":"story-1"}`, string(lines[0].Data), "the first line's data read back")
	if next.Seq != 2 {
		t.Fatalf("expected seq to continue at 2 after reopening, got %d", next.Seq)
	}
}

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
	n, _ := f.File.Write(p[:len(p)/2])
	return n, errors.New("disk full")
}

func (f *flakyFile) Sync() error {
	if f.failSync {
		return errors.New("sync failed")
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
			flaky := &flakyFile{}
			l, err := log.Open(path, log.WithFileWrapper(func(f log.File) log.File {
				flaky.File = f
				return flaky
			}))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := l.Append("s1", "batch.claimed", map[string]string{"batch": "b1"}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			tt.fail(flaky)

			_, failed := l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})
			flaky.failWrite, flaky.failSync = false, false
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			retried, retryErr := l.Append("s1", "batch.claimed", map[string]string{"batch": "b2"})
			reopened, reopenErr := log.Open(path)

			if failed == nil {
				t.Fatal("expected Append to return an error when the write fails")
			}
			requireEqual(t, string(before), string(after), "the file bytes as before the failed Append")
			if retryErr != nil {
				t.Fatalf("expected the next Append to succeed: %v", retryErr)
			}
			requireEqual(t, 2, retried.Seq, "the retried line to take seq 2")
			if reopenErr != nil {
				t.Fatalf("expected the file to reopen: %v", reopenErr)
			}
			requireEqual(t, 2, len(reopened.Lines()), "two lines after reopening")
		})
	}
}
