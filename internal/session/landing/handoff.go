// The wait for a landing's hand-off: looking for it, taking it and calling the
// landing off.

package landing

import (
	"context"
	"errors"
	"time"

	"docket/internal/errout"
	"docket/internal/logline"
)

// reminderGrace is how long after its start docket types no reminder, so that a
// session that began to wait, or turned docket off, while docket was down can
// say so. It must be longer than the interval the mod sends a state or off post
// again at: POLL_MS in mod/hooks/register.tsx.
const reminderGrace = 10 * time.Second

// ErrTooLarge is a hand-off file over the limit of its reader. Its text is the
// error of the restart.failed line.
var ErrTooLarge = errors.New("the hand-off is larger than 1 MiB")

// Follow takes the next steps of the landing. The caller holds the poll's lock.
func (s Steps) Follow(ctx context.Context, l InProgress) error {
	// Stopped since the poll listed it.
	if s.landStoppedSince(l.Session, l.Seq) {
		return nil
	}
	// Once the tab is closed, nothing calls the landing off any more. A tab
	// asked for before a docket restart is looked for first, so that an open
	// one is logged; opening or closing then checks.
	if !l.Closed && !s.mayHaveUnloggedTab(l) {
		if off, err := s.callOffIfDue(l.Session); off || err != nil {
			return err
		}
	}
	if l.HandOff != "" {
		return s.restart(ctx, l)
	}
	content, err := s.ReadHandOff(l.Session)
	if errors.Is(err, ErrTooLarge) {
		return s.failHandOff(l, err)
	}
	if err != nil {
		return err
	}
	handOff, complete := ParseHandOff(content)
	switch {
	case complete:
		return s.takeHandOff(ctx, l, handOff)
	case s.reminderDue(l):
		return s.askAgain(ctx, l)
	}
	return nil
}

// reminderDue reports whether the landing is now to be asked for its missing
// hand-off.
func (s Steps) reminderDue(l InProgress) bool {
	return l.ReminderDue(s.Now()) && s.SinceStart() >= reminderGrace
}

// callOffIfDue calls the landing of the session off when something calls for it:
// a thread posted or a branch handed in since its land. It can then land again.
// off says that it did, even if the line could not be logged. It takes a look.
func (s Steps) callOffIfDue(id string) (off bool, err error) {
	err = s.Look(func(held Held) error {
		off, err = held.callOffIfDue(id)
		return err
	})
	return off, err
}

// callOffIfDue is Steps.callOffIfDue inside a look.
func (h Held) callOffIfDue(id string) (off bool, err error) {
	line := logline.CalledOff{Thread: h.Landings.NewAsk(id)}
	if branch := h.Landings.NewBranch(id); line.Thread == "" && branch != "" {
		line = logline.CalledOff{Format: logline.FormatCalledOffBranch, Branch: branch}
	}
	if line == (logline.CalledOff{}) {
		return false, nil
	}
	// Called off already, by a hand-in beside a step with rex.
	if _, open := h.openLanding(id); !open {
		return true, nil
	}
	if err := h.Record(id, logline.ActionLandCalledOff, line); err != nil {
		return true, err
	}
	h.Release(id)
	return true, nil
}

// HandedIn takes that the session has handed in a branch: it calls the landing
// of the session off at once, while docket waits for its hand-off and while it
// restarts the session, but not while a tab asked for is still to be logged, as
// then only the look, which logs it first, calls off. Nor while docket closes
// the old tab, when an ask calls nothing off either. It is called inside a look,
// also beside a step with rex.
func (s Steps) HandedIn(held Held, id string) error {
	l, open := held.openLanding(id)
	if !open || l.Closed || l.Opening != "" && l.Next == "" || s.Memory.closing[id] {
		return nil
	}
	_, err := held.callOffIfDue(id)
	return err
}

// takeHandOff records the complete hand-off and, when there is something to
// hand over, restarts the session from it.
func (s Steps) takeHandOff(ctx context.Context, l InProgress, handOff string) error {
	current, restart, err := s.recordHandOff(l, handOff)
	if err != nil || !restart {
		return err
	}
	return s.restart(ctx, current)
}

// recordHandOff records the complete hand-off of the landing, unless the board
// holds it already, as after the end of the session. restart says that the
// landing returned is still open and has something to hand over. It takes a
// look.
func (s Steps) recordHandOff(l InProgress, handOff string) (current InProgress, restart bool, err error) {
	err = s.Look(func(held Held) error {
		found, open := held.openLanding(l.Session)
		if !open || found.Seq != l.Seq {
			return nil
		}
		if found.HandOff == "" {
			if err := held.Record(l.Session, logline.ActionHandOffComplete, logline.HandOffComplete{HandOff: handOff}); err != nil {
				return err
			}
			found.HandOff = handOff
		}
		current, restart = found, found.HandOff != ""
		return nil
	})
	return current, restart, err
}

// failHandOff records why the hand-off of the landing cannot be taken, which
// ends the landing, unless it was stopped, is over or has its hand-off by now. A
// card posted or a branch handed in since the land calls it off instead. It takes
// a look.
func (s Steps) failHandOff(l InProgress, cause error) error {
	return s.Look(func(held Held) error {
		current, open := held.openLanding(l.Session)
		if !open || current.Seq != l.Seq || current.HandOff != "" {
			return nil
		}
		if off, err := held.callOffIfDue(l.Session); off || err != nil {
			return err
		}
		return held.Record(l.Session, logline.ActionRestartFailed, logline.RestartFailed{Error: cause.Error()})
	})
}

// openLanding returns the session's entry of Landings.Open, and whether it has
// one.
func (h Held) openLanding(id string) (InProgress, bool) {
	for _, l := range h.Landings.Open() {
		if l.Session == id {
			return l, true
		}
	}
	return InProgress{}, false
}

// LookForLastHandOff takes, before the end of the session is recorded, a last
// look at a landing with no finished hand-off: a card posted or a branch handed
// in since the land calls it off, else a complete hand-off file is recorded, and
// one that is too large is recorded as a failed restart. A file that cannot be
// read is written to stderr and counts as not complete. It is called inside a
// look, and takes none.
func (s Steps) LookForLastHandOff(held Held, id string) error {
	l, open := held.openLanding(id)
	if !open || l.HandOff != "" {
		return nil
	}
	if off, err := held.callOffIfDue(id); off || err != nil {
		return err
	}
	content, err := s.ReadHandOff(id)
	if errors.Is(err, ErrTooLarge) {
		return held.Record(id, logline.ActionRestartFailed, logline.RestartFailed{Error: err.Error()})
	}
	if err != nil {
		errout.Printf(s.Stderr, "cannot take the last hand-off of session %s: %v\n", id, err)
		return nil
	}
	handOff, complete := ParseHandOff(content)
	if !complete {
		return nil
	}
	return held.Record(id, logline.ActionHandOffComplete, logline.HandOffComplete{HandOff: handOff})
}
