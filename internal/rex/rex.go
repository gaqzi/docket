// Package rex runs Rex and says what came of it. What belongs here is what
// docket has Rex do or tell, how long it waits for that, and the words for a
// run that failed. Why Rex is run is for the package that runs it.
package rex

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"docket/internal/process"
)

// rexSession is the Rex session the tabs of started sessions open in.
const rexSession = "docket"

// Program is the rex program. The runs of one start, land, close, restart or
// request for the hand-off share a limit of Limit.
type Program struct {
	Path  string
	Limit time.Duration
	// Join takes on a run that docket is to wait for before it stops. ok is
	// false once docket has stopped taking any.
	Join func(ctx context.Context) (joined context.Context, done func(), ok bool)
	// Stopping is the cause of a run refused because docket is stopping.
	Stopping error
}

// Limited returns the context the rex runs of one start, land, close, restart or
// request for the hand-off share. It ends after Limit, and not when ctx does
// or when docket stops: neither a dropped connection nor a stop must stop
// rex halfway. use names what the runs are for, such as "a start", in the error
// of a run the limit ended. Docket, stopping, waits until the returned func is
// called. Once it is stopping the context is already cancelled, with cause
// Stopping.
func (x Program) Limited(ctx context.Context, use string) (context.Context, context.CancelFunc) {
	overrun := fmt.Errorf("rex did not answer within the %v %s has: %w", x.Limit, use, context.DeadlineExceeded)
	joined, done, ok := x.Join(context.WithoutCancel(ctx))
	if !ok {
		refused, refuse := context.WithCancelCause(context.WithoutCancel(ctx))
		refuse(x.Stopping)
		return refused, func() {}
	}
	// A stop cancels what Join returns, and is to wait for rex instead.
	bounded, cancel := context.WithTimeoutCause(context.WithoutCancel(joined), x.Limit, overrun)
	return bounded, func() {
		cancel()
		done()
	}
}

// EnsureSession creates the Rex session "docket" unless rex lists it.
func (x Program) EnsureSession(ctx context.Context) error {
	listed, err := x.listsSession(ctx)
	if err != nil {
		return actionFailed(fmt.Errorf("list its sessions: %w", err))
	}
	if listed {
		return nil
	}
	if _, err := x.run(ctx, "new", rexSession); err != nil {
		return actionFailed(fmt.Errorf("create session %s: %w", rexSession, err))
	}
	return nil
}

func (x Program) listsSession(ctx context.Context) (bool, error) {
	out, err := x.run(ctx, "ls", "--json")
	if err != nil {
		return false, err
	}
	var list struct {
		Sessions []struct {
			Label string `json:"label"`
		} `json:"sessions"`
	}
	if err := decode(out, &list); err != nil {
		return false, fmt.Errorf("cannot read the list %q: %w", out, err)
	}
	for _, s := range list.Sessions {
		if s.Label == rexSession {
			return true, nil
		}
	}
	return false, nil
}

// decode reads what rex answered into into. A byte of it that is not UTF-8 is
// read as U+FFFD.
func decode(out []byte, into any) error {
	return json.Unmarshal(out, into, jsontext.AllowInvalidUTF8(true))
}

// Tab is a tab to open: its label, directory, environment and command.
type Tab struct {
	Label   string
	Dir     string
	Env     []string
	Command []string
}

// OpenTab opens the tab in the Rex session "docket", without focusing it,
// and returns the tab's id.
func (x Program) OpenTab(ctx context.Context, t Tab) (string, error) {
	args := []string{"window", "new", "-s", rexSession, t.Label, "-c", t.Dir, "--focus=false", "--json"}
	for _, v := range t.Env {
		args = append(args, "--env", v)
	}
	out, err := x.run(ctx, slices.Concat(args, []string{"--"}, t.Command)...)
	if err != nil {
		return "", actionFailed(fmt.Errorf("open the tab: %w", err))
	}
	var window struct {
		ID string `json:"window_id"`
	}
	if err := decode(out, &window); err != nil || window.ID == "" {
		return "", actionFailed(fmt.Errorf("open the tab: no window_id in %q", out))
	}
	return window.ID, nil
}

// Window is a tab as rex lists it, which rex calls a window.
type Window struct {
	ID      string `json:"window_id"`
	Label   string `json:"label"`
	Focused string `json:"focused_block_id"`
}

// Tabs lists the tabs of the Rex session "docket". It fails on a reply with no
// window list, which is not an empty one, or with a window that has no id.
func (x Program) Tabs(ctx context.Context) ([]Window, error) {
	out, err := x.run(ctx, "window", "ls", "-s", rexSession, "--json")
	if err != nil {
		return nil, actionFailed(fmt.Errorf("list the windows of session %s: %w", rexSession, err))
	}
	var list struct {
		Windows []Window `json:"windows"`
	}
	if err := decode(out, &list); err != nil {
		return nil, fmt.Errorf("cannot read the window list %q: %w", out, err)
	}
	if list.Windows == nil {
		return nil, actionFailed(fmt.Errorf("list the windows of session %s: no window list in %q", rexSession, out))
	}
	if slices.ContainsFunc(list.Windows, func(w Window) bool { return w.ID == "" }) {
		return nil, actionFailed(fmt.Errorf("list the windows of session %s: a window with no id in %q", rexSession, out))
	}
	return list.Windows, nil
}

// LabelledTabs returns the id of each tab of the Rex session "docket" by
// its label. There is none when rex does not find the session.
func (x Program) LabelledTabs(ctx context.Context) (map[string]string, error) {
	windows, err := x.Tabs(ctx)
	if err != nil && !NotFound(err) {
		return nil, err
	}
	labelled := map[string]string{}
	for _, w := range windows {
		labelled[w.Label] = w.ID
	}
	return labelled, nil
}

// FocusedBlock returns the focused block of the window in the Rex session
// "docket". It fails when rex does not list the window.
func (x Program) FocusedBlock(ctx context.Context, id string) (string, error) {
	windows, err := x.Tabs(ctx)
	if err != nil {
		return "", err
	}
	for _, w := range windows {
		if w.ID == id && w.Focused != "" {
			return w.Focused, nil
		}
	}
	return "", fmt.Errorf("rex lists no window %s with a focused block in session %s", id, rexSession)
}

// TabLabelled returns the id of the tab of the Rex session "docket" with the
// label, "" when rex lists none.
func (x Program) TabLabelled(ctx context.Context, label string) (string, error) {
	windows, err := x.Tabs(ctx)
	if err != nil {
		return "", err
	}
	for _, w := range windows {
		if w.Label == label {
			return w.ID, nil
		}
	}
	return "", nil
}

// enterPause is how long a pasted line is given to arrive before Enter.
const enterPause = 500 * time.Millisecond

// typeLine pastes line into the block and presses Enter, unless mayEnter fails
// once the line is pasted.
func (x Program) typeLine(ctx context.Context, block, line string, mayEnter func() error) error {
	if _, err := x.run(ctx, "send", "-s", rexSession, "-b", block, "\x1b[200~"+line+"\x1b[201~"); err != nil {
		return actionFailed(fmt.Errorf("send to block %s: %w", block, err))
	}
	select {
	case <-time.After(enterPause):
	case <-ctx.Done():
		return fmt.Errorf("no time left to press Enter in block %s: %w", block, ctx.Err())
	}
	if err := mayEnter(); err != nil {
		return fmt.Errorf("not pressing Enter in block %s: %w", block, err)
	}
	return x.PressEnter(ctx, block)
}

// TypeUnlessHeld types line into the block, unless mayType fails: before the
// line is pasted nothing is typed, and after it Enter is not pressed. pasted says
// that the line was pasted before that.
func (x Program) TypeUnlessHeld(ctx context.Context, block, line string, mayType func() error) (pasted bool, err error) {
	if err := mayType(); err != nil {
		return false, err
	}
	err = x.typeLine(ctx, block, line, func() error {
		pasted = true
		return mayType()
	})
	return pasted, err
}

// PressEnter presses Enter in the block.
func (x Program) PressEnter(ctx context.Context, block string) error {
	if _, err := x.run(ctx, "send-key", "-s", rexSession, "-b", block, "enter"); err != nil {
		return actionFailed(fmt.Errorf("press Enter in block %s: %w", block, err))
	}
	return nil
}

// CloseTab closes the tab of the Rex session "docket". A tab rex does
// not find is already closed.
func (x Program) CloseTab(ctx context.Context, tab string) error {
	_, err := x.run(ctx, "window", "close", "-s", rexSession, tab)
	if NotFound(err) {
		return nil
	}
	if err != nil {
		return actionFailed(fmt.Errorf("close the tab: %w", err))
	}
	return nil
}

// BlockCount returns how many blocks the tab of the Rex session "docket"
// holds, 0 for a tab rex does not find. It fails when rex lists no block.
func (x Program) BlockCount(ctx context.Context, tab string) (int, error) {
	out, err := x.run(ctx, "block", "ls", "-s", rexSession, "-w", tab, "--json")
	if NotFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, actionFailed(fmt.Errorf("list the blocks of the tab: %w", err))
	}
	var list struct {
		Blocks []struct{} `json:"blocks"`
	}
	if err := decode(out, &list); err != nil || len(list.Blocks) == 0 {
		return 0, actionFailed(fmt.Errorf("list the blocks of the tab: no blocks in %q", out))
	}
	return len(list.Blocks), nil
}

// NotFound reports whether the run of rex failed for not finding what it was to
// act on.
func NotFound(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 3 && strings.Contains(err.Error(), "not found")
}

// actionError is a rex action that failed. Its text names the action and why;
// Text gives the sentence the owner reads.
type actionError struct{ cause error }

func (e *actionError) Error() string { return e.cause.Error() }
func (e *actionError) Unwrap() error { return e.cause }

func actionFailed(cause error) error { return &actionError{cause: cause} }

// CouldNot is the sentence for an action rex did not get done.
func CouldNot(what string) string { return "rex could not " + what }

// Text is err's text as docket shows and logs it: "rex could not <action>:
// <why>" for a failed rex action, else err's own.
func Text(err error) string {
	if _, ok := errors.AsType[*actionError](err); ok {
		return CouldNot(err.Error())
	}
	return err.Error()
}

// runError is a run of rex that wrote why it failed: message is its stderr.
type runError struct {
	message string
	cause   error
}

func (e *runError) Error() string { return e.message }
func (e *runError) Unwrap() error { return e.cause }

// Reason is what rex wrote about the failure, or Text of err when it
// wrote nothing.
func Reason(err error) string {
	if failed, ok := errors.AsType[*runError](err); ok {
		return failed.message
	}
	return Text(err)
}

// run runs rex and returns its stdout. A failure reads as rex's stderr, or as
// why rex did not run when it wrote none. rex is started by process.Command, so
// a Ctrl-C at docket does not end it, and rex and its process group are killed
// when ctx ends.
func (x Program) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := process.Command(ctx, x.Path, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return nil, &runError{message: message, cause: err}
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}
