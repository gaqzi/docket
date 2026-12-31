package server

import (
	"net/http"

	"docket/internal/request"
)

// getTrends answers with what the Trends section shows now, of the project the
// query names, if it names one. It answers from what docket keeps: it runs no
// bd and reads no file.
func (s *server) getTrends(w http.ResponseWriter, r *http.Request) {
	now := s.clock.Now()
	s.mu.Lock()
	shown := s.board.Trend.Overview(r.URL.Query().Get("project"), now, s.zone)
	s.mu.Unlock()
	request.Answer(w, http.StatusOK, shown)
}
