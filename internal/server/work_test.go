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
// is escaped so one report stays one line, checked in the same test for the
// incomplete-group report below. A progress value that cannot be read
// is reported and counted the same way, one test. One more covers how that
// report is wired: two values in one record count two, and are not reported or
// counted again when it rescans. Which values are refused, and in what order,
// are cases of internal/work. A progress group that lacks a required line is
// reported and counted, one test. One more covers how that report is wired: it
// is made once for each record and set of missing lines, so two records lacking
// the same lines count two; it is not repeated when the record is rescanned, is
// made again when the set changes, and is not made again for a set already
// reported, even after the record was whole. Which groups are reported, and how
// the missing keys are named, are cases of internal/work. The shell of /work is
// one more test.

package server_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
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
	return startClocked(t, &testClock{}, sessions, stderr)
}

// startClocked is startWithSessionsAndStderr for a test that moves the
// server's clock.
func startClocked(t *testing.T, clk *testClock, sessions string, stderr io.Writer) (*httptest.Server, *failingLog) {
	t.Helper()
	l, err := log.Open(filepath.Join(t.TempDir(), "log.jsonl"), logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(fl, clk, docketURL, filepath.Join(t.TempDir(), "reports"), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), server.WithSessionsDir(sessions), server.WithStderr(stderr))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	return srv, fl
}

func liveSession(t *testing.T, sessions, cwd string) {
	t.Helper()
	pid := strconv.Itoa(os.Getpid())
	body := `{"pid":` + pid + `,"sessionId":"s-live","cwd":"` + cwd + `"}`
	require.NoError(t, os.WriteFile(filepath.Join(sessions, pid+".json"), []byte(body), 0o644), "setup: write the session file")
}

// liveRecord names the session liveSession writes, so a record is not stopped.
var liveRecord = "session: s-live\nsession pid: " + strconv.Itoa(os.Getpid()) + "\n"

func writeRecord(t *testing.T, path, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755), "setup: make the folder of %s", path)
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644), "setup: write %s", path)
}

func boardUnits(t *testing.T, srv *httptest.Server) jsontext.Value {
	t.Helper()
	res, err := srv.Client().Get(srv.URL + "/api/snapshot")
	require.NoError(t, err, "expected GET /api/snapshot to be answered")
	defer func() { _ = res.Body.Close() }()
	var board struct {
		Units jsontext.Value `json:"units"`
	}
	require.NoError(t, json.UnmarshalRead(res.Body, &board), "expected a JSON board")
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
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []boardUnit{{Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "review round 2"}}
	require.Equal(t, want, got, "expected the working unit on the board")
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
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []boardUnit{{Unit: "dk-7", Project: "docket", Title: "Seven", Standing: "working", Step: "reading"}}
	require.Equal(t, want, got, "expected only the version 1 unit, with the version 2 record left out")
}

func TestBoard_rescans_the_work_records_only_after_three_seconds(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, nil)
	// The first scan takes 10 s, so the age counts from its end.
	clk.slowNext(10 * time.Second)
	first := boardUnits(t, srv)
	require.Equal(t, "[]", string(first), "expected no units before any record")
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-6-w/work-status/dk-6"),
		"version: 1\nunit: dk-6\nstanding: working\nproject: /p/docket\ntitle: Six\nstep: reading\n"+liveRecord)

	clk.advance(3 * time.Second)
	atLimit := boardUnits(t, srv)
	clk.advance(time.Nanosecond)
	later := boardUnits(t, srv)

	require.Equal(t, "[]", string(atLimit), "expected the new record to stay hidden 3 s after the last scan ended")
	var got []boardUnit
	require.NoError(t, json.Unmarshal(later, &got), "expected units to be a JSON list, got %s", later)
	want := []boardUnit{{Unit: "dk-6", Project: "docket", Title: "Six", Standing: "working", Step: "reading"}}
	require.Equal(t, want, got, "expected the new record 1 ns later")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_scan_seconds_sum 10")
}

func metricsBody(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	res, err := srv.Client().Get(srv.URL + "/metrics")
	require.NoError(t, err, "expected GET /metrics to be answered")
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected the metrics to be read")
	return string(b)
}

func requireMetricLine(t *testing.T, body, want string) {
	t.Helper()
	require.Contains(t, strings.Split(body, "\n"), want, "expected a line %q in\n%s", want, body)
}

func colonlessRecordPath(cwd string) string {
	return filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
}

type unitTitle struct{ Unit, Title string }

func unitTitles(units []boardUnit) []unitTitle {
	var titles []unitTitle
	for _, u := range units {
		titles = append(titles, unitTitle{u.Unit, u.Title})
	}
	return titles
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
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	require.Equal(t, []unitTitle{{Unit: "dk-9", Title: "Style guide"}}, unitTitles(got), "expected the rest of the record to be read")
	require.Equal(t, "work-status record "+path+" line 3 has no colon: \"standing working\"\n", stderr.String(), "expected the stderr report")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 1")
}

func TestBoard_reports_the_same_colonless_line_once_however_often_it_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-8"),
		"version: 1\nunit: dk-8\nstanding: working\ntitle: Other\n"+liveRecord)
	clk.advance(pastScanAge)

	rescanned := boardUnits(t, srv)

	require.Contains(t, string(rescanned), "Other", "expected the second load to rescan and list the new record")
	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n"
	require.Equal(t, want, stderr.String(), "expected the line reported once")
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
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, retryPath, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + retryPath + " line 3 has no colon: \"standing working\"\n"
	require.Equal(t, want, stderr.String(), "expected one report per record path")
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
	require.NoError(t, os.Chtimes(older, olderTime, olderTime), "setup: date the older record")
	require.NoError(t, os.Chtimes(newer, newerTime, newerTime), "setup: date the newer record")
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	want := "work-status record " + older + " line 4 has no colon: \"standing working\"\n"
	require.Equal(t, want, stderr.String(), "expected the older record's line reported once")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 1")
}

func TestBoard_escapes_control_characters_in_the_record_path_of_a_report(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9\nx\x1b[31m\u2028")
	writeRecord(t, path, strings.Replace(untimedRecord("worked: 7200\n"), "standing: working", "standing working", 1))
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	escaped := cwd + `/.dispatch/run1/work-status/dk-9\nx\x1b[31m\u2028`
	want := "work-status record " + escaped + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + escaped + " has an incomplete progress group, missing \"timed to\"\n"
	require.Equal(t, want, stderr.String(), "expected the path escaped on one line in each report")
}

func TestBoard_reports_a_colonless_line_again_when_its_text_changes_between_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding done\ntitle: Style guide\n")
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + path + " line 3 has no colon: \"standing done\"\n"
	require.Equal(t, want, stderr.String(), "expected both texts reported once each")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 2")
}

func TestBoard_reports_a_colonless_line_again_when_its_line_number_changes_between_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := colonlessRecordPath(cwd)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n")
	stderr := &syncBuffer{}
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, path, "version: 1\nunit: dk-9\nstep: reading\nstanding working\ntitle: Style guide\n")
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	want := "work-status record " + path + " line 3 has no colon: \"standing working\"\n" +
		"work-status record " + path + " line 4 has no colon: \"standing working\"\n"
	require.Equal(t, want, stderr.String(), "expected the line reported once at each line number")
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

	require.Empty(t, stderr.String(), "expected nothing on stderr for a blank line")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_lines_without_colon_total 0")
}

// progressValuesRecord is the record of unit dk-9 with a progress group whose lines 9
// and 10 are worked and waited.
func progressValuesRecord(worked, waited string) string {
	return "version: 1\nunit: dk-9\nstanding: working\ntitle: Style guide\n" +
		"stories: 4\nstories done: 1\nstarted: 2026-12-26T07:00:00Z\ntimed to: 2026-12-26T10:00:00Z\n" +
		worked + "\n" + waited + "\nstory times: 3000\n"
}

type unitProgress struct {
	Unit     string         `json:"unit"`
	Title    string         `json:"title"`
	Progress map[string]any `json:"progress"`
}

func TestBoard_reports_an_unreadable_progress_value_on_stderr_and_in_metrics_and_lists_the_unit_without_progress(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, path, progressValuesRecord("worked: ten", "waited: 1500"))
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	raw := boardUnits(t, srv)

	var got []unitProgress
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	require.Equal(t, []unitProgress{{Unit: "dk-9", Title: "Style guide"}}, got, "expected the unit with no progress")
	require.Equal(t, "work-status record "+path+" line 9 has a progress value docket cannot read: \"worked: ten\"\n",
		stderr.String(), "expected the stderr report")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_unreadable_progress_values_total 1")
}

func TestBoard_counts_each_unreadable_progress_value_of_a_record_once_however_often_it_rescans(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, path, progressValuesRecord("worked: ten", "waited: -5"))
	stderr := &syncBuffer{}
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	// Checked before the rescan too, so that counting once per scan cannot pass.
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_unreadable_progress_values_total 2")
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-8"),
		"version: 1\nunit: dk-8\nstanding: working\ntitle: Other\n"+liveRecord)
	clk.advance(pastScanAge)

	rescanned := boardUnits(t, srv)

	require.Contains(t, string(rescanned), "Other", "expected the second load to rescan and list the new record")
	want := []string{
		"work-status record " + path + " line 9 has a progress value docket cannot read: \"worked: ten\"",
		"work-status record " + path + " line 10 has a progress value docket cannot read: \"waited: -5\"",
	}
	got := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	require.ElementsMatch(t, want, got, "expected each value reported once")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_unreadable_progress_values_total 2")
}

// untimedRecord is the record of unit dk-9 whose progress group has no "timed to"
// line; worked is its "worked" line with the newline, or empty to leave it out.
func untimedRecord(worked string) string {
	return "version: 1\nunit: dk-9\nstanding: working\ntitle: Style guide\n" +
		"stories: 4\nstories done: 1\nstarted: 2026-12-26T07:00:00Z\n" +
		worked + "waited: 1500\nstory times: 3000\n"
}

func TestBoard_reports_an_incomplete_progress_group_on_stderr_and_in_metrics_and_lists_the_unit_without_progress(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, path, untimedRecord("worked: 7200\n"))
	stderr := &syncBuffer{}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	raw := boardUnits(t, srv)

	var got []unitProgress
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	require.Equal(t, []unitProgress{{Unit: "dk-9", Title: "Style guide"}}, got, "expected the unit with no progress")
	require.Equal(t, "work-status record "+path+" has an incomplete progress group, missing \"timed to\"\n",
		stderr.String(), "expected the stderr report")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_incomplete_progress_groups_total 1")
}

func TestBoard_reports_an_incomplete_progress_group_once_for_each_record_and_set_of_missing_lines(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	other := filepath.Join(cwd, ".dispatch/run1/work-status/dk-7")
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, other, strings.Replace(untimedRecord("worked: 7200\n"), "unit: dk-9", "unit: dk-7", 1))
	writeRecord(t, path, untimedRecord("worked: 7200\n"))
	stderr := &syncBuffer{}
	clk := &testClock{}
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-8"),
		"version: 1\nunit: dk-8\nstanding: working\ntitle: Other\n"+liveRecord)
	clk.advance(pastScanAge)

	rescanned := boardUnits(t, srv)

	require.Contains(t, string(rescanned), "Other", "expected the second load to rescan and list the new record")
	first := "work-status record " + other + " has an incomplete progress group, missing \"timed to\"\n" +
		"work-status record " + path + " has an incomplete progress group, missing \"timed to\"\n"
	require.Equal(t, first, stderr.String(), "expected each record's group reported once")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_incomplete_progress_groups_total 2")

	writeRecord(t, path, untimedRecord(""))
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	want := first + "work-status record " + path + " has an incomplete progress group, missing \"timed to\", \"worked\"\n"
	require.Equal(t, want, stderr.String(), "expected the group reported again with both missing lines")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_incomplete_progress_groups_total 3")

	writeRecord(t, path, progressValuesRecord("worked: 7200", "waited: 1500"))
	clk.advance(pastScanAge)
	boardUnits(t, srv)
	writeRecord(t, path, untimedRecord("worked: 7200\n"))
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	require.Equal(t, want, stderr.String(), "expected no new report for a set reported before the record was whole")
	requireMetricLine(t, metricsBody(t, srv), "docket_work_status_incomplete_progress_groups_total 3")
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
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []boardUnit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working"}}
	require.Equal(t, want, got, "expected dk-1 once on the board")
	wantLines := []statusLine{{"s-live", map[string]string{"unit": "dk-1", "project": "/p/docket", "standing": "working"}}}
	require.Equal(t, wantLines, statusLines(t, l), "expected one status line for dk-1")
}

func TestBoard_lists_the_record_modified_last_when_two_records_hold_one_unit(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	older := filepath.Join(cwd, ".claude/worktrees/w/.dispatch/run1/work-status/dk-1")
	newer := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	writeRecord(t, older, unitRecord("dk-1", "/p/docket", "standing: working\ntitle: Style guide\n"))
	writeRecord(t, newer, unitRecord("dk-1", "/p/docket", "standing: done\ntitle: Style guide\n"))
	require.NoError(t, os.Chtimes(older, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)), "setup: date the older record")
	require.NoError(t, os.Chtimes(newer, time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)), "setup: date the newer record")
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []boardUnit
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []boardUnit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "done"}}
	require.Equal(t, want, got, "expected dk-1 once, in the standing of the record modified last")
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
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []boardUnit{
		{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working"},
		{Unit: "dk-1", Project: "shop", Title: "Cart", Standing: "working"},
	}
	require.Equal(t, want, got, "expected dk-1 of each project")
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
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []map[string]any{{"unit": "dk-9", "project": "docket", "title": "T", "standing": "working", "step": "s",
		"session": "s-live", "sessionName": "Docket main"}}
	require.Equal(t, want, got, "expected the unit to carry session and sessionName")
}

func TestBoard_carries_session_and_sessionName_as_empty_strings_for_a_record_naming_no_session(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n")
	srv := startWithSessions(t, sessions)

	raw := boardUnits(t, srv)

	var got []map[string]any
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []map[string]any{{"unit": "dk-9", "project": "docket", "title": "T", "standing": "working", "step": "s",
		"stopped": true, "session": "", "sessionName": ""}}
	require.Equal(t, want, got, "expected session and sessionName present as empty strings")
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
			require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
			require.Equal(t, []map[string]any{want}, got, "expected the unit with its standing's fields")
		})
	}
}

func TestWork_the_page_at_work_is_the_board_shell_with_the_work_view(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.do("GET", "/work", "", "")

	require.Equal(t, 200, got.status, "expected the shell to be served at /work, got body %s", got.body)
	require.Equal(t, []bool{true, true}, []bool{pageFlag.MatchString(got.body), strings.Contains(got.body, `view: "work"`)}, "expected a page id and the work view in the flags of /work")
}
