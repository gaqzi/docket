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

// logName appends a session.named line when name is one and differs from the
// last one logged for the session. No name counts while the session has a rename
// still to run. A former name counts only if the session was
// still called it after that line, or has no such line. A line that cannot be
// written is reported on stderr and tried again at the next look. The caller
// holds s.mu.
func (s *server) logName(session string, found sessionfile.Name) {
	name := found.Text
	_, renaming := s.board.Session.WaitingRename(session)
	if renaming || name == "" || name == s.board.Session.Name(session) {
		return
	}
	if !found.FormerUntil.IsZero() && !found.FormerUntil.After(s.board.Session.NamedAt(session)) {
		return
	}
	if _, err := s.record(session, logline.ActionSessionNamed, logline.Named{Name: name}); err != nil {
		errout.Printf(s.stderr, "cannot log name %q of session %s: %v\n", name, session, err)
	}
}
