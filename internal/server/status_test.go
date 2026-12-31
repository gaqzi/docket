// Black-box budget: the first sight of a unit is the happy path of the status
// line, a restart on the same log is the unhappy path. A standing change, a
// step-only change and two projects sharing a unit id each add one test; the
// compare rule itself is a table in internal/work.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

type statusLine struct {
	Session string
	Data    map[string]string
}

func startOnLog(t *testing.T, logPath, sessions string) (*httptest.Server, *log.Log) {
	t.Helper()
	return startOnLogClocked(t, &testClock{}, logPath, sessions)
}

// startOnLogClocked is startOnLog for a test that moves the server's clock.
func startOnLogClocked(t *testing.T, clk *testClock, logPath, sessions string) (*httptest.Server, *log.Log) {
	t.Helper()
	l, err := log.Open(logPath, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(l, clk, docketURL, filepath.Join(t.TempDir(), "reports"), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), server.WithSessionsDir(sessions))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	return srv, l
}

func statusLines(t *testing.T, l *log.Log) []statusLine {
	t.Helper()
	var got []statusLine
	for _, line := range l.Lines() {
		if line.Action != "status" {
			continue
		}
		var data map[string]string
		require.NoError(t, json.Unmarshal(line.Data, &data), "expected status data to be a JSON object of strings, got %s", line.Data)
		got = append(got, statusLine{Session: line.Session, Data: data})
	}
	return got
}

func unitRecord(unit, project, fields string) string {
	return "version: 1\nunit: " + unit + "\nproject: " + project + "\n" + fields + liveRecord
}

func TestBoard_logs_one_status_line_on_the_first_sight_of_a_unit(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"),
		unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: build\n"))
	srv, l := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), sessions)

	boardUnits(t, srv)

	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}}}
	require.Equal(t, want, statusLines(t, l), "expected one status line for the first sight, with no why")
}

func TestBoard_logs_a_status_line_for_each_of_two_projects_holding_the_same_unit_id(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), unitRecord("dk-9", "/p/docket", "standing: working\n"))
	writeRecord(t, filepath.Join(cwd, ".dispatch/b/work-status/dk-9"), unitRecord("dk-9", "/p/other", "standing: working\n"))
	srv, l := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), sessions)

	boardUnits(t, srv)

	want := []statusLine{
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working"}},
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/other", "standing": "working"}},
	}
	require.Equal(t, want, statusLines(t, l), "expected one status line per project, in project order")
}

func TestBoard_logs_one_status_line_when_a_unit_changes_standing(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: build\n"))
	clk := &testClock{}
	srv, l := startOnLogClocked(t, clk, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: blocked\nstate: waiting on the human\nwaiting on: human\nwhy: 1 question\n"))

	clk.advance(pastScanAge)
	boardUnits(t, srv)

	want := []statusLine{
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}},
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "blocked", "state": "waiting on the human", "why": "1 question"}},
	}
	require.Equal(t, want, statusLines(t, l), "expected a second line for the standing change")
}

func TestBoard_logs_no_status_line_when_only_the_step_changes(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: build\n"))
	clk := &testClock{}
	srv, l := startOnLogClocked(t, clk, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: review round 1\n"))

	clk.advance(pastScanAge)
	raw := boardUnits(t, srv)

	var got []boardUnit
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	require.Equal(t, []boardUnit{{Unit: "dk-9", Project: "docket", Standing: "working", Step: "review round 1"}}, got, "expected the second load to rescan and show the new step")
	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}}}
	require.Equal(t, want, statusLines(t, l), "expected only the first line, none for the step change")
}

func TestBoard_logs_no_status_line_after_a_restart_with_the_record_unchanged(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"),
		unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\n"))
	logPath := filepath.Join(t.TempDir(), "log.jsonl")
	first, _ := startOnLog(t, logPath, sessions)
	boardUnits(t, first)
	first.Close()

	second, l := startOnLog(t, logPath, sessions)
	got := boardUnitNames(t, second)

	require.Equal(t, []string{"dk-9"}, got, "expected the restarted server to scan and list the unit")
	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}}}
	require.Equal(t, want, statusLines(t, l), "expected the first run's line only, none after the restart")
}

func TestBoard_logs_a_landed_status_line_for_a_unit_the_board_drops(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: done\nstate: ready to land\n"))
	clk := &testClock{}
	srv, l := startOnLogClocked(t, clk, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: landed\n"))

	clk.advance(pastScanAge)
	units := boardUnits(t, srv)

	want := []statusLine{
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "done", "state": "ready to land"}},
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "landed"}},
	}
	require.Equal(t, want, statusLines(t, l), "expected a second line for the landing, though the board drops the unit")
	require.NotContains(t, string(units), "dk-9", "expected the board not to list the landed unit with no leftovers")
}

func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=NONE")
	require.NoError(t, cmd.Run(), "setup: run a process that ends")
	return cmd.Process.Pid
}

func TestBoard_lists_a_stopped_unit_of_a_remembered_project_after_a_restart_with_no_live_session(t *testing.T) {
	t.Parallel()
	sessions, project := t.TempDir(), t.TempDir()
	dead := strconv.Itoa(deadPID(t))
	writeRecord(t, filepath.Join(project, ".dispatch/dk-9-x/work-status/dk-9"),
		"version: 1\nunit: dk-9\nproject: "+project+"\nstanding: working\nstate: running\nsession: s-dead\nsession pid: "+dead+"\n")
	logPath := filepath.Join(t.TempDir(), "log.jsonl")
	l, err := log.Open(logPath, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	_, err = l.Append("s-dead", "status", map[string]string{"unit": "dk-9", "project": project, "standing": "working", "state": "running"})
	require.NoError(t, err, "setup: log the earlier status line")
	srv, _ := startOnLog(t, logPath, sessions)

	raw := boardUnits(t, srv)

	var got []struct {
		Unit    string `json:"unit"`
		Stopped bool   `json:"stopped"`
	}
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []struct {
		Unit    string `json:"unit"`
		Stopped bool   `json:"stopped"`
	}{{Unit: "dk-9", Stopped: true}}
	require.Equal(t, want, got, "expected dk-9 listed as stopped from the remembered project")
}

func TestBoard_keeps_listing_a_unit_as_stopped_when_its_last_session_ends_while_the_server_runs(t *testing.T) {
	t.Parallel()
	sessions, project := t.TempDir(), t.TempDir()
	liveSession(t, sessions, project)
	path := filepath.Join(project, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", project, "standing: working\nstate: running\n"))
	clk := &testClock{}
	srv, _ := startOnLogClocked(t, clk, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	require.NoError(t, os.Remove(filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")), "setup: end the session")
	writeRecord(t, path, "version: 1\nunit: dk-9\nproject: "+project+"\nstanding: working\nstate: running\nsession: s-live\nsession pid: "+strconv.Itoa(deadPID(t))+"\n")

	clk.advance(pastScanAge)
	raw := boardUnits(t, srv)

	type unit struct {
		Unit    string `json:"unit"`
		Stopped bool   `json:"stopped"`
	}
	var got []unit
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	require.Equal(t, []unit{{Unit: "dk-9", Stopped: true}}, got, "expected dk-9 still listed, now stopped, after its last session ended")
}

func boardUnitNames(t *testing.T, srv *httptest.Server) []string {
	t.Helper()
	var units []struct {
		Unit string `json:"unit"`
	}
	raw := boardUnits(t, srv)
	require.NoError(t, json.Unmarshal(raw, &units), "expected units to be a JSON list, got %s", raw)
	names := []string{}
	for _, u := range units {
		names = append(names, u.Unit)
	}
	return names
}

func TestBoard_does_not_remember_a_project_that_is_not_an_ancestor_of_its_record(t *testing.T) {
	t.Parallel()
	sessions, cwd, elsewhere := t.TempDir(), t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), unitRecord("dk-9", elsewhere, "standing: working\n"))
	writeRecord(t, filepath.Join(elsewhere, ".dispatch/a/work-status/dk-decoy"),
		"version: 1\nunit: dk-decoy\nproject: "+elsewhere+"\nstanding: working\nsession: s-gone\nsession pid: "+strconv.Itoa(deadPID(t))+"\n")
	logPath := filepath.Join(t.TempDir(), "log.jsonl")
	first, _ := startOnLog(t, logPath, sessions)
	boardUnits(t, first)
	first.Close()

	second, l := startOnLog(t, logPath, sessions)
	got := boardUnitNames(t, second)

	require.Equal(t, []string{"dk-9"}, got, "expected only the record under the session's directory, not the decoy of the foreign project")
	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": elsewhere, "standing": "working"}}}
	require.Equal(t, want, statusLines(t, l), "expected the status line to carry the project exactly as the record gave it")
}

func TestBoard_remembers_nothing_for_a_record_with_no_project_line(t *testing.T) {
	sessions, cwd, here := t.TempDir(), t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), "version: 1\nunit: dk-9\nstanding: working\n"+liveRecord)
	writeRecord(t, filepath.Join(here, ".dispatch/a/work-status/dk-decoy"), "version: 1\nunit: dk-decoy\nstanding: working\n"+liveRecord)
	t.Chdir(here)
	logPath := filepath.Join(t.TempDir(), "log.jsonl")
	first, _ := startOnLog(t, logPath, sessions)
	boardUnits(t, first)
	first.Close()

	second, l := startOnLog(t, logPath, sessions)
	got := boardUnitNames(t, second)

	require.Equal(t, []string{"dk-9"}, got, "expected only the record under the session's directory, not the decoy in the process's directory")
	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "standing": "working"}}}
	require.Equal(t, want, statusLines(t, l), "expected the status line to leave out the project the record lacks")
}
