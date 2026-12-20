// Black-box budget: the dispatcher's working record is the happy path of the
// work boundary. The unhappy path, a record whose first line is not version 1,
// is the second. Parsing, ordering and globbing are rules of internal/work.

package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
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

func startWithSessions(t *testing.T, sessions string) *httptest.Server {
	t.Helper()
	l, err := log.Open(filepath.Join(t.TempDir(), "log.jsonl"))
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
	return srv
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
