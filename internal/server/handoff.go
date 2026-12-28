package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"docket/internal/backlog/scheduler"
	"docket/internal/errout"
	"docket/internal/logline"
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

// landStep names a step rex takes for the land whose land.typed line is at
// land.
type landStep struct {
	session string
	land    int
	step    string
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

// mayHaveUnloggedTab says that rex was asked for the successor's tab by a
// process that logged no start of it, and this one has not looked yet.
func (s *server) mayHaveUnloggedTab(l landing.InProgress) bool {
	return l.Opening != "" && l.Next == "" && !s.tried[openStep(l)]
}

// openStep is the step of opening the successor's tab.
func openStep(l landing.InProgress) landStep {
	return landStep{session: l.Session, land: l.Seq, step: "open"}
}

// restart opens the successor's tab, unless it is open, and then replaces the
// session with it.
func (s *server) restart(ctx context.Context, l landing.InProgress) error {
	if l.Next == "" {
		next, err := s.openSuccessor(ctx, l)
		if err != nil || next == "" {
			return err
		}
		l.Next = next
	}
	return s.steps.Replace(ctx, l)
}

// openSuccessor has the tab of a new session that starts from the hand-off
// opened and logged, once, and returns its token, "" when there is no tab. A
// token logged before a docket restart is used again, for the tab rex has under
// it if there is one.
func (s *server) openSuccessor(ctx context.Context, l landing.InProgress) (string, error) {
	step := openStep(l)
	if s.tried[step] {
		return "", nil
	}
	// Before the time limit starts, so that a start ahead does not use it up.
	s.startMu.Lock()
	defer s.startMu.Unlock()
	ctx, cancel := s.rex.Limited(ctx, "a restart")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return "", err
	}
	token := cmp.Or(l.Opening, newToken())
	defer s.markOpening(token)()
	window, err := s.findTab(ctx, l.Opening)
	// Not knowing whether the tab is open, look again at the next poll.
	if err != nil && l.Opening != "" {
		return "", err
	}
	s.tried[step] = true
	if err != nil {
		return "", s.failRestart(l, err)
	}
	old := l.Started
	start := logline.Started{Token: token, Window: window, Project: old.Project, Dir: old.Dir, Mode: old.Mode,
		Prompt: landing.SuccessorPrompt(old.Prompt, l.HandOff, landing.HandOffPath(s.logDir, l.Session), s.successorEnding(old.Token))}
	if start.Window == "" {
		if off, err := s.announceOpening(l, token); off || err != nil {
			// Rex was not asked: a line that failed is tried at the next poll.
			if err != nil {
				delete(s.tried, step)
			}
			return "", err
		}
		if start, err = s.openTab(ctx, start, s.successorName(l.Session, old.Token)); err != nil {
			return "", s.failRestart(l, err)
		}
	}
	if err := s.recordSessionStep(l.Session, logline.ActionStarted, start); err != nil {
		return "", err
	}
	return token, nil
}

// successorName is the name the session that takes over from session, which ran
// in the tab of token, is started with: "" for one with no name but that token.
// It takes mu.
func (s *server) successorName(session, token string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name := s.board.Session.Name(session); name != token {
		return name
	}
	return ""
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

// announceOpening records that rex is about to be asked for the tab of the
// token, unless the landing was stopped or a card calls it off. It
// takes mu, so that neither happens between check and line.
func (s *server) announceOpening(l landing.InProgress, token string) (off bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Landing.LandStoppedSince(l.Session, l.Seq) {
		return true, nil
	}
	if off, err := s.held().CallOffIfAsked(l.Session); off || err != nil {
		return off, err
	}
	_, err = s.recordStep(l.Session, logline.ActionRestartOpening, logline.RestartOpening{Tab: token})
	return false, err
}

// failRestart records why a restart step opened no tab, unless the landing was
// stopped. It takes mu.
func (s *server) failRestart(l landing.InProgress, cause error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Landing.LandStoppedSince(l.Session, l.Seq) {
		return nil
	}
	_, err := s.recordStep(l.Session, logline.ActionRestartFailed, logline.RestartFailed{Error: rex.Text(cause)})
	return err
}
