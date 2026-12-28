// What a new log file leaves of the older ones: all of them, and what docket
// starts on beside them.

package server_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// marchFiles are the names of the files closed from the from-th to the to-th of
// March 2026, and after them log.jsonl.
func marchFiles(from, to int) []string {
	var names []string
	for n := from; n <= to; n++ {
		names = append(names, fmt.Sprintf("log-2026-03-%02d.jsonl", n))
	}
	return append(names, "log.jsonl")
}

// onMarch is noon of the nth of March 2026.
func onMarch(n int) time.Time {
	return time.Date(2026, 3, n, 12, 0, 0, 0, time.UTC)
}

// eightClosed is a docket with a report filed and an answer sent on 1 March, a
// new file started each day after, and the file of 9 March its current one.
func eightClosed(t *testing.T) *env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	// The first line gives the file its day, and the server's log dates its own
	// lines today.
	writeFile(t, path, logText(1, "2026-03-01", otherRows(1)))
	e := startDaily(t, path, heldAt(onMarch(1)))
	e.requireJSON(`{"id":"r1"}`, e.fileReport(text("cards jump"), page(pageJSON)), 200)
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "Port 8080"))
	e.requireOK(e.send("s1"))
	for n := 2; n <= 9; n++ {
		e.clock.hold(onMarch(n))
		e.trigger()
		e.requireNewFile()
	}
	require.Equal(t, marchFiles(1, 8), e.logFiles(), "setup: expected eight closed files")
	return e
}

func TestServer_a_new_file_deletes_no_log_file_and_no_state_files_from_a_start(t *testing.T) {
	t.Parallel()
	e := eightClosed(t)
	folder := filepath.Dir(e.path)
	starts := startNames(t, folder)
	require.Len(t, starts, 8, "setup: expected a start for each file but the first, which began on nothing")

	e.clock.hold(onMarch(10))
	e.trigger()

	e.requireNewFile()
	require.Equal(t, marchFiles(1, 9), e.logFiles(), "expected every file kept")
	require.Subset(t, startNames(t, folder), starts, "expected every start kept")
	require.Len(t, startNames(t, folder), len(starts)+1, "expected the start of the new file beside them")
}

func TestServer_starts_beside_more_than_8_log_files_with_the_board_it_had(t *testing.T) {
	t.Parallel()
	e := eightClosed(t)
	e.clock.hold(onMarch(10))
	e.trigger()
	e.requireNewFile()
	e.post("s2", "story-2", "Which host?")
	before, seq := e.boardAndSeq()

	got := e.restartDaily()

	after, seqAfter := got.boardAndSeq()
	require.Equal(t, before, after, "expected the board as it was")
	require.Equal(t, seq, seqAfter, "expected docket to go on from the last line")
	require.Equal(t, marchFiles(1, 9), got.logFiles(), "expected every file still there")
}

func TestServer_flushes_a_new_file_and_goes_on_in_it_when_that_fails(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startDaily(t, datedLog(t, otherRows(1)...), heldAt(dayAfter), server.WithStderr(stderr))
	e.log.mendFails = errors.New("the disk is gone")

	e.trigger()

	e.requireNewFile()
	require.Contains(t, stderr.String(), "docket could not flush the new log file: the disk is gone", "expected stderr to say so")
	e.log.mendFails = nil
	e.trigger()
	require.Equal(t, []string{"log.opened", "session.docket-off"}, e.fileActions(), "expected the next line in the new file")
}
