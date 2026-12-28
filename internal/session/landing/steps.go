// The steps docket takes to land a session, in their order, with Rex and the
// hand-off's file handed in.

package landing

import (
	"context"
	"errors"
	"fmt"

	"docket/internal/logline"
	"docket/internal/session"
)

// The texts a land that cannot be typed is answered with.
const (
	tabGoneText    = "Docket cannot find this session's tab."
	cannotTypeText = "Docket could not type into this session's tab."
)

// errStopped is why docket goes no further with a landing stopped meanwhile.
var errStopped = errors.New("the session was removed or has ended")

// FailureError is a land that failed: Text is what the owner is told, and Cause why.
type FailureError struct {
	Text  string
	Cause error
}

func (e *FailureError) Error() string { return e.Text }

// Unwrap returns Cause.
func (e *FailureError) Unwrap() error { return e.Cause }

// Typist is what a step has Rex do; rex.Program is one.
type Typist interface {
	// FocusedBlock returns the focused block of the window.
	FocusedBlock(ctx context.Context, window string) (string, error)
	// TypeUnlessHeld types line into the block, unless mayType fails: before the
	// line is pasted nothing is typed, and after it Enter is not pressed. pasted
	// says that the line was pasted before that.
	TypeUnlessHeld(ctx context.Context, block, line string, mayType func() error) (pasted bool, err error)
}

// Held is what docket holds, for as long as one look lasts. Nothing of a Held is
// kept after its look: a new log file gives docket a new State, so a kept pointer
// would ask the old one.
type Held struct {
	Landings *Landings
	Sessions *session.Sessions
	// Record writes a line. RecordBegun writes one of a step that has begun, also
	// while docket stops.
	Record, RecordBegun func(session, kind string, data any) error
}

// Look runs f with the state locked, and gives it back.
type Look func(f func(Held) error) error

// Steps takes the steps of a landing. It is made once, with each field set. No
// step calls Rex in a look.
type Steps struct {
	Typist Typist
	Look   Look
	// LogDir is the folder of the log, which the hand-offs are beside.
	LogDir string
	// RefuseStep fails once docket is stopping, as no step with Rex begins then.
	RefuseStep func() error
	// RemoveHandOff removes the hand-off file at path, if there is one.
	RemoveHandOff func(path string) error
}

// Land types the land message into the window, for a land of the session begun at
// seq since, logging the request before and the outcome after. typed says that
// the message was submitted, which it can be even when Land fails. It fails with
// a FailureError when the tab is not found or cannot be typed into.
func (s Steps) Land(ctx context.Context, id, window string, since int) (typed bool, err error) {
	if err := s.RefuseStep(); err != nil {
		return false, err
	}
	block, err := s.Typist.FocusedBlock(ctx, window)
	if err != nil {
		return false, &FailureError{Text: tabGoneText, Cause: err}
	}
	if err := s.recordLandRequest(id, since); err != nil {
		return false, err
	}
	err = s.RemoveHandOff(HandOffPath(s.LogDir, id))
	if err == nil {
		_, err = s.TypeIntoSession(ctx, id, since, block, LandMessage(s.LogDir, id))
	}
	if err != nil {
		if logErr := s.recordBegun(id, logline.ActionLandFailed); logErr != nil {
			err = errors.Join(err, fmt.Errorf("cannot log %s of session %s: %w", logline.ActionLandFailed, id, logErr))
		}
		return false, &FailureError{Text: cannotTypeText, Cause: err}
	}
	return true, s.recordBegun(id, logline.ActionLandTyped)
}

// TypeIntoSession types line into the session's block, for a step begun at seq
// since. It fails with errStopped when the landing was stopped after that, and as
// session.Sessions.OffLimitsInLanding does, in either case without pressing
// Enter; pasted says that the line was pasted before that. It takes a look for
// each of the two.
func (s Steps) TypeIntoSession(ctx context.Context, id string, since int, block, line string) (pasted bool, err error) {
	return s.Typist.TypeUnlessHeld(ctx, block, line, func() error {
		if err := s.Look(func(held Held) error {
			if held.Landings.LandStoppedSince(id, since) {
				return errStopped
			}
			return nil
		}); err != nil {
			return err
		}
		return s.Look(func(held Held) error { return held.Sessions.OffLimitsInLanding(id) })
	})
}

// recordLandRequest records that the session asks to land, unless its landing was
// stopped after seq since, Landings.MayLand now refuses it or the session is
// waiting: each can change while rex looks for the tab. It takes one look, so that
// none changes between check and line.
func (s Steps) recordLandRequest(id string, since int) error {
	return s.Look(func(held Held) error {
		if held.Landings.LandStoppedSince(id, since) {
			return &FailureError{Text: cannotTypeText, Cause: errStopped}
		}
		// This land's own mark is not another land under way.
		if _, err := held.Landings.MayLand(id, false); err != nil {
			return err
		}
		if held.Sessions.IsWaiting(id) {
			return &FailureError{Text: cannotTypeText, Cause: session.ErrWaiting}
		}
		return held.Record(id, logline.ActionLandRequested, struct{}{})
	})
}

// recordBegun records a line of the session, of a step that has begun.
func (s Steps) recordBegun(id, kind string) error {
	return s.Look(func(held Held) error { return held.RecordBegun(id, kind, struct{}{}) })
}
