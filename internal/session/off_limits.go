package session

import (
	"errors"
	"fmt"
)

// ErrWaiting is why docket types nothing into a session waiting on the owner.
var ErrWaiting = errors.New("the session is waiting on the owner")

// errDocketOff is why docket types nothing into a session when docket was turned
// off in the session since it last asked to land. It is an ErrWaiting, as docket
// cannot go by what such a session last said.
var errDocketOff = fmt.Errorf("docket was turned off in the session since it last asked to land, so docket cannot tell whether %w", ErrWaiting)

// OffLimitsInLanding is errDocketOff when docket was turned off in the session
// since it last asked to land, ErrWaiting for a session that waits on the owner,
// else nil.
func (s *Sessions) OffLimitsInLanding(id string) error {
	if s.OffSinceLand(id) {
		return errDocketOff
	}
	if s.IsWaiting(id) {
		return ErrWaiting
	}
	return nil
}

// OffLimits is ErrWaiting for a session that has docket turned off since its
// last state, or that waits on the owner, else nil.
func (s *Sessions) OffLimits(id string) error {
	if s.StateOff(id) || s.IsWaiting(id) {
		return ErrWaiting
	}
	return nil
}
