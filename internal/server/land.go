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
		Release: s.landingNow.Release,
	}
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
	tab, since, finish, err := s.beginLand(session)
	if err != nil {
		s.writeLandFailure(w, err)
		return
	}
	typed, err := s.steps.Land(ctx, session, tab, since)
	finish(typed)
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

// beginLand returns the tab of the session and the seq the land begins at, and
// marks the session as landing now. finish, given whether the message was typed,
// ends the land as landing.Now.Finish does. It fails as landing.Now.Begin does.
// It takes mu, as finish does.
func (s *server) beginLand(session string) (tab string, since int, finish func(typed bool), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tab, err = s.landingNow.Begin(s.board.Landing, session)
	if err != nil {
		return "", 0, nil, err
	}
	since = s.board.Seq()
	return tab, since, func(typed bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.landingNow.Finish(s.board.Landing, session, since, typed)
	}, nil
}

// recordSession records a line of the session. It takes mu.
func (s *server) recordSession(session, action string, data any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.record(session, action, data)
	return err
}
