package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"docket/internal/logline"
	"docket/internal/request"
)

// postRemove removes the session, as the owner asks: the cards the body names,
// or all with no list, are withdrawn, and the session leaves the board once none
// is left unsent. Its messages not claimed are dropped. A session already removed
// is answered as done, with the seq of the line that removed it. Its tab is left
// as it is.
func (s *server) postRemove(w http.ResponseWriter, r *http.Request) {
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
	// The body is optional.
	var req struct {
		Cards []string `json:"cards"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		request.RefuseBody(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	if seq, removed := s.board.RemovedAt(session); removed {
		if mark.Change != "" {
			s.doneUnlogged[mark.Change] = seq
		}
		writeDone(w, seq)
		return
	}
	// Replay takes a removal of an unknown session, so it is refused here.
	if !s.board.Removable(session) {
		request.Refuse(w, http.StatusNotFound, "unknown session "+session)
		return
	}
	line, err := s.record(page, logline.ActionRemoved, logline.Removed{Mark: mark, Session: session, Cards: req.Cards})
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	// The land the removal ended no longer keeps the session from landing.
	delete(s.landings, session)
	s.writeChangeReply(w, line)
}

// writeDone answers a change that was already done, by the line at seq, and so
// has no line of its own.
func writeDone(w http.ResponseWriter, seq int) {
	w.Header().Set("Docket-Seq", strconv.Itoa(seq))
	request.Answer(w, http.StatusOK, map[string]string{})
}

// landStoppedSince is board.State.LandStoppedSince, by which a step under way,
// begun at seq, learns that it is to go no further. It takes mu.
func (s *server) landStoppedSince(session string, seq int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.LandStoppedSince(session, seq)
}
