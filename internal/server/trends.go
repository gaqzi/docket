package server

import (
	"net/http"

	"docket/internal/errout"
	"docket/internal/project"
	"docket/internal/request"
	"docket/internal/trend"
)

// trendsReply is what the Trends section shows, with where a session on it can
// be started.
type trendsReply struct {
	trend.Overview

	// StartAs and Workspace are as GET /api/backlog tells them.
	StartAs   string `json:"startAs,omitzero"`
	Workspace string `json:"workspace,omitzero"`
}

// getTrends answers with what the Trends section shows, of the project and for
// the day the query names, if it names them, and 400 for a day there is none
// to show of. It answers from what docket keeps: it runs no bd and reads no
// file, but lists the workspace.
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
	reply := trendsReply{Overview: shown, Workspace: project.ShownWorkspace(s.workspace, s.home)}
	names, err := project.Startable(s.workspace)
	if err != nil {
		errout.Printf(s.stderr, "%v\n", err)
	}
	if project.CanStart(shown.Folder, s.workspace, names) {
		reply.StartAs = shown.Project
	}
	request.Answer(w, http.StatusOK, reply)
}
