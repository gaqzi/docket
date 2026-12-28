package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/rex"
)

// The texts a land that rex fails is answered with.
const (
	tabGoneText    = "Docket cannot find this session's tab."
	cannotTypeText = "Docket could not type into this session's tab."
)

// landMessage is what docket types into the tab of a landing session, whose
// hand-off goes in the handovers folder of logDir.
func landMessage(logDir, session string) string {
	return "land the plane. This approves only the landings and pushes I have said yes to, and their cleanup; " +
		"a yes to landing on main covers its push unless I said no. When the landing is finished, write your hand-off to " +
		handOffPath(logDir, session) + handOffRules
}

// errWaiting is why docket types nothing into a session waiting on the owner.
var errWaiting = errors.New("the session is waiting on the owner")

// errDocketOff is why docket types nothing into a session when docket was turned
// off in the session since it last asked to land. It is an errWaiting, as docket
// cannot go by what such a session last said.
var errDocketOff = fmt.Errorf("docket was turned off in the session since it last asked to land, so docket cannot tell whether %w", errWaiting)

// errStopped is why docket goes no further with a landing stopped meanwhile.
var errStopped = errors.New("the session was removed or has ended")

// typeIntoSession types line into the session's block, for a step begun at seq
// since. It fails with errStopped when the landing was stopped after that, and
// as holdBack does, in either case without pressing Enter; pasted says that the
// line was pasted before that. It takes mu.
func (s *server) typeIntoSession(ctx context.Context, session string, since int, block, line string) (pasted bool, err error) {
	return s.typeUnlessHeld(ctx, block, line, func() error {
		if s.landStoppedSince(session, since) {
			return errStopped
		}
		return s.holdBack(session)
	})
}

// typeUnlessHeld types line into the block, unless mayType fails: before the
// line is pasted nothing is typed, and after it Enter is not pressed. pasted says
// that the line was pasted before that.
func (s *server) typeUnlessHeld(ctx context.Context, block, line string, mayType func() error) (pasted bool, err error) {
	if err := mayType(); err != nil {
		return false, err
	}
	err = s.rex.TypeLine(ctx, block, line, func() error {
		pasted = true
		return mayType()
	})
	return pasted, err
}

// holdBack is errDocketOff when docket was turned off in the session since it
// last asked to land, errWaiting for a session that waits on the owner, else
// nil. It takes mu.
func (s *server) holdBack(session string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Session.OffSinceLand(session) {
		return errDocketOff
	}
	if s.board.Session.IsWaiting(session) {
		return errWaiting
	}
	return nil
}

// postLand types "land the plane" into the tab of the session. A refusal and a
// rex failure are answered 409.
func (s *server) postLand(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	ctx, cancel := s.rex.Limited(r.Context(), "a land")
	defer cancel()
	window, since, release, err := s.beginLand(session)
	if err != nil {
		s.writeLandFailure(w, err)
		return
	}
	typed, err := s.land(ctx, session, window, since)
	// A session docket typed into stays marked, so that one whose land.typed
	// could not be written is not typed into again.
	if !typed {
		release()
	}
	if err != nil {
		s.writeLandFailure(w, err)
		return
	}
	request.Answer(w, http.StatusOK, map[string]string{})
}

func (s *server) writeLandFailure(w http.ResponseWriter, err error) {
	if public, ok := errors.AsType[*request.PublicError](err); ok {
		errout.Printf(s.stderr, "%s: %s\n", public.Text, rex.Text(public.Cause))
		request.Refuse(w, http.StatusConflict, public.Text)
		return
	}
	s.failures.Write(w, err)
}

// beginLand returns the window of the session and the seq the land begins at,
// and marks the land as running until the returned func is called or the landing
// is stopped. It fails as board.State.LandWindow does. It takes mu, as the
// returned func does.
func (s *server) beginLand(session string) (window string, since int, release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	window, err = s.board.LandWindow(session, s.landings[session])
	if err != nil {
		return "", 0, nil, err
	}
	s.landings[session] = true
	since = s.board.Seq()
	return window, since, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		// After a stop the mark, if any, is a later land's.
		if !s.board.LandStoppedSince(session, since) {
			delete(s.landings, session)
		}
	}, nil
}

// land types the land message into the window, logging the request before and
// the outcome after. typed says that the message was submitted, which it can be
// even when land fails.
func (s *server) land(ctx context.Context, session, window string, since int) (typed bool, err error) {
	if err := s.refuseStep(); err != nil {
		return false, err
	}
	block, err := s.rex.FocusedBlock(ctx, window)
	if err != nil {
		return false, &request.PublicError{Text: tabGoneText, Cause: err}
	}
	if err := s.recordLandRequest(session, since); err != nil {
		return false, err
	}
	err = removeHandOff(handOffPath(s.logDir, session))
	if err == nil {
		_, err = s.typeIntoSession(ctx, session, since, block, landMessage(s.logDir, session))
	}
	if err != nil {
		if logErr := s.recordSessionStep(session, logline.ActionLandFailed, struct{}{}); logErr != nil {
			err = errors.Join(err, fmt.Errorf("cannot log %s of session %s: %w", logline.ActionLandFailed, session, logErr))
		}
		return false, &request.PublicError{Text: cannotTypeText, Cause: err}
	}
	return true, s.recordSessionStep(session, logline.ActionLandTyped, struct{}{})
}

// recordLandRequest records that the session asks to land, unless its landing was
// stopped after seq since, board.State.LandWindow now refuses it or the session is
// waiting: each can change while rex looks for the tab. It takes mu, so that none
// changes between check and line.
func (s *server) recordLandRequest(session string, since int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.LandStoppedSince(session, since) {
		return &request.PublicError{Text: cannotTypeText, Cause: errStopped}
	}
	// This land's own mark is not another land under way.
	if _, err := s.board.LandWindow(session, false); err != nil {
		return err
	}
	if s.board.Session.IsWaiting(session) {
		return &request.PublicError{Text: cannotTypeText, Cause: errWaiting}
	}
	_, err := s.record(session, logline.ActionLandRequested, struct{}{})
	return err
}

// recordSessionStep is recordStep for a line of the session. It takes mu.
func (s *server) recordSessionStep(session, action string, data any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.recordStep(session, action, data)
	return err
}

// recordSession records a line of the session. It takes mu.
func (s *server) recordSession(session, action string, data any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.record(session, action, data)
	return err
}
