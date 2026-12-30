// Asking a landing's tab again for its missing hand-off.

package landing

import (
	"cmp"
	"context"
	"errors"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/session"
)

// Memory is what Steps remembers from one poll to the next of the requests for a
// hand-off and of the steps it has taken. Its zero value remembers none.
type Memory struct {
	// tried holds each request rex was asked to type, so that none is typed
	// twice when its line cannot be logged.
	tried map[request]bool
	// heldEnter holds, by the request, the block it was pasted into with its
	// Enter held back. It covers a handoff.pasted line that could not be logged.
	heldEnter map[request]string
	// taken holds each open, close and self-close of a land that rex was asked
	// for, so that none is taken twice when its line cannot be logged.
	taken map[landStep]bool
	// closing holds each session whose old tab docket is closing. Unlike the
	// rest, which the poll's lock guards, it is read and written in looks.
	closing map[string]bool
}

// landStep names a step rex takes for the land whose land.typed line is at
// land.
type landStep struct {
	session string
	land    int
	step    string
}

func (m *Memory) markTaken(step landStep) {
	if m.taken == nil {
		m.taken = map[landStep]bool{}
	}
	m.taken[step] = true
}

func (m *Memory) forgetTaken(step landStep) {
	delete(m.taken, step)
}

func (m *Memory) markClosing(id string) {
	if m.closing == nil {
		m.closing = map[string]bool{}
	}
	m.closing[id] = true
}

// request names the request for the hand-off of the land whose land.typed line
// is at land.
type request struct {
	session string
	land    int
}

func (m *Memory) markTried(r request) {
	if m.tried == nil {
		m.tried = map[request]bool{}
	}
	m.tried[r] = true
}

func (m *Memory) holdEnter(r request, block string) {
	if m.heldEnter == nil {
		m.heldEnter = map[request]string{}
	}
	m.heldEnter[r] = block
}

// askAgain asks the session's tab for the hand-off, once, and records how that
// went. It does nothing while the session waits, or when docket was turned off in
// the session since it last asked to land, except to record a paste whose Enter
// that held back.
func (s Steps) askAgain(ctx context.Context, l InProgress) error {
	r := request{session: l.Session, land: l.Seq}
	if s.Memory.tried[r] || s.offLimits(l.Session) != nil {
		return nil
	}
	ctx, cancel := s.Limited(ctx, "a request for the hand-off")
	defer cancel()
	if err := s.RefuseStep(); err != nil {
		return err
	}
	err := s.typeRequest(ctx, l, r)
	if errors.Is(err, session.ErrWaiting) {
		return s.recordHeldPaste(l, r)
	}
	if s.checkAwaited(l) != nil {
		return nil
	}
	s.Memory.markTried(r)
	if err != nil {
		errout.Printf(s.Stderr, "cannot ask session %s for its hand-off: %s\n", l.Session, s.RexText(err))
		return s.recordBegun(l.Session, logline.ActionHandOffAskFailed,
			logline.AskFailed{Error: s.CouldNot("ask for the hand-off: " + s.RexReason(err))})
	}
	return s.recordBegun(l.Session, logline.ActionHandOffAskedAgain, struct{}{})
}

// recordHeldPaste records the block the request was pasted into, if it was and
// the landing was not stopped, so that a restarted docket presses Enter alone.
// It takes a look. The caller is between Limited and the call of its func.
func (s Steps) recordHeldPaste(l InProgress, r request) error {
	block, pasted := s.Memory.heldEnter[r]
	if !pasted {
		return nil
	}
	return s.Look(func(held Held) error {
		if held.Landings.LandStoppedSince(l.Session, l.Seq) {
			return nil
		}
		return held.RecordBegun(l.Session, logline.ActionHandOffPasted, logline.HandOffPasted{Block: block})
	})
}

// typeRequest types the request for the hand-off into the session's tab. A
// request already pasted, whose Enter was held back, gets Enter alone.
func (s Steps) typeRequest(ctx context.Context, l InProgress, r request) error {
	if block := cmp.Or(s.Memory.heldEnter[r], l.Pasted); block != "" {
		return s.Typist.PressEnter(ctx, block)
	}
	block, err := s.Typist.FocusedBlock(ctx, l.Started.Tab)
	if err != nil {
		return err
	}
	goOn := func() error { return s.checkAwaited(l) }
	pasted, err := s.typeIntoSession(ctx, l.Session, goOn, block, HandOffRequest(s.LogDir, l.Session))
	if pasted && errors.Is(err, session.ErrWaiting) {
		s.Memory.holdEnter(r, block)
	}
	return err
}

// checkAwaited fails with errStopped unless docket still waits for the hand-off
// of the landing: it has not been stopped, and nothing has called it off. It
// takes a look.
func (s Steps) checkAwaited(l InProgress) error {
	return s.Look(func(held Held) error {
		current, open := held.openLanding(l.Session)
		if held.Landings.LandStoppedSince(l.Session, l.Seq) || !open || current.Seq != l.Seq {
			return errStopped
		}
		return nil
	})
}
