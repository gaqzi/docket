// Black-box budget: the first sight of a unit is the happy path of the status
// line, a restart on the same log is the unhappy path. A standing change, a
// step-only change and two projects sharing a unit id each add one test; the
// compare rule itself is a table in internal/work.

package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/server"
)

type statusLine struct {
	Session string
	Data    map[string]string
}

func startOnLog(t *testing.T, logPath, sessions string) (*httptest.Server, *log.Log) {
	t.Helper()
	l, err := log.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.New(server.Options{Log: l, URL: docketURL, ReportsDir: filepath.Join(t.TempDir(), "reports"),
		Build: reportBuild, Addresses: []string{srv.Listener.Addr().String()}, SessionsDir: sessions})
	if err != nil {
		t.Fatalf("expected the server to start: %v", err)
	}
	srv.Config.Handler = h
	srv.Start()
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
		if err := json.Unmarshal(line.Data, &data); err != nil {
			t.Fatalf("expected status data to be a JSON object of strings, got %s: %v", line.Data, err)
		}
		got = append(got, statusLine{Session: line.Session, Data: data})
	}
	return got
}

func requireStatusLines(t *testing.T, want, got []statusLine, msg string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected %s\nwant %+v\ngot  %+v", msg, want, got)
	}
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
	requireStatusLines(t, want, statusLines(t, l), "one status line for the first sight, with no why")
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
	requireStatusLines(t, want, statusLines(t, l), "one status line per project, in project order")
}

func TestBoard_logs_one_status_line_when_a_unit_changes_standing(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: build\n"))
	srv, l := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: blocked\nstate: waiting on the human\nwaiting on: human\nwhy: 1 question\n"))

	time.Sleep(3200 * time.Millisecond)
	boardUnits(t, srv)

	want := []statusLine{
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}},
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "blocked", "state": "waiting on the human", "why": "1 question"}},
	}
	requireStatusLines(t, want, statusLines(t, l), "a second line for the standing change")
}

func TestBoard_logs_no_status_line_when_only_the_step_changes(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: build\n"))
	srv, l := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\nstep: review round 1\n"))

	time.Sleep(3200 * time.Millisecond)
	boardUnits(t, srv)

	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}}}
	requireStatusLines(t, want, statusLines(t, l), "only the first line, none for the step change")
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
	boardUnits(t, second)

	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working", "state": "running"}}}
	requireStatusLines(t, want, statusLines(t, l), "the first run's line only, none after the restart")
}

func TestBoard_logs_a_landed_status_line_for_a_unit_the_board_drops(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	path := filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9")
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: done\nstate: ready to land\n"))
	srv, l := startOnLog(t, filepath.Join(t.TempDir(), "log.jsonl"), sessions)
	boardUnits(t, srv)
	writeRecord(t, path, unitRecord("dk-9", "/p/docket", "standing: landed\n"))

	time.Sleep(3200 * time.Millisecond)
	units := boardUnits(t, srv)

	want := []statusLine{
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "done", "state": "ready to land"}},
		{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "landed"}},
	}
	requireStatusLines(t, want, statusLines(t, l), "a second line for the landing, though the board drops the unit")
	if strings.Contains(string(units), "dk-9") {
		t.Fatalf("expected the board not to list the landed unit with no leftovers, got %s", units)
	}
}
