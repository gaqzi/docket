// TestBoard_carries_the_fields_a_units_standing_adds pins the JSON names the
// page reads them by, a row per standing.
//
// Black-box budget: the dispatcher's working record is the happy path of the
// work boundary. The unhappy path, a record whose first line is not version 1,
// is the second. Parsing, ordering and globbing are rules of internal/work.
// A line without a colon is reported on stderr and counted, the test the
// owner's ruling dk-5rx asks for. Each rule of that report adds one test: a
// line is reported once however often it rescans, again when its text changes,
// again when its line number changes, and again for the same text in another
// record; a blank line is not reported; a control character in the record path
// is escaped so one report stays one line.

package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/server"
)

type boardUnit struct {
	Unit     string `json:"unit"`
	Project  string `json:"project"`
	Title    string `json:"title"`
	Standing string `json:"standing"`
	Step     string `json:"step"`
}

// syncBuffer is a writer the server and the test may use from two goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func startWithSessions(t *testing.T, sessions string) *httptest.Server {
	t.Helper()
	srv, _ := startWithSessionsAndStderr(t, sessions, nil)
	return srv
}

func startWithSessionsAndStderr(t *testing.T, sessions string, stderr io.Writer) (*httptest.Server, *failingLog) {
	t.Helper()
	l, err := log.Open(filepath.Join(t.TempDir(), "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	fl := &failingLog{Log: l}
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.New(server.Options{Log: fl, URL: docketURL, ReportsDir: filepath.Join(t.TempDir(), "reports"),
		Build: reportBuild, Addresses: []string{srv.Listener.Addr().String()}, SessionsDir: sessions, Stderr: stderr})
	if err != nil {
		t.Fatalf("expected the server to start: %v", err)
	}
	srv.Config.Handler = h
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, fl
}

func liveSession(t *testing.T, sessions, cwd string) {
	t.Helper()
	pid := strconv.Itoa(os.Getpid())
	body := `{"pid":` + pid + `,"sessionId":"s-live","cwd":"` + cwd + `"}`
	if err := os.WriteFile(filepath.Join(sessions, pid+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// liveRecord names the session liveSession writes, so a record is not stopped.
var liveRecord = "session: s-live\nsession pid: " + strconv.Itoa(os.Getpid()) + "\n"

func writeRecord(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func boardUnits(t *testing.T, srv *httptest.Server) json.RawMessage {
	t.Helper()
	res, err := srv.Client().Get(srv.URL + "/api/board")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var board struct {
		Units json.RawMessage `json:"units"`
	}
	if err := json.NewDecoder(res.Body).Decode(&board); err != nil {
		t.Fatal(err)
	}
	return board.Units
}

func TestBoard_lists_a_dispatchers_working_record_as_a_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".claude/worktrees/dk-9-x/.dispatch/dk-9-x/work-status/dk-9"),
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/docket\ntitle: Style guide\nstep: review round 2\n"+liveRecord)
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []boardUnit
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []boardUnit{{Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "review round 2"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the working unit on the board\nwant %#v\ngot  %#v", want, got)
	}
}

func TestBoard_leaves_out_a_record_whose_first_line_is_version_2_and_lists_units_as_an_empty_list(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-8-y/work-status/dk-8"), "version: 2\nstanding: working\nproject: /p/docket\n")
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-7-z/work-status/dk-7"),
		"version: 1\nunit: dk-7\nstanding: working\nproject: /p/docket\ntitle: Seven\nstep: reading\n"+liveRecord)
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []boardUnit
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []boardUnit{{Unit: "dk-7", Project: "docket", Title: "Seven", Standing: "working", Step: "reading"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected only the version 1 unit, with the version 2 record left out\nwant %#v\ngot  %#v", want, got)
	}
}

func TestBoard_rescans_the_work_records_only_after_three_seconds(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	srv := startWithSessions(t, sessions)
	if first := boardUnits(t, srv); string(first) != "[]" {
		t.Fatalf("expected no units before any record, got %s", first)
	}
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-6-w/work-status/dk-6"),
		"version: 1\nunit: dk-6\nstanding: working\nproject: /p/docket\ntitle: Six\nstep: reading\n"+liveRecord)

	soon := boardUnits(t, srv)
	time.Sleep(3200 * time.Millisecond)
	later := boardUnits(t, srv)

	if string(soon) != "[]" {
		t.Fatalf("expected the new record to stay hidden within 3 s of the last scan, got %s", soon)
	}
	var got []boardUnit
	if err := json.Unmarshal(later, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", later, err)
	}
	want := []boardUnit{{Unit: "dk-6", Project: "docket", Title: "Six", Standing: "working", Step: "reading"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the new record after 3 s\nwant %#v\ngot  %#v", want, got)
	}
}

func metricsBody(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	res, err := srv.Client().Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func requireMetricLine(t *testing.T, body, want string) {
	t.Helper()
	for _, l := range strings.Split(body, "\n") {
		if l == want {
			return
		}
	}
	t.Fatalf("expected a line %q in\n%s", want, body)
}

func colonlessRecordPath(cwd string) string {
	return filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
}

func TestBoard_reports_a_record_line_with_no_colon_on_stderr_and_in_metrics_and_lists_the_unit(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	raw := boardUnits(t, srv)

	var got []boardUnit
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	type unitTitle struct{ Unit, Title string }
	var gotTitles []unitTitle
	for _, u := range got {
		gotTitles = append(gotTitles, unitTitle{u.Unit, u.Title})
	}
	wantTitles := []unitTitle{{Unit: "dk-9", Title: "Style guide"}}
	if !reflect.DeepEqual(wantTitles, gotTitles) {
		t.Fatalf("expected the rest of the record to be read\nwant %#v\ngot  %#v", wantTitles, gotTitles)
	}
	wantReport := "work-status record " + path + " line 3 has no colon: \"standing working\"\n"
	if stderr.String() != wantReport {
		t.Fatalf("expected the stderr report\nwant %q\ngot  %q", wantReport, stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 1")
}

func TestBoard_reports_the_same_colonless_line_once_however_often_it_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-8"),
		"version: 1\nunit: dk-8\nstanding: working\ntitle: Other\n"+liveRecord)
	time.Sleep(3200 * time.Millisecond)

	rescanned := boardUnits(t, srv)

	if !strings.Contains(string(rescanned), "Other") {
		t.Fatalf("expected the second load to rescan and list the new record, got %s", rescanned)
	}
	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n"
	if stderr.String() != want {
		t.Fatalf("expected the line reported once\nwant %q\ngot  %q", want, stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 1")
}

func TestBoard_reports_the_same_colonless_line_again_in_another_record(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	retryPath := filepath.Join(cwd, ".dispatch/run2/work-status/dk-9")
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, retryPath, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	time.Sleep(3200 * time.Millisecond)

	boardUnits(t, srv)

	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + retryPath + " line 3 has no colon: \"standing working\"\n"
	if stderr.String() != want {
		t.Fatalf("expected one report per record path\nwant %q\ngot  %q", want, stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 2")
}

func TestBoard_reports_the_colonless_line_of_the_older_record_of_a_unit_that_a_newer_record_hides(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	older := filepath.Join(cwd, ".dispatch/run1/work-status/dk-1")
	newer := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	writeRecord(t, older, "version: 1\nunit: dk-1\nproject: /p/docket\nstanding working\ntitle: Style guide\n")
	writeRecord(t, newer, "version: 1\nunit: dk-1\nproject: /p/docket\nstanding: working\ntitle: Style guide\n")
	olderTime := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	newerTime := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	if err := os.Chtimes(older, olderTime, olderTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, newerTime, newerTime); err != nil {
		t.Fatal(err)
	}
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	want := "work-status record " + older + " line 4 has no colon: \"standing working\"\n"
	if stderr.String() != want {
		t.Fatalf("expected the older record's line reported once\nwant %q\ngot  %q", want, stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 1")
}

func TestBoard_escapes_control_characters_in_the_record_path_of_a_report(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9\nx\x1b[31m\u2028")
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	want := "work-status record " + cwd + `/.dispatch/run1/work-status/dk-9\nx\x1b[31m\u2028` + " line 3 has no colon: \"standing working\"\n"
	if stderr.String() != want {
		t.Fatalf("expected the path escaped on one line\nwant %q\ngot  %q", want, stderr.String())
	}
}

func TestBoard_reports_a_colonless_line_again_when_its_text_changes_between_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding done\ntitle: Style guide\n")
	time.Sleep(3200 * time.Millisecond)

	boardUnits(t, srv)

	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + path + " line 3 has no colon: \"standing done\"\n"
	if stderr.String() != want {
		t.Fatalf("expected both texts reported once each\nwant %q\ngot  %q", want, stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 2")
}

func TestBoard_reports_a_colonless_line_again_when_its_line_number_changes_between_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstep: reading\nstanding working\ntitle: Style guide\n")
	time.Sleep(3200 * time.Millisecond)

	boardUnits(t, srv)

	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + path + " line 4 has no colon: \"standing working\"\n"
	if stderr.String() != want {
		t.Fatalf("expected the line reported once at each line number\nwant %q\ngot  %q", want, stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 2")
}

func TestBoard_does_not_report_a_blank_line_in_a_record(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, colonlessRecordPath(cwd), "version: 1\nunit: dk-9\n\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	if stderr.String() != "" {
		t.Fatalf("expected nothing on stderr for a blank line, got %q", stderr.String())
	}
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 0")
}

func secondSession(t *testing.T, sessions, cwd string) {
	t.Helper()
	writeRecord(t, filepath.Join(sessions, "s2.json"), `{"pid":1,"sessionId":"s2","cwd":"`+cwd+`"}`)
}

func TestBoard_lists_a_unit_once_and_logs_one_status_line_when_a_main_checkout_session_and_a_worktree_session_reach_its_record(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	worktree := filepath.Join(cwd, ".claude/worktrees/w")
	liveSession(t, sessions, cwd)
	secondSession(t, sessions, worktree)
	writeRecord(t, filepath.Join(worktree, ".dispatch/run1/work-status/dk-1"),
		unitRecord("dk-1", "/p/docket", "standing: working\ntitle: Style guide\n"))
	srv, l := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), sessions)

	raw := boardUnits(t, srv)

	var got []boardUnit
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []boardUnit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected dk-1 once on the board\nwant %#v\ngot  %#v", want, got)
	}
	wantLines := []statusLine{{"s-live", map[string]string{"unit": "dk-1", "project": "/p/docket", "standing": "working"}}}
	requireStatusLines(t, wantLines, statusLines(t, l), "one status line for dk-1")
}

func TestBoard_lists_the_record_modified_last_when_two_records_hold_one_unit(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	older := filepath.Join(cwd, ".claude/worktrees/w/.dispatch/run1/work-status/dk-1")
	newer := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	writeRecord(t, older, unitRecord("dk-1", "/p/docket", "standing: working\ntitle: Style guide\n"))
	writeRecord(t, newer, unitRecord("dk-1", "/p/docket", "standing: done\ntitle: Style guide\n"))
	if err := os.Chtimes(older, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newer, time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []boardUnit
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []boardUnit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "done"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected dk-1 once, in the standing of the record modified last\nwant %#v\ngot  %#v", want, got)
	}
}

func TestBoard_lists_one_unit_name_of_two_projects_as_two_units(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-1"),
		unitRecord("dk-1", "/p/docket", "standing: working\ntitle: Style guide\n"))
	writeRecord(t, filepath.Join(cwd, ".dispatch/run3/work-status/dk-1"),
		unitRecord("dk-1", "/p/shop", "standing: working\ntitle: Cart\n"))
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []boardUnit
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []boardUnit{
		{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working"},
		{Unit: "dk-1", Project: "shop", Title: "Cart", Standing: "working"},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected dk-1 of each project\nwant %#v\ngot  %#v", want, got)
	}
}

func TestBoard_carries_a_units_session_id_and_the_name_of_its_session_file(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := strconv.Itoa(os.Getpid())
	writeRecord(t, filepath.Join(sessions, pid+".json"),
		`{"pid":`+pid+`,"sessionId":"s-live","name":"Docket main","cwd":"`+cwd+`"}`)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n"+liveRecord)
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []map[string]any{{"unit": "dk-9", "project": "docket", "title": "T", "standing": "working", "step": "s",
		"session": "s-live", "sessionName": "Docket main"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the unit to carry session and sessionName\nwant %#v\ngot  %#v", want, got)
	}
}

func TestBoard_carries_session_and_sessionName_as_empty_strings_for_a_record_naming_no_session(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n")
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
	}
	want := []map[string]any{{"unit": "dk-9", "project": "docket", "title": "T", "standing": "working", "step": "s",
		"stopped": true, "session": "", "sessionName": ""}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected session and sessionName present as empty strings\nwant %#v\ngot  %#v", want, got)
	}
}

func TestBoard_carries_the_fields_a_units_standing_adds(t *testing.T) {
	tests := []struct {
		name   string
		record string
		want   map[string]any
	}{
		{
			name:   "a blocked unit says what it waits on, until when and why",
			record: "standing: blocked\nwaiting on: 2026-12-18T14:30:00+01:00\nwhy: usage pause\n",
			want: map[string]any{"standing": "blocked", "waitingOn": "2026-12-18T14:30:00+01:00", "until": "14:30",
				"why": "usage pause"},
		},
		{
			name:   "a landed unit lists its leftovers that are not on main",
			record: "standing: landed\nleftover: dk-9-x on main\nleftover: dk-9-y not on main\n",
			want:   map[string]any{"standing": "landed", "leftovers": []any{"dk-9-y not on main"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions, cwd := t.TempDir(), t.TempDir()
			liveSession(t, sessions, cwd)
			writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
				unitRecord("dk-9", "/p/docket", "title: T\nstep: s\n"+tt.record))
			srv := startWithSessions(t, sessions)
			want := map[string]any{"unit": "dk-9", "project": "docket", "title": "T", "step": "s",
				"session": "s-live", "sessionName": ""}
			maps.Copy(want, tt.want)

			raw := boardUnits(t, srv)

			var got []map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("expected units to be a JSON list, got %s: %v", raw, err)
			}
			if !reflect.DeepEqual([]map[string]any{want}, got) {
				t.Fatalf("expected the unit with its standing's fields\nwant %#v\ngot  %#v", want, got)
			}
		})
	}
}
