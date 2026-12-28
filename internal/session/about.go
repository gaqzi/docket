package session

import (
	"time"

	"docket/internal/log"
	"docket/internal/logline"
)

// GivenName is the name a session was last given.
type GivenName struct {
	Name string
	// changed is the seq of the line that gave the name.
	Changed int
	// at is the time of that line.
	At time.Time
	// change is the change id of the rename that gave the name, "" for a name
	// from the session files; unsettled says the session has not run it.
	Change    string
	Unsettled bool
}

// planNamed takes a session.named line.
func (s *Sessions) planNamed(l log.Line) (func(), error) {
	var d logline.Named
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Name == "" {
		return nil, log.Refuse(log.Invalid, "name of session %s is empty", l.Session)
	}
	return func() { s.Names[l.Session] = GivenName{Name: d.Name, Changed: l.Seq, At: l.At} }, nil
}

// Name returns the name the session's last session.named or session.renamed
// line gave it, "" when it has none.
func (s *Sessions) Name(id string) string {
	return s.Names[id].Name
}

// NamedAt returns the time of the session's last session.named or
// session.renamed line, the zero time when it has none.
func (s *Sessions) NamedAt(id string) time.Time {
	return s.Names[id].At
}

// KnownSessions returns the ids of the sessions the board holds, removed ones
// included, and of those that have only said what they are doing.
func (s *Sessions) KnownSessions() []string {
	ids := []string{}
	for _, sess := range s.Board {
		ids = append(ids, sess.ID)
	}
	for _, st := range s.Stated {
		if s.Find(st.ID) == nil {
			ids = append(ids, st.ID)
		}
	}
	return ids
}

// NameChangedAfter reports whether a line after seq gave the session its name.
func (s *Sessions) NameChangedAfter(id string, seq int) bool {
	return s.Names[id].Changed > seq
}

// TakesName reports whether name, which Claude Code's files give the session,
// counts as its new name. No name counts while the session has a rename still to
// run. A former name, one it was called until formerUntil, counts only if the
// session was still called it after the last name it was given, or was given
// none. formerUntil is zero for the name it is called now.
func (s *Sessions) TakesName(id, name string, formerUntil time.Time) bool {
	_, renaming := s.WaitingRename(id)
	if renaming || name == "" || name == s.Name(id) {
		return false
	}
	return formerUntil.IsZero() || formerUntil.After(s.NamedAt(id))
}
