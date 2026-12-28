package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"docket/internal/change"
	"docket/internal/feed"
	"docket/internal/logline"
	"docket/internal/request"
)

type entryRequest struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Title   string `json:"title"`
	Text    string `json:"text"`
}

// firstViolation returns the text of the first rule the entry breaks, or "".
func (r entryRequest) firstViolation() string {
	if v := request.SessionViolation(r.Session); v != "" {
		return v
	}
	if r.Project == "" {
		return "project is empty"
	}
	if v := request.LengthViolation("project", r.Project, 1000); v != "" {
		return v
	}
	if strings.TrimSpace(r.Title) == "" {
		return "title must not be blank"
	}
	if v := request.OneLineViolation("title", r.Title, feed.MaxTitle); v != "" {
		return v
	}
	// An entry's text is as long as a message may be.
	return messageViolation(r.Text)
}

// postFeed logs a session's entry for the owner's feed, whether or not the
// board knows the session.
func (s *server) postFeed(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	id, ok := request.Change(w, r)
	if !ok {
		return
	}
	var req entryRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	if v := req.firstViolation(); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, id) {
		return
	}
	posted := logline.FeedPosted{Mark: logline.MarkOf(id), ID: s.board.Feed.NextID(), Project: req.Project,
		Name: s.board.Session.Name(req.Session), Title: req.Title, Text: req.Text}
	line, err := s.record(req.Session, logline.ActionFeedPosted, posted)
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	s.writeChangeReply(w, line)
}

// feedPostedAnswer names the entry posted.
func feedPostedAnswer(d change.Reply) map[string]any { return map[string]any{"id": d.ID} }

// postFeedRead logs that the owner has read an entry of the feed.
func (s *server) postFeedRead(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionFeedRead, logline.FeedRead{Mark: mark, ID: r.PathValue("id")})
}
