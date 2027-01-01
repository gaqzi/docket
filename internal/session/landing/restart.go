// A new session taking over from one that landed: opening its tab and closing
// the old one.

package landing

import (
	"cmp"
	"context"
	"errors"
	"fmt"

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
// opened and logged, once, and returns its tab label, "" when there is no tab,
// as also while the environment of its folder loads. A tab label logged before a
// docket restart is used again, for the tab rex has under it if there is one.
func (s Steps) openSuccessor(ctx context.Context, l InProgress) (string, error) {
	step := openStep(l)
	if s.Memory.taken[step] {
		return "", nil
	}
	key := fmt.Sprintf("restart %s %d", l.Session, l.Seq)
	// Rex is asked for a tab only once its tab label is logged, so only then can
	// it have one already, which is taken with no load.
	if l.Opening == "" {
		if ready, err := s.loadSuccessor(ctx, l, step, key); !ready {
			return "", err
		}
	}
	// Before the time limit starts, so that a start ahead does not use it up.
	s.StartMu.Lock()
	defer s.StartMu.Unlock()
	ctx, cancel := s.Limited(ctx, "a restart")
	defer cancel()
	if err := s.RefuseStep(); err != nil {
		return "", err
	}
	tabLabel := cmp.Or(l.Opening, s.NewTabLabel())
	defer s.MarkOpening(tabLabel)()
	tab, err := s.FindTab(ctx, l.Opening)
	// Not knowing whether the tab is open, look again at the next poll.
	if err != nil && l.Opening != "" {
		return "", err
	}
	if err == nil && tab == "" && l.Opening != "" {
		if ready, err := s.loadSuccessor(ctx, l, step, key); !ready {
			return "", err
		}
	}
	s.Memory.markTaken(step)
	if err != nil {
		s.Forget(key)
		return "", s.failRestart(l, err)
	}
	old := l.Started
	start := logline.Started{TabLabel: tabLabel, Tab: tab, Project: old.Project, Dir: old.Dir, Mode: old.Mode, Model: old.Model,
		Prompt: SuccessorPrompt(old.Prompt, l.HandOff, HandOffPath(s.LogDir, l.Session), s.Ending(old.TabLabel))}
	if start.Tab == "" {
		if off, err := s.announceOpening(l, tabLabel); off || err != nil {
			// Rex was not asked: a line that failed is tried at the next poll.
			if err != nil {
				s.Memory.forgetTaken(step)
			}
			return "", err
		}
		start, err = s.OpenTab(ctx, start, s.successorName(l.Session, old.TabLabel))
		s.Forget(key)
		if err != nil {
			return "", s.failRestart(l, err)
		}
	}
	if err := s.recordBegun(l.Session, logline.ActionStarted, start); err != nil {
		return "", err
	}
	return tabLabel, nil
}

// loadSuccessor reports whether the successor's folder has loaded, so that its
// tab can be asked for. It begins the load and does not wait for it, and records
// a load that failed as the restart's failure.
func (s Steps) loadSuccessor(ctx context.Context, l InProgress, step landStep, key string) (ready bool, err error) {
	ended, err := s.Load(ctx, key, l.Started.Dir)
	if !ended {
		return false, nil
	}
	if err == nil {
		return true, nil
	}
	// A load docket's stop ended is begun again at the next start of docket.
	if err := s.RefuseStep(); err != nil {
		return false, err
	}
	s.Memory.markTaken(step)
	s.Forget(key)
	return false, s.failRestart(l, err)
}

// successorName is the name the session that takes over from session id, which
// ran in the tab of tabLabel, is started with: "" for one with no name but that
// tab label. It takes a look.
func (s Steps) successorName(id, tabLabel string) (name string) {
	err := s.Look(func(held Held) error {
		if given := held.Sessions.Name(id); given != tabLabel {
			name = given
		}
		return nil
	})
	if err != nil {
		return ""
	}
	return name
}

// announceOpening records that rex is about to be asked for the tab of
// tabLabel, unless the landing was stopped or something calls it off. It takes one
// look, so that neither happens between check and line.
func (s Steps) announceOpening(l InProgress, tabLabel string) (off bool, err error) {
	err = s.Look(func(held Held) error {
		if held.Landings.LandStoppedSince(l.Session, l.Seq) {
			off = true
			return nil
		}
		if off, err = held.callOffIfDue(l.Session); off || err != nil {
			return err
		}
		return held.RecordBegun(l.Session, logline.ActionRestartOpening, logline.RestartOpening{TabLabel: tabLabel})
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
// posted or a branch handed in while the successor opened or the tab's blocks
// were listed calls the landing off instead, and a stopped landing keeps its
// tab. The caller holds the poll's lock.
func (s Steps) replace(ctx context.Context, l InProgress) (failed error) {
	if s.landStoppedSince(l.Session, l.Seq) {
		return nil
	}
	step := landStep{session: l.Session, land: l.Seq, step: "close"}
	settled := l.Closed || l.Left
	if !settled {
		if s.Memory.taken[step] {
			return nil
		}
		if off, err := s.callOffIfDue(l.Session); off || err != nil {
			return err
		}
	}
	// Taken on for a settled tab too, so that Close waits for the last line.
	ctx, cancel := s.Limited(ctx, "a close")
	defer cancel()
	if err := s.RefuseStep(); err != nil {
		return err
	}
	replaced := logline.Replaced{TabLabel: l.Next}
	if !settled {
		s.Memory.markTaken(step)
		defer func() { failed = errors.Join(failed, s.endClose(l.Session)) }()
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
	blocks, listErr := s.Closer.BlockCount(ctx, l.Started.Tab)
	if s.landStoppedSince(l.Session, l.Seq) {
		return "", true, nil
	}
	if off, err := s.takeClose(l.Session); off || err != nil {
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
		if err := s.Closer.CloseTab(ctx, l.Started.Tab); err != nil {
			return s.RexText(err), false, nil
		}
	}
	return "", false, s.recordOwnClose(l.Session, l.Started.Tab)
}

// takeClose is callOffIfDue before docket closes the session's old tab. When
// nothing calls the landing off, a branch handed in from here on does not
// either, until endClose. Both happen in one look, so that no hand-in comes in
// between.
func (s Steps) takeClose(id string) (off bool, err error) {
	err = s.Look(func(held Held) error {
		off, err = held.callOffIfDue(id)
		if !off && err == nil {
			s.Memory.markClosing(id)
		}
		return err
	})
	return off, err
}

// endClose takes back takeClose once the close is logged, or given up. It takes
// a look.
func (s Steps) endClose(id string) error {
	return s.Look(func(Held) error {
		delete(s.Memory.closing, id)
		return nil
	})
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

// recordOwnClose records that docket closed tab, the session's, unless
// Landings.CheckClosing refuses it. It takes a look.
func (s Steps) recordOwnClose(id, tab string) error {
	return s.Look(func(held Held) error {
		if err := held.Landings.CheckClosing(id); err != nil {
			return err
		}
		return held.RecordBegun(id, logline.ActionClosed, logline.Closed{Tab: tab})
	})
}
