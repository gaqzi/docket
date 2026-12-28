package server

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"

	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/request"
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
	session := r.PathValue("session")
	if v := firstStateViolation(session, state); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.board.SessionState(session)
	if ok && sameButProject(held, state) && !s.board.StateOff(session) {
		s.logFileName(session)
		request.Answer(w, http.StatusOK, map[string]string{})
		return
	}
	// Read before the line, which changes what the board holds.
	begins := beginsWait(state, s.board.IsWaiting(session), s.board.StateOff(session))
	line, err := s.record(session, logline.ActionSessionState, stateLine(held, state))
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	s.logFileName(session)
	s.writeChangeReply(w, line)
	if begins {
		// The sends outlive the request.
		s.notifyWaiting(r.Context(), session, state.WaitingFor)
	}
}

// beginsWait reports whether state starts a wait, given whether the session was
// waiting and whether docket was turned off in it since.
func beginsWait(state logline.SessionState, waiting, off bool) bool {
	return state.Status == "waiting" && (!waiting || off)
}

// notifyWaiting tells the devices that the session waits for waitingFor. The
// caller holds s.mu.
func (s *server) notifyWaiting(ctx context.Context, session, waitingFor string) {
	message, err := waitingMessage(session, s.board.Name(session), waitingFor)
	if err != nil {
		errout.Printf(s.stderr, "cannot notify of the waiting session %s: %v\n", session, err)
		return
	}
	s.notify(ctx, session, "the waiting session", message, s.notifiable())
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
	if v := sessionViolation(session); v != "" {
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
	if v := sessionViolation(session); v != "" {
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

var sessionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// sessionViolation returns why session is not a session id, or "".
func sessionViolation(session string) string {
	if !sessionPattern.MatchString(session) {
		return "session must be 1 to 128 letters, digits, dots, underscores or hyphens"
	}
	return ""
}

// stateLine is the log data for a state that follows held, the zero value for a
// session with no state yet. A message equal to the held one is only marked.
// The format and the marks are docket's own, never the session's.
func stateLine(held, state logline.SessionState) logline.SessionStateLine {
	line := logline.SessionStateLine{SessionState: state}
	if state.LastMessage != "" && state.LastMessage == held.LastMessage {
		line.LastMessage = ""
		line.SameMessage = true
	}
	if state.LastPrompt != "" {
		line.Format = logline.FormatPrompt
	}
	if state.LastPrompt != "" && state.LastPrompt == held.LastPrompt {
		line.LastPrompt = ""
		line.SamePrompt = true
	}
	return line
}

// sameButProject reports whether the two states differ in nothing but their
// project, which alone is not worth a line in the log.
func sameButProject(a, b logline.SessionState) bool {
	a.Project = b.Project
	return a == b
}
