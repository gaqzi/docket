// A new session taking over from one that landed: opening its tab and closing
// the old one.

package landing

import (
	"cmp"
	"context"

	"docket/internal/logline"
)

// openStep is the step of opening the successor's tab.
func openStep(l InProgress) landStep {
	return landStep{session: l.Session, land: l.Seq, step: "open"}
}

// mayHaveUnloggedTab says that rex was asked for the successor's tab by a
// process that logged no start of it, and this one has not looked yet.
func (s Steps) mayHaveUnloggedTab(l InProgress) bool {
	return l.Opening != "" && l.Next == "" && !s.Memory.taken[openStep(l)]
}

// restart opens the successor's tab, unless it is open, and then replaces the
// session with it.
func (s Steps) restart(ctx context.Context, l InProgress) error {
	if l.Next == "" {
		next, err := s.openSuccessor(ctx, l)
		if err != nil || next == "" {
			return err
		}
		l.Next = next
	}
	return s.replace(ctx, l)
}

// openSuccessor has the tab of a new session that starts from the hand-off
// opened and logged, once, and returns its token, "" when there is no tab. A
// token logged before a docket restart is used again, for the tab rex has under
// it if there is one.
func (s Steps) openSuccessor(ctx context.Context, l InProgress) (string, error) {
	step := openStep(l)
	if s.Memory.taken[step] {
		return "", nil
	}
	// Before the time limit starts, so that a start ahead does not use it up.
	s.StartMu.Lock()
	defer s.StartMu.Unlock()
	ctx, cancel := s.Limited(ctx, "a restart")
	defer cancel()
	if err := s.RefuseStep(); err != nil {
		return "", err
	}
	token := cmp.Or(l.Opening, s.NewToken())
	defer s.MarkOpening(token)()
	window, err := s.FindTab(ctx, l.Opening)
	// Not knowing whether the tab is open, look again at the next poll.
	if err != nil && l.Opening != "" {
		return "", err
	}
	s.Memory.markTaken(step)
	if err != nil {
		return "", s.failRestart(l, err)
	}
	old := l.Started
	start := logline.Started{Token: token, Window: window, Project: old.Project, Dir: old.Dir, Mode: old.Mode,
		Prompt: SuccessorPrompt(old.Prompt, l.HandOff, HandOffPath(s.LogDir, l.Session), s.Ending(old.Token))}
	if start.Window == "" {
		if off, err := s.announceOpening(l, token); off || err != nil {
			// Rex was not asked: a line that failed is tried at the next poll.
			if err != nil {
				s.Memory.forgetTaken(step)
			}
			return "", err
		}
		if start, err = s.OpenTab(ctx, start, s.successorName(l.Session, old.Token)); err != nil {
			return "", s.failRestart(l, err)
		}
	}
	if err := s.recordBegun(l.Session, logline.ActionStarted, start); err != nil {
		return "", err
	}
	return token, nil
}

// successorName is the name the session that takes over from session id, which
// ran in the tab of token, is started with: "" for one with no name but that
// token. It takes a look.
func (s Steps) successorName(id, token string) (name string) {
	err := s.Look(func(held Held) error {
		if given := held.Sessions.Name(id); given != token {
			name = given
		}
		return nil
	})
	if err != nil {
		return ""
	}
	return name
}

// announceOpening records that rex is about to be asked for the tab of the
// token, unless the landing was stopped or a card calls it off. It takes one
// look, so that neither happens between check and line.
func (s Steps) announceOpening(l InProgress, token string) (off bool, err error) {
	err = s.Look(func(held Held) error {
		if held.Landings.LandStoppedSince(l.Session, l.Seq) {
			off = true
			return nil
		}
		if off, err = held.callOffIfAsked(l.Session); off || err != nil {
			return err
		}
		return held.RecordBegun(l.Session, logline.ActionRestartOpening, logline.RestartOpening{Token: token})
	})
	return off, err
}

// failRestart records why a restart step opened no tab, unless the landing was
// stopped. It takes a look.
func (s Steps) failRestart(l InProgress, cause error) error {
	return s.Look(func(held Held) error {
		if held.Landings.LandStoppedSince(l.Session, l.Seq) {
			return nil
		}
		return held.RecordBegun(l.Session, logline.ActionRestartFailed, logline.RestartFailed{Error: s.RexText(cause)})
	})
}

// replace closes the session's old tab, once and unless it is closed or was
// left to the owner, and records that the successor has replaced it. A card
// posted while the successor opened or the tab's blocks were listed calls the
// landing off instead, and a stopped landing keeps its tab. The caller holds the
// poll's lock.
func (s Steps) replace(ctx context.Context, l InProgress) error {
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
	replaced := logline.Replaced{Token: l.Next}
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
