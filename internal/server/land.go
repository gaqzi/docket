package server

import (
	"errors"
	"net/http"

	"docket/internal/errout"
	"docket/internal/request"
	"docket/internal/rex"
	"docket/internal/session/landing"
)

// look is the landing.Look of the server. It takes mu.
func (s *server) look(f func(landing.Held) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return f(s.held())
}

// held is what docket holds for the steps of a landing. The caller holds mu, and
// keeps nothing of it once it gives mu back.
func (s *server) held() landing.Held {
	return landing.Held{
		Landings: s.board.Landing,
		Sessions: s.board.Session,
		Record: func(session, kind string, data any) error {
			_, err := s.record(session, kind, data)
			return err
		},
		RecordBegun: func(session, kind string, data any) error {
			_, err := s.recordStep(session, kind, data)
			return err
		},
		Release: func(session string) { delete(s.landings, session) },
	}
}

// holdBack is session.Sessions.OffLimitsInLanding. It takes mu.
func (s *server) holdBack(session string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Session.OffLimitsInLanding(session)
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
	typed, err := s.steps.Land(ctx, session, window, since)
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
	if failed, ok := errors.AsType[*landing.FailureError](err); ok {
		errout.Printf(s.stderr, "%s: %s\n", failed.Text, rex.Text(failed.Cause))
		request.Refuse(w, http.StatusConflict, failed.Text)
		return
	}
	s.failures.Write(w, err)
}

// beginLand returns the window of the session and the seq the land begins at,
// and marks the land as running until the returned func is called or the landing
// is stopped. It fails as landing.Landings.MayLand does. It takes mu, as the
// returned func does.
func (s *server) beginLand(session string) (window string, since int, release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	window, err = s.board.Landing.MayLand(session, s.landings[session])
	if err != nil {
		return "", 0, nil, err
	}
	s.landings[session] = true
	since = s.board.Seq()
	return window, since, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		// After a stop the mark, if any, is a later land's.
		if !s.board.Landing.LandStoppedSince(session, since) {
			delete(s.landings, session)
		}
	}, nil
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
