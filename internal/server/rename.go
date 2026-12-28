package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/session"
)

// maxNameRunes is the longest name the page gives a session.
const maxNameRunes = 100

// postName logs the owner's new name of the session, for its claims to give it,
// when the board takes a message for it now.
func (s *server) postName(w http.ResponseWriter, r *http.Request) {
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
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if v := nameViolation(name); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	// Replay takes a rename of any session, so it is refused here.
	if err := s.board.Session.CheckMessage(session); err != nil {
		s.failures.Write(w, err)
		return
	}
	s.applyChange(w, page, logline.ActionRenamed, logline.Renamed{Mark: mark, Session: session, Name: name})
}

// nameViolation returns the text of the rule the trimmed name breaks, or "".
func nameViolation(name string) string {
	if name == "" {
		return "name must not be blank"
	}
	if v := request.OneLineViolation("name", name, request.MaxBody); v != "" {
		return v
	}
	if n := utf8.RuneCountInString(name); n > maxNameRunes {
		return fmt.Sprintf("name is %d characters; the limit is %d", n, maxNameRunes)
	}
	return ""
}

// settleRename logs that the session has run the rename of the change id, when
// that is the one it has still to run. The caller holds s.mu.
func (s *server) settleRename(session, change string) error {
	if waiting, ok := s.board.Session.WaitingRename(session); !ok || waiting.Change != change {
		return nil
	}
	if _, err := s.record(session, logline.ActionRenameSettled, logline.RenameSettled{Change: change}); err != nil {
		return fmt.Errorf("cannot settle rename %s of session %s: %w", change, session, err)
	}
	return nil
}

// renameReply is the reply to a claim that gives out the rename.
func renameReply(rename session.Rename) map[string]string {
	return map[string]string{"kind": "rename", "change": rename.Change, "name": rename.Name}
}
