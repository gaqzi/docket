package server

import (
	"net/http"
	"slices"
	"strings"

	"docket/internal/change"
	"docket/internal/errout"
	"docket/internal/feed"
	"docket/internal/logline"
	"docket/internal/request"
	"docket/internal/session/landing"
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
	if err := request.Read(w, r, &req); err != nil {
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

// knownBefore is what the feed is told beside a line of session with the data,
// as it is before the line is logged. The caller holds s.mu.
func (s *server) knownBefore(session string, data any) feed.Known {
	about := feed.About(session, data)
	project, _ := s.board.Session.Project(about)
	known := feed.Known{Name: s.board.Session.Name(about), Project: project, HandOffPath: landing.HandOffPath(s.logDir, about),
		Landing: s.board.Landing.Unfinished(about)}
	if gone, ok := data.(logline.Forgotten); ok {
		known.Device = slices.ContainsFunc(s.board.Notification.List(), func(d logline.Device) bool { return d.Endpoint == gone.Endpoint })
	}
	return known
}

// followOnFeed logs the lines that follow the line just logged, though docket is
// stopping, as what they tell of has happened. One that cannot be logged is
// written to stderr and changes nothing else. The caller holds s.mu.
func (s *server) followOnFeed(session, action string, data any, known feed.Known) {
	about := feed.About(session, data)
	// The remove may have started a new log file that the session left in.
	_, removed := s.board.Session.RemovedAt(about)
	known.Removed = removed || s.board.Session.LeftRemoved[about]
	for _, next := range s.board.Feed.After(session, action, data, known) {
		if _, err := s.door.Write(next.Session, next.Action, next.Data, nil); err != nil {
			errout.Printf(s.stderr, "cannot log %s: %v\n", next.Action, err)
		}
	}
}
