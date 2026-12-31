// What the tests of a new log file each day share.

package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/server"
)

// aDayOn moves a clock to a later date, whatever the time it shows.
const aDayOn = 48 * time.Hour

// dayAfter is a time on the day after that of the closed file of a datedLog.
var dayAfter = time.Date(2026, 3, 11, 12, 0, 0, 0, time.UTC)

// heldAt is a clock held at the time.
func heldAt(at time.Time) *testClock {
	clk := &testClock{}
	clk.hold(at)
	return clk
}

// daily starts a new log file each day in UTC for the log at path.
func daily(path string) server.Option {
	return server.WithDailyLog(time.UTC, projection.Beside(path))
}

// startDaily starts a server that starts a new log file each day in UTC, told
// the time by clk.
func startDaily(t *testing.T, path string, clk *testClock, opts ...server.Option) *env {
	t.Helper()
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(fl, clk, docketURL, reports, pathBd, pathGit, noRex, http.DefaultClient,
		append([]server.Option{server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), daily(path)}, opts...)...)
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	return &env{t: t, path: path, reports: reports, log: fl, srv: srv, clock: clk, stopping: h.Stopping}
}

func freshDaily(t *testing.T, opts ...server.Option) *env {
	t.Helper()
	return startDaily(t, filepath.Join(t.TempDir(), "log.jsonl"), &testClock{}, opts...)
}

// restartDaily is restart for a server of startDaily, on the same clock.
func (e *env) restartDaily(opts ...server.Option) *env {
	e.t.Helper()
	e.srv.Close()
	return startDaily(e.t, e.path, e.clock, opts...)
}

// others counts the sessions trigger has turned off.
var others atomic.Int64

// trigger writes one line that changes nothing on the board, of a session of its
// own, as a repeat writes none.
func (e *env) trigger() {
	e.t.Helper()
	e.requireJSON(`{}`, e.do("POST", fmt.Sprintf("/api/sessions/other-%d/off", others.Add(1)), "", `{}`), 200)
}

// startNewFile writes a line a day on and requires a new file after it.
func (e *env) startNewFile() {
	e.t.Helper()
	e.clock.advance(aDayOn)
	before := e.logged()
	e.trigger()
	e.requireNewFile()
	if len(before) > 0 {
		require.Greater(e.t, e.logged()[0].Seq, before[0].Seq, "expected FILE to be another file")
	}
}

func (e *env) requireNewFile() {
	e.t.Helper()
	actions := e.fileActions()
	require.NotEmpty(e.t, actions, "expected FILE to hold lines")
	require.Equal(e.t, "log.opened", actions[0], "expected a new log file, got %v", actions)
}

// fileActions is the action of each line of FILE.
func (e *env) fileActions() []string {
	e.t.Helper()
	return actionsLogged(e.logged())
}

func actionsLogged(lines []logged) []string {
	actions := []string{}
	for _, l := range lines {
		actions = append(actions, l.Action)
	}
	return actions
}

// logFiles is the names of the log's own files.
func (e *env) logFiles() []string {
	e.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(e.path))
	require.NoError(e.t, err, "expected the log's folder to be read")
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "log") && !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// logText is the lines of the rows, from seq first, written on the day.
func logText(first int, day string, rows []row) string {
	var text strings.Builder
	for i, r := range rows {
		fmt.Fprintf(&text, `{"seq":%d,"at":"%sT10:00:00Z","session":%q,"action":%q,"data":%s}`+"\n", first+i, day, r.session, r.action, r.data)
	}
	return text.String()
}

// datedLog writes a log.jsonl of the rows, from seq 1, written on 2026-03-10,
// and returns its path.
func datedLog(t *testing.T, rows ...row) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, logText(1, "2026-03-10", rows))
	return path
}

func readText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "expected %s to be read", path)
	return string(raw)
}

// runningFile writes a session file that names the session.
func runningFile(t *testing.T, sessions, session string) {
	t.Helper()
	writeFile(t, filepath.Join(sessions, session+".json"), `{"sessionId":"`+session+`"}`)
}

// onlyRunning writes the session file of a process that runs, naming the session
// and those it was before. Unlike with runningFile, the files tell that no other
// session runs.
func onlyRunning(t *testing.T, sessions, session string, before []string) {
	t.Helper()
	former := []map[string]any{}
	for _, id := range before {
		former = append(former, map[string]any{"sessionId": id, "name": "", "until": 1})
	}
	path := filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")
	writeFile(t, path, mustJSONString(map[string]any{"sessionId": session, "formerNames": former}))
}
