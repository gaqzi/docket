package testsetup

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

// DeadPID is the pid of a process that has run and been waited for.
func DeadPID(tb testing.TB) int {
	tb.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=NONE")
	require.NoError(tb, cmd.Run(), "setup: run a process to its end")
	return cmd.Process.Pid
}
