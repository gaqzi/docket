// What a new log file does with a session whose process is gone. Which sessions
// leave is a rule of internal/session; these start one through the server and
// restart on it.

package server_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// leftBehind writes, when it is there, the session file of a process that has
// ended, naming the session.
func leftBehind(t *testing.T, sessions, session string, there bool) {
	t.Helper()
	if !there {
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=NONE")
	require.NoError(t, cmd.Run(), "setup: run a process to its end")
	writeFile(t, filepath.Join(sessions, strconv.Itoa(cmd.Process.Pid)+".json"), `{"sessionId":"`+session+`"}`)
}

func TestServer_a_session_whose_process_is_gone_ends_once_and_leaves_with_the_new_file(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		left bool
	}{
		{"with no session file", false},
		{"with the file of its dead process", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			leftBehind(t, sessions, "claude-1", tt.left)
			e := startRex(t, dailyRex(sessions))
			e.linked("claude-1")
			e.says("claude-1", idle)
			e.scan()
			e.scan()
			ends := e.endLines()

			e.startNewFile()
			actions := e.fileActions()
			e.scan()
			e.restarted()
			e.scan()
			e.scan()

			require.Equal(t, []loggedLine{endedLine("claude-1")}, ends, "expected the end logged before the new file")
			require.Equal(t, []string{"log.opened", "session.left"}, actions, "expected claude-1 to leave")
			require.Empty(t, e.endLines(), "expected no second end")
			require.Equal(t, []map[string]any{}, e.entries("/api/snapshot"), "expected no stack after a docket restart")
		})
	}
}
