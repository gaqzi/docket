package server

import (
	"context"
	"encoding/json"
	"net/http"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/notification"
	"docket/internal/request"
	"docket/internal/session"
	"docket/internal/sessionfile"
)

// postState logs what a session says it is doing, when that differs from what
// it last said, or when docket was turned off in it since, and then its name
// when that is new, also for a state that is not logged. A state that begins a
// wait notifies the devices.
func (s *server) postState(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var state logline.SessionState
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&state); err != nil {
		request.RefuseBody(w, err)
		return
	}
	id := r.PathValue("session")
	if v := firstStateViolation(id, state); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.board.Session.SessionState(id)
	if ok && session.SameButProject(held, state) && !s.board.Session.StateOff(id) {
		s.logFileName(id)
		request.Answer(w, http.StatusOK, map[string]string{})
		return
	}
	// Read before the line, which changes what the board holds.
	begins := session.BeginsWait(state, s.board.Session.IsWaiting(id), s.board.Session.StateOff(id))
	line, err := s.record(id, logline.ActionSessionState, session.LoggedState(held, state))
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	s.logFileName(id)
	s.writeChangeReply(w, line)
	if begins {
		// The sends outlive the request.
		s.notifyWaiting(r.Context(), id, state.WaitingFor)
	}
}

// notifyWaiting tells the devices that the session waits for waitingFor. The
// caller holds s.mu.
func (s *server) notifyWaiting(ctx context.Context, session, waitingFor string) {
	message, err := notification.ForWaiting(session, s.board.Session.Name(session), waitingFor)
	if err != nil {
		errout.Printf(s.stderr, "cannot notify of the waiting session %s: %v\n", session, err)
		return
	}
	s.notify(ctx, session, "the waiting session", message, s.board.Notification.Notifiable(s.names))
}

// logFileName logs, as logName does, the name the session files give session.
// The caller holds s.mu.
func (s *server) logFileName(session string) {
	names, unreadable := sessionfile.ReadNames(s.sessionsDir)
	s.reportUnreadable(unreadable)
	s.logName(session, names[session])
}

// postOff logs that docket is off in a session, known or not. It reads no body.
func (s *server) postOff(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	if err := s.recordSession(session, logline.ActionDocketOff, struct{}{}); err != nil {
		s.failures.Write(w, err)
		return
	}
	request.Answer(w, http.StatusOK, map[string]string{})
}

// firstStateViolation returns the text of the first rule the posted state or
// its session breaks, or "". The status is left to the board.
func firstStateViolation(session string, state logline.SessionState) string {
	if v := request.SessionViolation(session); v != "" {
		return v
	}
	if state.Project == "" {
		return "project is empty"
	}
	if v := request.LengthViolation("project", state.Project, 1000); v != "" {
		return v
	}
	return request.OneLineViolation("waitingFor", state.WaitingFor, 200)
}
