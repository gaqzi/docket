// Package git runs git in a folder, and says what came of it. What belongs here
// is how a run of git is made, and why a failed one failed, as far as that can
// be said from the run alone. Why git is run, what becomes of what it answers
// and what the page reads of a failure are for the package that runs it.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Program is the git at Path.
type Program struct {
	Path string
	// Limit ends each run.
	Limit time.Duration
}

// Run runs git with an argument list in dir, under the time limit, and returns
// its stdout. A failure is an *Error.
func (p Program) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	args = append([]string{"-c", "core.fsmonitor=false"}, args...)
	ctx, cancel := context.WithTimeout(ctx, p.Limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.Path, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &Error{Args: args, Stderr: "git did not answer in time", Cause: ctx.Err()}
		}
		return nil, &Error{Args: args, Stderr: stderr.String(), Cause: err}
	}
	return stdout.Bytes(), nil
}

// Error is a failed run of git: the arguments git was given, what it wrote to
// stderr, and what ended the run. Of a run that its context ended, Stderr says
// that git did not answer in time.
type Error struct {
	Args   []string
	Stderr string
	Cause  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s failed: %v: %s", strings.Join(e.Args, " "), e.Cause, e.Stderr)
}

// Unwrap returns what ended the run.
func (e *Error) Unwrap() error { return e.Cause }

// NotRepository tells that git exited non-zero because the folder is in no
// work tree.
func (e *Error) NotRepository() bool {
	var exited *exec.ExitError
	return errors.As(e.Cause, &exited) && strings.Contains(e.Stderr, "not a git repository")
}
