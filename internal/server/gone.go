package server

import (
	"docket/internal/errout"
	"docket/internal/server/internal/gone"
	"docket/internal/sessionfile"
)

// endGoneSessions ends, as endSession does, each session flagged as idle that
// this scan of the session files and the one before it that could tell found
// held by no running process. An end that cannot be logged is reported on
// stderr and tried again at the next scan. It returns the stderr line for a
// sessions folder it could not read, for the caller to write. The caller holds
// s.mu.
func (s *server) endGoneSessions() []string {
	held, told, unreadable := sessionfile.Held(s.sessionsDir)
	ended, stillMissed := gone.Sessions(s.board.Flagged(), held, told, s.missed)
	for _, session := range ended {
		if _, err := s.endSession(session); err != nil {
			errout.Printf(s.stderr, "cannot log the end of session %s, whose process is gone: %v\n", session, err)
			continue
		}
		delete(stillMissed, session)
	}
	s.missed = stillMissed
	return s.unreadable.lines(unreadable)
}
