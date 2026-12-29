package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun_with_a_sessions_flag_shows_the_working_unit_of_a_live_session_on_the_board(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := strconv.Itoa(os.Getpid())
	require.NoError(t, os.WriteFile(filepath.Join(sessions, pid+".json"),
		[]byte(`{"pid":`+pid+`,"sessionId":"s-live","cwd":"`+cwd+`"}`), 0o644), "expected to write the session file")
	dir := filepath.Join(cwd, ".dispatch/majordomo-abc/work-status")
	require.NoError(t, os.MkdirAll(dir, 0o755), "expected to make the work-status folder")
	record := "version: 1\nstanding: working\nproject: /p/docket\ntitle: Scan sessions\nstep: reading\nsession: s-live\nsession pid: " + pid + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "worker-scan"), []byte(record), 0o644), "expected to write the record")
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-sessions", sessions)

	lines := r.waitForLines(t, 1)

	m := startLine.FindStringSubmatch(lines[0])
	require.NotNil(t, m, "expected a start-up line, got %q", lines[0])
	res, err := http.Get("http://127.0.0.1:" + m[2] + "/api/snapshot")
	require.NoError(t, err, "expected GET /api/snapshot to be served")
	defer func() { _ = res.Body.Close() }()
	var board struct {
		Units []map[string]string `json:"units"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&board), "expected a JSON board")
	want := []map[string]string{{"unit": "worker-scan", "project": "docket", "title": "Scan sessions", "standing": "working", "step": "reading", "session": "s-live", "sessionName": ""}}
	require.Equal(t, want, board.Units, "expected the unit found through -sessions")
}

func TestRun_with_a_sessions_flag_reports_a_record_line_with_no_colon_on_stderr(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := strconv.Itoa(os.Getpid())
	require.NoError(t, os.WriteFile(filepath.Join(sessions, pid+".json"),
		[]byte(`{"pid":`+pid+`,"sessionId":"s-live","cwd":"`+cwd+`"}`), 0o644), "expected to write the session file")
	dir := filepath.Join(cwd, ".dispatch/majordomo-abc/work-status")
	require.NoError(t, os.MkdirAll(dir, 0o755), "expected to make the work-status folder")
	path := filepath.Join(dir, "worker-scan")
	record := "version: 1\nstanding working\nproject: /p/docket\ntitle: Scan sessions\nsession: s-live\nsession pid: " + pid + "\n"
	require.NoError(t, os.WriteFile(path, []byte(record), 0o644), "expected to write the record")
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-sessions", sessions)
	m := startLine.FindStringSubmatch(r.waitForLines(t, 1)[0])
	require.NotNil(t, m, "expected a start-up line, got %q", r.stderr)

	res, err := http.Get("http://127.0.0.1:" + m[2] + "/api/snapshot")
	require.NoError(t, err, "expected GET /api/snapshot to be served")
	defer func() { _ = res.Body.Close() }()

	want := "work-status record " + path + " line 2 has no colon: \"standing working\""
	require.Contains(t, r.stderr.lines(), want, "expected the colonless line reported on stderr")
}
