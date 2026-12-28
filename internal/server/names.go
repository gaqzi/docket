package server

import (
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/sessionfile"
)

// logNames logs the new name of each session the board knows. The caller holds
// s.mu.
func (s *server) logNames(names sessionfile.Names) {
	for _, session := range s.board.Session.KnownSessions() {
		s.logName(session, names[session])
	}
}

// logName appends a session.named line when name is one that
// session.Sessions.TakesName counts. A line that cannot be written is reported on
// stderr and tried again at the next look. The caller holds s.mu.
func (s *server) logName(session string, found sessionfile.Name) {
	name := found.Text
	if !s.board.Session.TakesName(session, name, found.FormerUntil) {
		return
	}
	if _, err := s.record(session, logline.ActionSessionNamed, logline.Named{Name: name}); err != nil {
		errout.Printf(s.stderr, "cannot log name %q of session %s: %v\n", name, session, err)
	}
}
