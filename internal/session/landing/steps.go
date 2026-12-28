// The steps docket takes to land a session, in their order, with Rex and the
// hand-off's file handed in: what they are made of, and the typing of a land.

package landing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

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
	// PressEnter presses Enter in the block.
	PressEnter(ctx context.Context, block string) error
}

// Closer is what a step closes a tab with; rex.Program is one.
type Closer interface {
	// BlockCount returns how many blocks the window holds, 0 for one Rex does
	// not find.
	BlockCount(ctx context.Context, window string) (int, error)
	// CloseWindow closes the window. One Rex does not find is already closed.
	CloseWindow(ctx context.Context, window string) error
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
	// Release takes the running mark from the session's land.
	Release func(session string)
}

// Look runs f with the state locked, and gives it back.
type Look func(f func(Held) error) error

// Steps takes the steps of a landing. It is made once, with each field set. No
// step calls Rex in a look. What Memory holds is guarded by the poll's lock, which
// the server holds round every call of Follow and CloseLanded.
type Steps struct {
	Typist Typist
	Look   Look
	Closer Closer
	// StartMu lets one start run at a time, and is held by the page's start and
	// the scheduler's too. It is taken after the poll's lock and before the state's.
	StartMu sync.Locker
	// CloseMu lets one close of a tab run at a time, and is held by the owner's
	// own close too. It is taken after the poll's lock and before the state's.
	CloseMu sync.Locker
	// LogDir is the folder of the log, which the hand-offs are beside.
	LogDir string
	// RefuseStep fails once docket is stopping, as no step with Rex begins then.
	RefuseStep func() error
	// RemoveHandOff removes the hand-off file at path, if there is one.
	RemoveHandOff func(path string) error
	// ReadHandOff returns the content of the session's hand-off file, "" when
	// there is none. It fails with ErrTooLarge for one over its limit.
	ReadHandOff func(session string) (text string, err error)
	// Stderr takes what no reply and no line says.
	Stderr io.Writer
	// Now is the time, and SinceStart how long ago docket started.
	Now        func() time.Time
	SinceStart func() time.Duration
	// FindTab makes sure Rex's session is there and returns the window of the tab
	// it has under the token, "" when it has none or the token is "".
	FindTab func(ctx context.Context, token string) (string, error)
	// OpenTab has Rex open the tab start describes, its session called name, or
	// by the token when name is "", and returns start with its window.
	OpenTab func(ctx context.Context, start logline.Started, name string) (logline.Started, error)
	// MarkOpening says that the token's tab is being opened, until done is called.
	MarkOpening func(token string) (done func())
	// NewToken returns the token of a new tab.
	NewToken func() string
	// Ending is what ends the first prompt of the session that replaces the one
	// in the tab of token. It is not called in a look.
	Ending func(token string) string
	// Memory is what was tried and pasted of each request for a hand-off, and the
	// steps Rex was asked for.
	Memory *Memory
	// Limited gives the context of a step with Rex, named by use, its time
	// limit. The returned func ends it.
	Limited func(ctx context.Context, use string) (context.Context, context.CancelFunc)
	// RexText is an error of Rex as docket shows it, RexReason why Rex failed,
	// and CouldNot says that Rex could not do what.
	RexText, RexReason func(error) string
	CouldNot           func(what string) string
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
		_, err = s.typeIntoSession(ctx, id, since, block, LandMessage(s.LogDir, id))
	}
	if err != nil {
		if logErr := s.recordBegun(id, logline.ActionLandFailed, struct{}{}); logErr != nil {
			err = errors.Join(err, fmt.Errorf("cannot log %s of session %s: %w", logline.ActionLandFailed, id, logErr))
		}
		return false, &FailureError{Text: cannotTypeText, Cause: err}
	}
	return true, s.recordBegun(id, logline.ActionLandTyped, struct{}{})
}

// typeIntoSession types line into the session's block, for a step begun at seq
// since. It fails with errStopped when the landing was stopped after that, and as
// session.Sessions.OffLimitsInLanding does, in either case without pressing
// Enter; pasted says that the line was pasted before that. It takes a look for
// each of the two.
func (s Steps) typeIntoSession(ctx context.Context, id string, since int, block, line string) (pasted bool, err error) {
	return s.Typist.TypeUnlessHeld(ctx, block, line, func() error {
		if err := s.checkStopped(id, since); err != nil {
			return err
		}
		return s.offLimits(id)
	})
}

// offLimits is session.Sessions.OffLimitsInLanding. It takes a look.
func (s Steps) offLimits(id string) error {
	return s.Look(func(held Held) error { return held.Sessions.OffLimitsInLanding(id) })
}

// landStoppedSince is Landings.LandStoppedSince, by which a step under way,
// begun at seq, learns that it is to go no further. It takes a look.
func (s Steps) landStoppedSince(id string, seq int) bool {
	return s.checkStopped(id, seq) != nil
}

// checkStopped fails with errStopped when the landing of the session was
// stopped after seq since. It takes a look.
func (s Steps) checkStopped(id string, since int) error {
	return s.Look(func(held Held) error {
		if held.Landings.LandStoppedSince(id, since) {
			return errStopped
		}
		return nil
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
func (s Steps) recordBegun(id, kind string, data any) error {
	return s.Look(func(held Held) error { return held.RecordBegun(id, kind, data) })
}
