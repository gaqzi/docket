package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"docket/internal/backlog/scheduler"
	"docket/internal/errout"
	"docket/internal/request"
	"docket/internal/rex"
	"docket/internal/session/landing"
)

// pollInterval is how often the hand-off files are looked at.
const pollInterval = 2 * time.Second

// removeHandOff removes the hand-off file, if there is one.
func removeHandOff(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot remove the old hand-off %s: %w", path, err)
	}
	return nil
}

// readHandOff returns the content of the hand-off file, "" when there is none,
// and landing.ErrTooLarge for one over request.MaxBody, of which it reads no more
// than one byte beyond that. A path that is no regular file is an error, and is
// not opened, as opening a named pipe blocks until it has a writer.
func readHandOff(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("cannot read the hand-off %s: not a regular file but %s", path, info.Mode().Type())
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, request.MaxBody+1))
	if err != nil {
		return "", fmt.Errorf("cannot read the hand-off %s: %w", path, err)
	}
	if len(content) > request.MaxBody {
		return "", landing.ErrTooLarge
	}
	return string(content), nil
}

// Watch starts following the lands docket has typed, at once and then every 2
// seconds, and starts the scheduler's passes, and returns. Both keep the values
// of ctx and outlive it: Close ends them and waits for them. After Close, Watch
// does nothing.
func (s *Server) Watch(ctx context.Context) {
	s.background.start(ctx, s.server.watch)
	s.background.start(ctx, s.server.schedule)
}

// watch polls until ctx ends.
func (s *server) watch(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		s.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Poll takes the steps that are now due for each land docket has typed, closes
// the tab of each landed session that is done with nothing to hand over, and
// returns when that is done. A restart closes the old tab, unless it is split,
// holding more than one block, its session picked up a message since it asked to
// land, or rex cannot list its blocks or close it; such a tab is left to the
// owner. A failure is written to the server's stderr.
func (s *Server) Poll(ctx context.Context) {
	s.server.poll(ctx)
}

func (s *server) poll(ctx context.Context) {
	s.pollMu.Lock()
	defer s.pollMu.Unlock()
	for _, l := range s.openLandings() {
		if err := s.steps.Follow(ctx, l); err != nil {
			errout.Printf(s.stderr, "cannot go on with the landing of session %s: %s\n", l.Session, rex.Text(err))
		}
	}
	s.steps.CloseLanded(ctx)
}

// openLandings is landing.Landings.Open. It takes mu.
func (s *server) openLandings() []landing.InProgress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landing.Open()
}

// successorEnding is what ends the first prompt of the session that replaces
// the one in the tab of token. It takes mu.
func (s *server) successorEnding(token string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bead := s.board.Scheduler.ScheduledFor(token); bead != "" {
		return scheduler.UnattendedEnding(bead)
	}
	return ""
}

// findTab makes sure the docket session exists and returns the window of the tab
// rex has under the token, "" when it has none or the token is "".
func (s *server) findTab(ctx context.Context, token string) (string, error) {
	if err := s.rex.EnsureSession(ctx); err != nil {
		return "", err
	}
	if token == "" {
		return "", nil
	}
	return s.rex.WindowLabelled(ctx, token)
}
