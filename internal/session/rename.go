package session

import (
	"docket/internal/log"
	"docket/internal/logline"
)

// Rename is a rename the session has not run.
type Rename struct {
	Change, Name string
}

// WaitingRename returns the last rename of the session, and whether the session
// has still to run it.
func (s *Sessions) WaitingRename(id string) (Rename, bool) {
	name := s.Names[id]
	if !name.Unsettled {
		return Rename{}, false
	}
	return Rename{Change: name.Change, Name: name.Name}, true
}

// NextInLine returns what the session gets now, at most one of the two not nil:
// its oldest waiting prompt of prompts, or, with none waiting, the rename it has
// still to run. renames says that the session runs a rename it is given; one
// that does not gets none. The caller holds the Sessions' lock.
func (s *Sessions) NextInLine(id string, prompts *Prompts, renames bool) (*Prompt, *Rename) {
	if prompt, ok := prompts.Next(id); ok {
		return &prompt, nil
	}
	if rename, waits := s.WaitingRename(id); waits && renames {
		return nil, &rename
	}
	return nil, nil
}

// Settles reports whether the session, saying that it has run the rename of the
// change id, has run the one it has still to run.
func (s *Sessions) Settles(id, change string) bool {
	waiting, ok := s.WaitingRename(id)
	return ok && waiting.Change == change
}

// ChosenName returns the name the owner gave the session on the page, "" when it
// has none or the session files have named it since.
func (s *Sessions) ChosenName(id string) string {
	if name := s.Names[id]; name.Change != "" {
		return name.Name
	}
	return ""
}

// planRenamed takes a session.renamed line.
func (s *Sessions) planRenamed(l log.Line) (func(), error) {
	var d logline.Renamed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Session == "" || d.Name == "" || d.Change == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs a session, a name and a change", l.Action)
	}
	return func() {
		s.Names[d.Session] = GivenName{Name: d.Name, Changed: l.Seq, At: l.At, Change: d.Change, Unsettled: true}
	}, nil
}

// planRenameSettled takes a session.rename-settled line.
func (s *Sessions) planRenameSettled(l log.Line) (func(), error) {
	var d logline.RenameSettled
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if waiting, ok := s.WaitingRename(l.Session); !ok || waiting.Change != d.Change {
		return nil, log.Refuse(log.Conflict, "session %s has no rename %s to run", l.Session, d.Change)
	}
	return func() {
		name := s.Names[l.Session]
		name.Unsettled = false
		s.Names[l.Session] = name
	}, nil
}
