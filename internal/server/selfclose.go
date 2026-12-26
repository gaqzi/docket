package server

import (
	"context"
	"fmt"

	"docket/internal/board"
)

// closeLanded makes each close of a landed session's tab that is now due, none
// within reminderGrace of the server's start, for the reason reminders wait.
func (s *server) closeLanded(ctx context.Context) {
	if s.clock.Since(s.started) < reminderGrace {
		return
	}
	for _, c := range s.dueClosings() {
		if err := s.closeOwn(ctx, c); err != nil {
			_, _ = fmt.Fprintf(s.stderr, "cannot close the tab of session %s: %s\n", c.Session, rexText(err)) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
		}
	}
}

// dueClosings is board.State.DueClosings. It takes mu.
func (s *server) dueClosings() []board.Closing {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.DueClosings()
}

// closeOwn closes the tab, once for the land, unless the close is no longer due
// when its turn comes or once the tab's blocks are listed, and records how that
// went. A tab of more than one block is not closed, but recorded as left to the
// owner. It shares the lock and the checks of the owner's close. The caller
// holds pollMu.
func (s *server) closeOwn(ctx context.Context, c board.Closing) error {
	step := landStep{session: c.Session, land: c.Seq, step: "self-close"}
	if s.tried[step] {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	ctx, cancel := s.rex.limited(ctx, "a close")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	if !s.stillDue(c) {
		return nil
	}
	blocks, err := s.rex.blockCount(ctx, c.Window)
	if err != nil {
		s.tried[step] = true
		return s.recordCloseFailed(c.Session, err)
	}
	if blocks > 1 {
		s.tried[step] = true
		return s.recordSessionStep(c.Session, board.ActionCloseLeft, struct{}{})
	}
	// The session may have gone busy, or the owner written to it, meanwhile.
	if !s.stillDue(c) {
		return nil
	}
	s.tried[step] = true
	if err := s.rex.closeWindow(ctx, c.Window); err != nil {
		return s.recordCloseFailed(c.Session, err)
	}
	return s.recordOwnClose(c.Session, c.Window)
}

// recordCloseFailed tells stderr and the log that docket could not close the
// session's tab, for cause. It takes mu.
func (s *server) recordCloseFailed(session string, cause error) error {
	_, _ = fmt.Fprintf(s.stderr, "cannot close the tab of session %s: %s\n", session, rexText(cause)) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	return s.recordSessionStep(session, board.ActionCloseFailed, board.CloseFailed{Error: rexText(cause)})
}

// stillDue reports whether the closing is due, as board.State.DueClosing says.
// It takes mu.
func (s *server) stillDue(c board.Closing) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, due := s.board.DueClosing(c.Session)
	return due && held == c
}
