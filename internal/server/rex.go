package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// rexSession is the Rex session the tabs of started sessions open in.
const rexSession = "docket"

// rex runs the rex program. The runs of one start, land, close, restart or
// request for the hand-off share a limit of timeout.
type rex struct {
	program string
	timeout time.Duration
	// work has the server's Close wait for the runs under way.
	work *background
}

// limited returns the context the rex runs of one start, land, close, restart or
// request for the hand-off share. It ends after timeout, and not when ctx does
// or when the server closes: neither a dropped connection nor a stop must stop
// rex halfway. use names what the runs are for, such as "a start", in the error
// of a run the limit ended. The server's Close waits until the returned func is
// called. After Close the context is already cancelled, with cause errStopping.
func (x rex) limited(ctx context.Context, use string) (context.Context, context.CancelFunc) {
	overrun := fmt.Errorf("rex did not answer within the %v %s has: %w", x.timeout, use, context.DeadlineExceeded)
	joined, done, ok := x.work.join(context.WithoutCancel(ctx))
	if !ok {
		refused, refuse := context.WithCancelCause(context.WithoutCancel(ctx))
		refuse(errStopping)
		return refused, func() {}
	}
	// Close cancels what join returns, and is to wait for rex instead.
	bounded, cancel := context.WithTimeoutCause(context.WithoutCancel(joined), x.timeout, overrun)
	return bounded, func() {
		cancel()
		done()
	}
}

// ensureSession creates the Rex session "docket" unless rex lists it.
func (x rex) ensureSession(ctx context.Context) error {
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

func (x rex) listsSession(ctx context.Context) (bool, error) {
	out, err := x.run(ctx, "ls", "--json")
	if err != nil {
		return false, err
	}
	var list struct {
		Sessions []struct {
			Label string `json:"label"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return false, fmt.Errorf("cannot read the list %q: %w", out, err)
	}
	for _, s := range list.Sessions {
		if s.Label == rexSession {
			return true, nil
		}
	}
	return false, nil
}

// tab is a tab to open: its label, directory, environment and command.
type tab struct {
	label   string
	dir     string
	env     []string
	command []string
}

// openWindow opens the tab in the Rex session "docket", without focusing it,
// and returns its window id.
func (x rex) openWindow(ctx context.Context, t tab) (string, error) {
	args := []string{"window", "new", "-s", rexSession, t.label, "-c", t.dir, "--focus=false", "--json"}
	for _, v := range t.env {
		args = append(args, "--env", v)
	}
	out, err := x.run(ctx, slices.Concat(args, []string{"--"}, t.command)...)
	if err != nil {
		return "", actionFailed(fmt.Errorf("open the tab: %w", err))
	}
	var window struct {
		ID string `json:"window_id"`
	}
	if err := json.Unmarshal(out, &window); err != nil || window.ID == "" {
		return "", actionFailed(fmt.Errorf("open the tab: no window_id in %q", out))
	}
	return window.ID, nil
}

// window is a window as rex lists it.
type window struct {
	ID      string `json:"window_id"`
	Label   string `json:"label"`
	Focused string `json:"focused_block_id"`
}

// windows lists the windows of the Rex session "docket". It fails on a reply
// with no window list, which is not an empty one, or with a window that has no id.
func (x rex) windows(ctx context.Context) ([]window, error) {
	out, err := x.run(ctx, "window", "ls", "-s", rexSession, "--json")
	if err != nil {
		return nil, actionFailed(fmt.Errorf("list the windows of session %s: %w", rexSession, err))
	}
	var list struct {
		Windows []window `json:"windows"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("cannot read the window list %q: %w", out, err)
	}
	if list.Windows == nil {
		return nil, actionFailed(fmt.Errorf("list the windows of session %s: no window list in %q", rexSession, out))
	}
	if slices.ContainsFunc(list.Windows, func(w window) bool { return w.ID == "" }) {
		return nil, actionFailed(fmt.Errorf("list the windows of session %s: a window with no id in %q", rexSession, out))
	}
	return list.Windows, nil
}

// labelledWindows returns the id of each window of the Rex session "docket" by
// its label. There is none when rex does not find the session.
func (x rex) labelledWindows(ctx context.Context) (map[string]string, error) {
	windows, err := x.windows(ctx)
	if err != nil && !notFound(err) {
		return nil, err
	}
	labelled := map[string]string{}
	for _, w := range windows {
		labelled[w.Label] = w.ID
	}
	return labelled, nil
}

// focusedBlock returns the focused block of the window in the Rex session
// "docket". It fails when rex does not list the window.
func (x rex) focusedBlock(ctx context.Context, id string) (string, error) {
	windows, err := x.windows(ctx)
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

// windowLabelled returns the window of the Rex session "docket" with the label,
// "" when rex lists none.
func (x rex) windowLabelled(ctx context.Context, label string) (string, error) {
	windows, err := x.windows(ctx)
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
func (x rex) typeLine(ctx context.Context, block, line string, mayEnter func() error) error {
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
	return x.pressEnter(ctx, block)
}

// pressEnter presses Enter in the block.
func (x rex) pressEnter(ctx context.Context, block string) error {
	if _, err := x.run(ctx, "send-key", "-s", rexSession, "-b", block, "enter"); err != nil {
		return actionFailed(fmt.Errorf("press Enter in block %s: %w", block, err))
	}
	return nil
}

// closeWindow closes the window of the Rex session "docket". A window rex does
// not find is already closed.
func (x rex) closeWindow(ctx context.Context, window string) error {
	_, err := x.run(ctx, "window", "close", "-s", rexSession, window)
	if notFound(err) {
		return nil
	}
	if err != nil {
		return actionFailed(fmt.Errorf("close the tab: %w", err))
	}
	return nil
}

// blockCount returns how many blocks the window of the Rex session "docket"
// holds, 0 for a window rex does not find. It fails when rex lists no block.
func (x rex) blockCount(ctx context.Context, window string) (int, error) {
	out, err := x.run(ctx, "block", "ls", "-s", rexSession, "-w", window, "--json")
	if notFound(err) {
		return 0, nil
	}
	if err != nil {
		return 0, actionFailed(fmt.Errorf("list the blocks of the tab: %w", err))
	}
	var list struct {
		Blocks []struct{} `json:"blocks"`
	}
	if err := json.Unmarshal(out, &list); err != nil || len(list.Blocks) == 0 {
		return 0, actionFailed(fmt.Errorf("list the blocks of the tab: no blocks in %q", out))
	}
	return len(list.Blocks), nil
}

// notFound reports whether the run of rex failed for not finding what it was to
// act on.
func notFound(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 3 && strings.Contains(err.Error(), "not found")
}

// actionError is a rex action that failed. Its text names the action and why;
// rexText gives the sentence the owner reads.
type actionError struct{ cause error }

func (e *actionError) Error() string { return e.cause.Error() }
func (e *actionError) Unwrap() error { return e.cause }

func actionFailed(cause error) error { return &actionError{cause: cause} }

// couldNot is the sentence for an action rex did not get done.
func couldNot(what string) string { return "rex could not " + what }

// rexText is err's text as docket shows and logs it: "rex could not <action>:
// <why>" for a failed rex action, else err's own.
func rexText(err error) string {
	if _, ok := errors.AsType[*actionError](err); ok {
		return couldNot(err.Error())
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

// rexReason is what rex wrote about the failure, or rexText of err when it
// wrote nothing.
func rexReason(err error) string {
	if failed, ok := errors.AsType[*runError](err); ok {
		return failed.message
	}
	return rexText(err)
}

// run runs rex and returns its stdout. A failure reads as rex's stderr, or as
// why rex did not run when it wrote none. rex runs in a process group of its own,
// so that a Ctrl-C at docket does not end it, and the group is killed when ctx
// ends.
func (x rex) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, x.program, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd.Process.Pid) }
	cmd.WaitDelay = time.Second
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
