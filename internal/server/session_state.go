package server

import (
	"encoding/json"
	"net/http"

	"docket/internal/board"
	"docket/internal/work"
)

// postState logs what a session says it is doing, when that differs from what
// it last said, or when docket was turned off in it since, and then its name
// when that is new, also for a state that is not logged.
func (s *server) postState(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var state board.SessionState
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&state); err != nil {
		writeBodyError(w, err)
		return
	}
	session := r.PathValue("session")
	if v := firstStateViolation(session, state); v != "" {
		writeError(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.board.SessionState(session)
	if ok && sameButProject(held, state) && !s.board.StateOff(session) {
		s.logFileName(session)
		writeJSON(w, http.StatusOK, map[string]string{})
		return
	}
	line, err := s.record(session, board.ActionSessionState, stateLine(held, state))
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	s.logFileName(session)
	s.writeChangeReply(w, line)
}

// logFileName logs, as logName does, the name the session files give session.
// The caller holds s.mu.
func (s *server) logFileName(session string) {
	names, unreadable := work.ReadNames(s.sessionsDir)
	s.reportUnreadable(unreadable)
	s.logName(session, names[session])
}

// postOff logs that docket is off in a session, known or not. It reads no body.
func (s *server) postOff(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	session := r.PathValue("session")
	if v := sessionViolation(session); v != "" {
		writeError(w, http.StatusBadRequest, v)
		return
	}
	if err := s.recordSession(session, board.ActionDocketOff, struct{}{}); err != nil {
		s.writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{})
}

// firstStateViolation returns the text of the first rule the posted state or
// its session breaks, or "". The status is left to the board.
func firstStateViolation(session string, state board.SessionState) string {
	if v := sessionViolation(session); v != "" {
		return v
	}
	if state.Project == "" {
		return "project is empty"
	}
	if v := lengthViolation("project", state.Project, 1000); v != "" {
		return v
	}
	return oneLineViolation("waitingFor", state.WaitingFor, 200)
}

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
func stateLine(held, state board.SessionState) board.SessionStateLine {
	line := board.SessionStateLine{SessionState: state}
	if state.LastMessage != "" && state.LastMessage == held.LastMessage {
		line.LastMessage = ""
		line.SameMessage = true
	}
	if state.LastPrompt != "" {
		line.Format = board.FormatPrompt
	}
	if state.LastPrompt != "" && state.LastPrompt == held.LastPrompt {
		line.LastPrompt = ""
		line.SamePrompt = true
	}
	return line
}

// sameButProject reports whether the two states differ in nothing but their
// project, which alone is not worth a line in the log.
func sameButProject(a, b board.SessionState) bool {
	a.Project = b.Project
	return a == b
}
