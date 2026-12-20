package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestRun_with_a_sessions_flag_shows_the_working_unit_of_a_live_session_on_the_board(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(filepath.Join(sessions, pid+".json"),
		[]byte(`{"pid":`+pid+`,"sessionId":"s-live","cwd":"`+cwd+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cwd, ".dispatch/majordomo-abc/work-status")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := "version: 1\nstanding: working\nproject: /p/docket\ntitle: Scan sessions\nstep: reading\nsession: s-live\nsession pid: " + pid + "\n"
	if err := os.WriteFile(filepath.Join(dir, "worker-scan"), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-sessions", sessions)

	lines := r.waitForLines(t, 1)

	m := startLine.FindStringSubmatch(lines[0])
	if m == nil {
		t.Fatalf("expected a start-up line, got %q", lines[0])
	}
	res, err := http.Get("http://127.0.0.1:" + m[2] + "/api/board")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var board struct {
		Units []map[string]string `json:"units"`
	}
	if err := json.NewDecoder(res.Body).Decode(&board); err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{{"unit": "worker-scan", "project": "docket", "title": "Scan sessions", "standing": "working", "step": "reading"}}
	if !reflect.DeepEqual(want, board.Units) {
		t.Fatalf("expected the unit found through -sessions\nwant %#v\ngot  %#v", want, board.Units)
	}
}
