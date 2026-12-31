package server

import (
	"net/http"

	"docket/internal/request"
)

// getTrends answers with what the Trends section shows, of the project and for
// the day the query names, if it names them, and 400 for a day there is none
// to show of. It answers from what docket keeps: it runs no bd and reads no
// file.
func (s *server) getTrends(w http.ResponseWriter, r *http.Request) {
	now := s.clock.Now()
	query := r.URL.Query()
	s.mu.Lock()
	shown, err := s.board.Trend.Overview(query.Get("project"), query.Get("day"), now, s.zone)
	s.mu.Unlock()
	if err != nil {
		request.Refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	request.Answer(w, http.StatusOK, shown)
}
