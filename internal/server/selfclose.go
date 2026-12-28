package server

import (
	"context"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/rex"
	"docket/internal/session/landing"
)

// closeLanded makes each close of a landed session's tab that is now due, none
// within landing.ReminderGrace of the server's start, for the reason reminders wait.
func (s *server) closeLanded(ctx context.Context) {
	if s.clock.Since(s.started) < landing.ReminderGrace {
		return
	}
	for _, c := range s.dueClosings() {
		if err := s.closeOwn(ctx, c); err != nil {
			errout.Printf(s.stderr, "cannot close the tab of session %s: %s\n", c.Session, rex.Text(err))
		}
	}
}

// dueClosings is landing.Landings.DueToClose. It takes mu.
func (s *server) dueClosings() []landing.Closing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landing.DueToClose()
}

// closeOwn closes the tab, once for the land, unless the close is no longer due
// when its turn comes or once the tab's blocks are listed, and records how that
// went. A tab of more than one block is not closed, but recorded as left to the
// owner. It shares the lock and the checks of the owner's close. The caller
// holds pollMu.
func (s *server) closeOwn(ctx context.Context, c landing.Closing) error {
	step := landStep{session: c.Session, land: c.Seq, step: "self-close"}
	if s.tried[step] {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	ctx, cancel := s.rex.Limited(ctx, "a close")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	if !s.stillDue(c) {
		return nil
	}
	blocks, err := s.rex.BlockCount(ctx, c.Window)
	if err != nil {
		s.tried[step] = true
		return s.recordCloseFailed(c.Session, err)
	}
	if blocks > 1 {
		s.tried[step] = true
		return s.recordSessionStep(c.Session, logline.ActionCloseLeft, struct{}{})
	}
	// The session may have gone busy, or the owner written to it, meanwhile.
	if !s.stillDue(c) {
		return nil
	}
	s.tried[step] = true
	if err := s.rex.CloseWindow(ctx, c.Window); err != nil {
		return s.recordCloseFailed(c.Session, err)
	}
	return s.recordOwnClose(c.Session, c.Window)
}

// recordCloseFailed tells stderr and the log that docket could not close the
// session's tab, for cause. It takes mu.
func (s *server) recordCloseFailed(session string, cause error) error {
	errout.Printf(s.stderr, "cannot close the tab of session %s: %s\n", session, rex.Text(cause))
	return s.recordSessionStep(session, logline.ActionCloseFailed, logline.CloseFailed{Error: rex.Text(cause)})
}

// stillDue reports whether the closing is due, as landing.Landings.Due says.
// It takes mu.
func (s *server) stillDue(c landing.Closing) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, due := s.board.Landing.Due(c.Session)
	return due && held == c
}
