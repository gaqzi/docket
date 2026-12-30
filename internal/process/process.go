// Package process starts a program so that docket can end all of it, and picks
// out why it failed. What belongs here is how a program is started and ended,
// and finding why a run failed, in its stderr or in the folder it could not be
// started in, as far as that is the same for every program. Which program it
// is, and what becomes of its output, is for the package that runs it.
package process

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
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

// StartError returns err, which running cmd ended with, or in its place why
// cmd.Dir cannot be changed to, when cmd was not started and a stat of the
// folder tells why.
func StartError(cmd *exec.Cmd, err error) error {
	// With SysProcAttr set, a missing Dir is reported as a failure to execute
	// the program.
	if cmd.Process == nil {
		return cmp.Or(chdirError(cmd.Dir), err)
	}
	return err
}

// FirstLine is the text of s before its first line break, trimmed.
func FirstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// chdirError returns why dir cannot be changed to, as far as a stat of it
// tells, else nil.
func chdirError(dir string) error {
	_, err := os.Stat(dir)
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return &fs.PathError{Op: "chdir", Path: dir, Err: failed.Err}
	}
	return err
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
