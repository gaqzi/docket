package server

import (
	"context"

	"docket/internal/server/internal/askcall"
	"docket/internal/sessionfile"
	"docket/internal/thread"
)

// askedFiles returns the paths the call's asks name, and what tries one as the
// page would, taking no read slot and colouring nothing. It takes s.mu.
func (s *server) askedFiles(req askRequest) ([]string, askcall.Check) {
	s.mu.Lock()
	project, known := s.board.Session.Project(req.Session)
	s.mu.Unlock()
	if !known {
		return nil, nil
	}
	paths := thread.FilePaths(project, req.posted())
	if len(paths) == 0 {
		return nil, nil
	}
	runs, unreadable := sessionfile.RunsIn(s.sessionsDir, req.Session, project)
	s.reportUnreadable(unreadable)
	return paths, func(ctx context.Context, path string) (int, string, error) {
		plan, answer, refused := planRead(req.Session, project, path, runs)
		if refused {
			return answer.status, answer.refusal(), nil
		}
		// The one failure of Read is git's, which says nothing of the file.
		got, err := s.files.Read(ctx, plan, project, path)
		return got.Status, got.Refusal, err
	}
}
