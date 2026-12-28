// Package process starts a program so that docket can end all of it, and picks
// out why it failed. What belongs here is how a program is started and ended,
// and finding the line of a failed run's stderr that says why, as far as that
// is the same for every program. Which program it is, and what becomes of its
// output, is for the package that runs it.
package process

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Command returns the command that runs path with an argument list. The program
// runs in a process group of its own, so that a Ctrl-C reaches docket alone and
// docket ends the program itself; when ctx ends, the whole group is killed, and
// then its output is waited for one second at most.
func Command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd.Process.Pid) }
	cmd.WaitDelay = time.Second
	return cmd
}

// FirstLine is the text of s before its first line break, trimmed.
func FirstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// killGroup kills the process group that pid leads. It returns
// os.ErrProcessDone when the group has no process left.
func killGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}
