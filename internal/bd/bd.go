// Package bd runs bd in a project, and says what came of it. What belongs here
// is how a run of bd is made, and what of a failed one can be said from the run
// alone. Why bd is run, and what becomes of what it answers, is for the package
// that runs it.
package bd

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"docket/internal/process"
)

const (
	// TooLate is what the page reads when bd did not answer within its time.
	TooLate = "bd did not answer in time"
	// NotAList is what the page reads when bd's output cannot be parsed.
	NotAList = "bd answered with something that is not a bead list"
)

// Run runs the bd at path with an argument list in dir and returns its stdout.
// A failure is an *Error holding bd's stderr. bd is started by process.Command,
// so when ctx ends, bd and its process group are killed. Run knows nothing of
// docket stopping: whoever calls it ends ctx when docket stops, and waits for
// Run to return before docket exits (dk-8g7).
func Run(ctx context.Context, path, dir string, args ...string) ([]byte, error) {
	cmd := process.Command(ctx, path, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &Error{Stderr: TooLate, Cause: ctx.Err()}
		}
		// With SysProcAttr set, a missing dir is reported as a failure to
		// execute bd.
		if cmd.Process == nil {
			err = cmp.Or(chdirError(dir), err)
		}
		return nil, &Error{Stderr: stderr.String(), Cause: err}
	}
	return stdout.Bytes(), nil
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

// Error is a failed run of bd: what bd wrote to stderr, or TooLate, and what
// ended the run.
type Error struct {
	Stderr string
	Cause  error
}

func (e *Error) Error() string { return fmt.Sprintf("bd failed: %v: %s", e.Cause, e.Stderr) }

// Unwrap returns what ended the run.
func (e *Error) Unwrap() error { return e.Cause }

// Line is the first line of Stderr that is not one of bd's warnings, trimmed,
// or the first line when all are warnings.
func (e *Error) Line() string {
	for line := range strings.Lines(strings.TrimSpace(e.Stderr)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "Warning: ") {
			return line
		}
	}
	return process.FirstLine(e.Stderr)
}
