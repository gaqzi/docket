package server

import (
	"fmt"

	"docket/internal/board"
	"docket/internal/work"
)

// logNames logs the new name of each session the board knows. The caller holds
// s.mu.
func (s *server) logNames(names work.Names) {
	for _, session := range s.board.KnownSessions() {
		s.logName(session, names[session])
	}
}

// logName appends a session.named line when name is one and differs from the
// last one logged for the session, or a restart would not hold that one. A
// former name counts only if the session was still called it after that line,
// or has no such line. A line that cannot be written is reported on stderr and
// tried again at the next look. The caller holds s.mu.
func (s *server) logName(session string, found work.Name) {
	name := found.Text
	if name == "" || name == s.board.Name(session) && name == s.restarted.Name(session) {
		return
	}
	if !found.FormerUntil.IsZero() && !found.FormerUntil.After(s.board.NamedAt(session)) {
		return
	}
	if _, err := s.record(session, board.ActionSessionNamed, board.Named{Name: name}); err != nil {
		_, _ = fmt.Fprintf(s.stderr, "cannot log name %q of session %s: %v\n", name, session, err) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
}
