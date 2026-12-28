// A new session taking over from one that landed: closing the old tab.

package landing

import (
	"context"

	"docket/internal/logline"
)

// Replace closes the session's old tab, once and unless it is closed or was
// left to the owner, and records that the successor has replaced it. A card
// posted while the successor opened or the tab's blocks were listed calls the
// landing off instead, and a stopped landing keeps its tab. The caller holds the
// poll's lock.
func (s Steps) Replace(ctx context.Context, l InProgress) error {
	if s.landStoppedSince(l.Session, l.Seq) {
		return nil
	}
	step := landStep{session: l.Session, land: l.Seq, step: "close"}
	settled := l.Closed || l.Left
	if !settled {
		if s.Memory.taken[step] {
			return nil
		}
		if off, err := s.callOffIfAsked(l.Session); off || err != nil {
			return err
		}
	}
	// Taken on for a settled tab too, so that Close waits for the last line.
	ctx, cancel := s.Limited(ctx, "a close")
	defer cancel()
	if err := s.RefuseStep(); err != nil {
		return err
	}
	replaced := logline.Replaced{Tab: l.Next}
	if !settled {
		s.Memory.markTaken(step)
		closeError, halted, err := s.closeReplaced(ctx, l)
		if halted || err != nil {
			return err
		}
		replaced.CloseError = closeError
	}
	return s.recordBegun(l.Session, logline.ActionReplaced, replaced)
}

// closeReplaced closes the old tab of a restart and records that, or records
// that the tab is left to the owner, as it is split or its session picked up a
// message since it asked to land. A tab rex does not find when it lists the
// blocks is recorded as closed, with no close asked of rex. closeError says why
// the tab is still open when rex could not list its blocks or close it. halted
// says that the landing was stopped or called off while rex listed the blocks.
func (s Steps) closeReplaced(ctx context.Context, l InProgress) (closeError string, halted bool, err error) {
	blocks, listErr := s.Closer.BlockCount(ctx, l.Started.Window)
	if s.landStoppedSince(l.Session, l.Seq) {
		return "", true, nil
	}
	if off, err := s.callOffIfAsked(l.Session); off || err != nil {
		return "", true, err
	}
	if listErr != nil {
		return s.RexText(listErr), false, nil
	}
	// Asked after the list, so that a message picked up while rex lists counts.
	if blocks > 1 || blocks > 0 && s.claimedMessageSinceLand(l.Session) {
		return "", false, s.recordBegun(l.Session, logline.ActionCloseLeft, struct{}{})
	}
	if blocks > 0 {
		if err := s.Closer.CloseWindow(ctx, l.Started.Window); err != nil {
			return s.RexText(err), false, nil
		}
	}
	return "", false, s.recordOwnClose(l.Session, l.Started.Window)
}

// claimedMessageSinceLand is Landings.ClaimedMessageSinceLand. It takes a look.
func (s Steps) claimedMessageSinceLand(id string) (claimed bool) {
	err := s.Look(func(held Held) error {
		claimed = held.Landings.ClaimedMessageSinceLand(id)
		return nil
	})
	// A look that fails leaves the tab, as a claimed message does.
	return err != nil || claimed
}

// recordOwnClose records that docket closed the session's tab, which was the
// window, unless Landings.CheckClosing refuses it. It takes a look.
func (s Steps) recordOwnClose(id, window string) error {
	return s.Look(func(held Held) error {
		if err := held.Landings.CheckClosing(id); err != nil {
			return err
		}
		return held.RecordBegun(id, logline.ActionClosed, logline.Closed{Window: window})
	})
}
