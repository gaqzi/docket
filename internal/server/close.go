package server

import (
	"net/http"

	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/rex"
)

// postClose closes the tab of a landed or replaced session, as the owner asks. A
// refusal and a rex failure are answered 409. One close runs at a time, and the
// time limit on rex counts from when this one's turn comes.
func (s *server) postClose(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	// After the lock, so that a close ahead does not use up the time limit.
	ctx, cancel := s.rex.Limited(r.Context(), "a close")
	defer cancel()
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	if err := s.refuseStep(); err != nil {
		s.failures.Write(w, err)
		return
	}
	tab, err := s.closableTab(session)
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	if err := s.rex.CloseTab(ctx, tab); err != nil {
		request.Refuse(w, http.StatusConflict, rex.Text(err))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Replay takes any session.closed line, so the board is asked first.
	if err := s.board.Landing.CheckClosing(session); err != nil {
		s.failures.Write(w, err)
		return
	}
	line, err := s.recordStep(page, logline.ActionClosed, logline.Closed{Mark: mark, Session: session, Tab: tab})
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	s.writeChangeReply(w, line)
}

// closableTab is landing.Landings.MayClose. It takes mu.
func (s *server) closableTab(session string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Landing.MayClose(session)
}
