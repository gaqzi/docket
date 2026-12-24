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
	"time"
)

// rexSession is the Rex session the tabs of started sessions open in.
const rexSession = "docket"

// rex runs the rex program. The runs of one start share a limit of timeout.
type rex struct {
	program string
	timeout time.Duration
	// work ends the runs under way when the server closes, and waits for them.
	work *background
}

// startContext returns the context the rex runs of one start share. It ends
// after timeout or when the server closes, and not when ctx does: a dropped
// connection must not stop rex halfway. The server's Close waits until the
// returned func is called.
func (x rex) startContext(ctx context.Context) (context.Context, context.CancelFunc) {
	held, release := x.work.hold(ctx)
	limited, cancel := context.WithTimeout(held, x.timeout)
	return limited, func() {
		cancel()
		release()
	}
}

// ensureSession creates the Rex session "docket" unless rex lists it.
func (x rex) ensureSession(ctx context.Context) error {
	listed, err := x.listsSession(ctx)
	if err != nil {
		return fmt.Errorf("rex could not list its sessions: %w", err)
	}
	if listed {
		return nil
	}
	if _, err := x.run(ctx, "new", rexSession); err != nil {
		return fmt.Errorf("rex could not create session %s: %w", rexSession, err)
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
		return "", fmt.Errorf("rex could not open the tab: %w", err)
	}
	var window struct {
		ID string `json:"window_id"`
	}
	if err := json.Unmarshal(out, &window); err != nil || window.ID == "" {
		return "", fmt.Errorf("rex could not open the tab: no window_id in %q", out)
	}
	return window.ID, nil
}

// run runs rex and returns its stdout. A failure reads as rex's stderr, or as
// why rex did not run when it wrote none.
func (x rex) run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, x.program, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("rex did not answer within the %v a start has: %w", x.timeout, ctx.Err())
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return nil, errors.New(message)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}
