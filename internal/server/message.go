package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"docket/internal/logline"
	"docket/internal/request"
)

// maxMessageBytes is the longest text of a message.
const maxMessageBytes = 20000

// postMessage logs the owner's message to the session, for its next claims to
// give out, when the board takes one for it now.
func (s *server) postMessage(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	session := r.PathValue("session")
	if v := request.SessionViolation(session); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	if v := messageViolation(req.Text); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	// Replay takes a message to any session, so it is refused here.
	if err := s.board.Session.CheckMessage(session); err != nil {
		s.failures.Write(w, err)
		return
	}
	s.applyChange(w, page, logline.ActionMessaged, logline.Messaged{Mark: mark, Session: session, Batch: s.board.Prompts.NextBatchID(), Text: req.Text})
}

// messageViolation returns the text of the rule the message's text breaks, or
// "".
func messageViolation(text string) string {
	if strings.TrimSpace(text) == "" {
		return "text must not be blank"
	}
	return request.LengthViolation("text", text, maxMessageBytes)
}
