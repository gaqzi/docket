package server_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A test run that is killed runs no cleanup, so nothing removes the file its
// stand-in bd waits on.
func TestStandInBd_a_held_run_ends_when_the_process_that_started_it_is_killed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		hold string
		args []string
	}{
		{name: "the prefix lookup", hold: ".holdprefix", args: []string{"config", "get", "issue_prefix"}},
		{name: "list", hold: ".holdlist", args: []string{"list", "--json", "--limit", "0"}},
		{name: "ready", hold: ".holdready", args: []string{"ready", "--json", "--limit", "0"}},
		{name: "update", hold: ".holdupdate", args: []string{"update", "--priority", "1", "--", "al-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, dir := standInBdRoot(t), t.TempDir()
			held := filepath.Join(dir, tt.hold)
			require.NoError(t, os.WriteFile(held, nil, 0o644), "setup: hold bd")
			// The shell stands in for the test process. It moves the pid into
			// place, so that a half-written one is never read.
			starter := exec.CommandContext(t.Context(), "sh", append([]string{"-c",
				`"$0" "$@" & echo $! > pid.tmp && mv pid.tmp pid; wait`, filepath.Join(root, "bd")}, tt.args...)...)
			starter.Dir = dir
			require.NoError(t, starter.Start(), "setup: start the process that starts bd")
			t.Cleanup(func() { _ = os.Remove(held) }) //nolint:errcheck // lets bd go should the test fail (agreed cleanup-failure-dropped)
			var pid int
			require.Eventually(t, func() bool {
				text, err := os.ReadFile(filepath.Join(dir, "pid"))
				if err != nil {
					return false
				}
				pid, err = strconv.Atoi(strings.TrimSpace(string(text)))
				logged, logErr := os.ReadFile(filepath.Join(root, "bd.log"))
				return err == nil && logErr == nil && len(logged) > 0
			}, 10*time.Second, 10*time.Millisecond, "setup: expected bd to have started")
			require.NoError(t, syscall.Kill(pid, 0), "setup: expected bd to be held")

			require.NoError(t, starter.Process.Kill(), "expected to kill the process that started bd")
			require.Error(t, starter.Wait(), "expected the process that started bd to have been killed")

			require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
				10*time.Second, 10*time.Millisecond, "expected bd, process %d, to have ended with the process that started it", pid)
		})
	}
}
