package server

import (
	"fmt"

	"docket/internal/server/internal/gone"
	"docket/internal/work"
)

// endGoneSessions ends, as endSession does, each session flagged as idle that
// this scan of the session files and the one before it that could tell found
// held by no running process. An end that cannot be logged is reported on
// stderr and tried again at the next scan. The caller holds s.mu.
func (s *server) endGoneSessions() {
	held, told := work.HeldSessions(s.sessionsDir)
	ended, stillMissed := gone.Sessions(s.board.Flagged(), held, told, s.missed)
	for _, session := range ended {
		if _, err := s.endSession(session); err != nil {
			_, _ = fmt.Fprintf(s.stderr, "cannot log the end of session %s, whose process is gone: %v\n", session, err) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
			continue
		}
		delete(stillMissed, session)
	}
	s.missed = stillMissed
}
