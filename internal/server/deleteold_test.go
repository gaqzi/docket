// What the server wires of deleting old log files: when it deletes, with what,
// and what a failed deletion costs. Which files are old is a rule of
// internal/log.

package server_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// marchFile is the name of the file closed on the nth of March 2026.
func marchFile(n int) string {
	return fmt.Sprintf("log-2026-03-%02d.jsonl", n)
}

// marchFiles are the names of the files closed from the from-th to the to-th,
// and after them those given.
func marchFiles(from, to int, after ...string) []string {
	var names []string
	for n := from; n <= to; n++ {
		names = append(names, marchFile(n))
	}
	return append(names, after...)
}

// onMarch is noon of the nth of March 2026.
func onMarch(n int) time.Time {
	return time.Date(2026, 3, n, 12, 0, 0, 0, time.UTC)
}

// marchLog writes the closed files of the first closed days of March, one a day,
// each of two lines, and the log.jsonl of the day after, whose first line names
// the rows apply, and returns its path. The first closed file starts with report
// r3, and no closed file names a row.
func marchLog(t *testing.T, closed int, apply string) string {
	t.Helper()
	folder := t.TempDir()
	day := func(n int) string { return fmt.Sprintf("2026-03-%02d", n) }
	startedRow := func(n int, apply string) row {
		return row{"", "log.started", fmt.Sprintf(`{"closed":%q,"seq":%d,"report":"r3","apply":%s,"repeats":[]}`, marchFile(n-1), 2*(n-1), apply)}
	}
	writeFile(t, filepath.Join(folder, marchFile(1)), logText(1, day(1), append([]row{reportRow("r3", "The list jumps")}, otherRows(1)...)))
	for n := 2; n <= closed; n++ {
		writeFile(t, filepath.Join(folder, marchFile(n)), logText(2*n-1, day(n), append([]row{startedRow(n, "[]")}, otherRows(1)...)))
	}
	path := filepath.Join(folder, "log.jsonl")
	writeFile(t, path, logText(2*closed+1, day(closed+1), append([]row{startedRow(closed+1, apply)}, otherRows(1)...)))
	return path
}

func TestServer_a_new_file_leaves_the_last_8_files_and_those_they_point_to(t *testing.T) {
	t.Parallel()
	pointedToR3 := `[{"file":"` + marchFile(1) + `","seqs":[1]}]`
	e := startDaily(t, marchLog(t, 8, pointedToR3), heldAt(onMarch(10)))

	e.trigger()

	e.requireNewFile()
	require.Equal(t, append([]string{marchFile(1)}, marchFiles(3, 9, "log.jsonl")...), e.logFiles(), "expected 03-02 alone to be deleted")
}

func TestServer_a_docket_started_with_old_files_left_deletes_them_at_the_next_new_file(t *testing.T) {
	t.Parallel()
	e := startDaily(t, marchLog(t, 9, "[]"), heldAt(onMarch(10)))
	atStart := e.logFiles()

	e.clock.hold(onMarch(11))
	e.trigger()

	require.Equal(t, marchFiles(1, 9, "log.jsonl"), atStart, "expected no file deleted at start")
	require.Equal(t, marchFiles(4, 10, "log.jsonl"), e.logFiles(), "expected the old files deleted with the new file")
}

func TestServer_a_new_file_that_cannot_be_started_deletes_no_old_file(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startDaily(t, marchLog(t, 9, "[]"), heldAt(onMarch(11)), server.WithStderr(stderr))
	// A line docket did not write itself, which no new file can be named from.
	_, err := e.log.Log.Append("s1", "no.such.action", struct{}{})
	require.NoError(t, err, "setup: append the line")

	e.trigger()

	require.Contains(t, stderr.String(), "docket could not start a new log file", "expected the start to fail")
	require.Equal(t, marchFiles(1, 9, "log.jsonl"), e.logFiles(), "expected no file deleted")
}

func TestServer_a_file_that_cannot_be_deleted_costs_nothing_and_goes_with_the_next_new_file(t *testing.T) {
	t.Parallel()
	stuck := &atomic.Bool{}
	stuck.Store(true)
	remove := func(path string) error {
		if stuck.Load() && filepath.Base(path) == marchFile(1) {
			return errors.New("the file is busy")
		}
		return os.Remove(path)
	}
	stderr := &syncBuffer{}
	e := startDaily(t, marchLog(t, 8, "[]"), heldAt(onMarch(10)), server.WithStderr(stderr), server.WithLogRemover(remove))

	posted := e.post("s1", "story-1", "Which port?")
	left := e.logFiles()
	stuck.Store(false)
	e.requireOK(e.withdraw("s1", `["c1"]`))
	e.clock.hold(onMarch(11))
	e.trigger()

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, posted, 200)
	require.Contains(t, stderr.String(), marchFile(1), "expected stderr to name the file")
	require.Contains(t, stderr.String(), "the file is busy", "expected stderr to say why")
	require.Equal(t, append([]string{marchFile(1)}, marchFiles(3, 9, "log.jsonl")...), left, "expected the other old file deleted")
	require.Equal(t, marchFiles(4, 10, "log.jsonl"), e.logFiles(), "expected the file deleted with the next new file")
}

func TestServer_a_line_refused_as_it_started_a_new_file_is_refused_though_a_deletion_fails(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	busy := func(string) error { return errors.New("the file is busy") }
	e := startRex(t, dailyRex(""), func(s *rexSetup) {
		s.stderr = stderr
		s.opts = append(s.opts, server.WithLogRemover(busy))
		for n := 1; n <= 8; n++ {
			writeFile(t, filepath.Join(filepath.Dir(s.home), fmt.Sprintf("log-2025-01-%02d.jsonl", n)), logText(1, "2025-01-01", otherRows(1)))
		}
	})
	token := e.linked("claude-1").Token
	e.clock.advance(aDayOn)

	got := e.reportIn("claude-2", token)

	e.requireJSON(mustJSONString(map[string]string{"error": "no session was started as tab " + token}), got, 404)
	require.Contains(t, stderr.String(), "the file is busy", "expected the failed deletion on stderr")
}
