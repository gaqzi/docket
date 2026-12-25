// What the tests of a new log file each day share.

package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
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

func daily() server.Option { return server.WithDailyLog(time.UTC) }

// startDaily starts a server that starts a new log file each day in UTC, told
// the time by clk.
func startDaily(t *testing.T, path string, clk *testClock, opts ...server.Option) *env {
	t.Helper()
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := httptest.NewUnstartedServer(nil)
	h, err := server.New(fl, clk, docketURL, reports, pathBd, pathGit, noRex, http.DefaultClient,
		append([]server.Option{server.WithBuild(reportBuild), server.WithAddresses([]string{srv.Listener.Addr().String()}), daily()}, opts...)...)
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	srv.Start()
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

// trigger writes one line that changes nothing on the board.
func (e *env) trigger() {
	e.t.Helper()
	e.requireJSON(`{}`, e.do("POST", "/api/sessions/other/off", "", `{}`), 200)
}

// startNewFile writes a line a day on and requires it to have gone to a new
// file.
func (e *env) startNewFile() {
	e.t.Helper()
	e.clock.advance(aDayOn)
	e.trigger()
	e.requireNewFile()
}

func (e *env) requireNewFile() {
	e.t.Helper()
	actions := e.fileActions()
	require.NotEmpty(e.t, actions, "expected FILE to hold lines")
	require.Equal(e.t, "log.started", actions[0], "expected a new log file, got %v", actions)
}

// fileActions is the action of each line of FILE.
func (e *env) fileActions() []string {
	e.t.Helper()
	actions := []string{}
	for _, l := range e.logged() {
		actions = append(actions, l.Action)
	}
	return actions
}

// logFiles is the names of the files of the log's folder that begin as the log
// does.
func (e *env) logFiles() []string {
	e.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(e.path))
	require.NoError(e.t, err, "expected the log's folder to be read")
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "log") {
			names = append(names, entry.Name())
		}
	}
	return names
}

type fileRows struct {
	File string `json:"file"`
	Seqs []int  `json:"seqs"`
}

type firstLine struct {
	Closed   string     `json:"closed"`
	Seq      int        `json:"seq"`
	Card     string     `json:"card"`
	Batch    string     `json:"batch"`
	Report   string     `json:"report"`
	Projects []string   `json:"projects"`
	Apply    []fileRows `json:"apply"`
	Repeats  []fileRows `json:"repeats"`
}

// first is the data of FILE's log.started line.
func (e *env) first() firstLine {
	e.t.Helper()
	e.requireNewFile()
	var first firstLine
	require.NoError(e.t, json.Unmarshal(e.logged()[0].Data, &first), "expected the first line's data to decode")
	return first
}

// namedToApply is the rows FILE's first line names to apply, read from their
// files.
func (e *env) namedToApply() []logged {
	e.t.Helper()
	var rows []logged
	for _, of := range e.first().Apply {
		closed := &env{t: e.t, path: filepath.Join(filepath.Dir(e.path), of.File)}
		for _, l := range closed.logged() {
			if slices.Contains(of.Seqs, l.Seq) {
				rows = append(rows, l)
			}
		}
	}
	return rows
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
