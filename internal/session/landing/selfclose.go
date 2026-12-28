// The close of a landed session's tab that docket makes on its own.

package landing

import (
	"context"

	"docket/internal/errout"
	"docket/internal/logline"
)

// CloseLanded makes each close of a landed session's tab that is now due, none
// within reminderGrace of docket's start, for the reason reminders wait. The
// caller holds the poll's lock.
func (s Steps) CloseLanded(ctx context.Context) {
	if s.SinceStart() < reminderGrace {
		return
	}
	for _, c := range s.dueClosings() {
		if err := s.closeOwn(ctx, c); err != nil {
			errout.Printf(s.Stderr, "cannot close the tab of session %s: %s\n", c.Session, s.RexText(err))
		}
	}
}

// dueClosings is Landings.DueToClose, none when the look fails. It takes a look.
func (s Steps) dueClosings() (closings []Closing) {
	if s.Look(func(held Held) error {
		closings = held.Landings.DueToClose()
		return nil
	}) != nil {
		return nil
	}
	return closings
}

// closeOwn closes the tab, once for the land, unless the close is no longer due
// when its turn comes or once the tab's blocks are listed, and records how that
// went. A tab of more than one block is not closed, but recorded as left to the
// owner. It shares the lock and the checks of the owner's close. The caller
// holds the poll's lock.
func (s Steps) closeOwn(ctx context.Context, c Closing) error {
	step := landStep{session: c.Session, land: c.Seq, step: "self-close"}
	if s.Memory.taken[step] {
		return nil
	}
	s.CloseMu.Lock()
	defer s.CloseMu.Unlock()
	ctx, cancel := s.Limited(ctx, "a close")
	defer cancel()
	if err := s.RefuseStep(); err != nil {
		return err
	}
	if !s.stillDue(c) {
		return nil
	}
	blocks, err := s.Closer.BlockCount(ctx, c.Window)
	if err != nil {
		s.Memory.markTaken(step)
		return s.recordCloseFailed(c.Session, err)
	}
	if blocks > 1 {
		s.Memory.markTaken(step)
		return s.recordBegun(c.Session, logline.ActionCloseLeft, struct{}{})
	}
	// The session may have gone busy, or the owner written to it, meanwhile.
	if !s.stillDue(c) {
		return nil
	}
	s.Memory.markTaken(step)
	if err := s.Closer.CloseWindow(ctx, c.Window); err != nil {
		return s.recordCloseFailed(c.Session, err)
	}
	return s.recordOwnClose(c.Session, c.Window)
}

// recordCloseFailed tells stderr and the log that docket could not close the
// session's tab, for cause. It takes a look.
func (s Steps) recordCloseFailed(id string, cause error) error {
	errout.Printf(s.Stderr, "cannot close the tab of session %s: %s\n", id, s.RexText(cause))
	return s.recordBegun(id, logline.ActionCloseFailed, logline.CloseFailed{Error: s.RexText(cause)})
}

// stillDue reports whether the closing is due, as Landings.Due says. It takes a
// look.
func (s Steps) stillDue(c Closing) (still bool) {
	err := s.Look(func(held Held) error {
		current, due := held.Landings.Due(c.Session)
		still = due && current == c
		return nil
	})
	return err == nil && still
}
