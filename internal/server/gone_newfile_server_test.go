// What a new log file does with the end docket records for a session whose
// process is gone. The rows of the new file itself are a rule of
// internal/board; these start one through the server and restart on it.
//
// What a restart on the new file shows of a session with no card depends on
// whether a session file still names it when the new file starts. If none does,
// nothing of it is kept. If a dead process's file still does, its start and link
// are kept, and the end that follows has to hold.

package server_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// leftBehind writes the session file of a process that has ended, naming the
// session.
func leftBehind(t *testing.T, sessions, session string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=NONE")
	require.NoError(t, cmd.Run(), "setup: run a process to its end")
	writeFile(t, filepath.Join(sessions, strconv.Itoa(cmd.Process.Pid)+".json"), `{"sessionId":"`+session+`"}`)
}

func TestServer_an_end_line_that_starts_a_new_file_is_the_only_end_and_a_restart_shows_no_stack(t *testing.T) {
	t.Parallel()
	e := startRex(t, dailyRex(t.TempDir()))
	e.says("claude-1", idle)
	e.scan()

	e.clock.advance(aDayOn)
	e.requireOK(e.load())
	e.requireNewFile()
	ends := e.endLines()
	e.restarted()
	e.scan()
	e.scan()

	require.Equal(t, []loggedLine{endedLine("claude-1")}, ends, "expected the end logged in the new file")
	require.Equal(t, ends, e.endLines(), "expected no second end")
	require.Equal(t, []map[string]any{}, e.entries("/api/board"), "expected no stack after a docket restart")
}

func TestServer_a_session_docket_started_whose_dead_process_left_its_session_file_stays_ended_through_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	leftBehind(t, sessions, "claude-1")
	e := startRex(t, dailyRex(sessions))
	e.linked("claude-1")
	e.says("claude-1", idle)
	e.scan()

	e.startNewFile()
	e.scan()
	ends := e.endLines()
	e.restarted()
	e.scan()
	e.scan()

	require.Equal(t, []loggedLine{endedLine("claude-1")}, ends, "expected the end logged in the new file")
	require.Equal(t, ends, e.endLines(), "expected no second end")
	require.Equal(t, []map[string]any{markedEnded(e.linkedSession("claude-1"))}, e.entries("/api/board"), "expected claude-1 ended and unflagged after a docket restart")
}
