package board

import (
	"encoding/json"

	"docket/internal/log"
)

// The actions of renaming a session.
const (
	// ActionRenamed is the owner giving a session a name on the page.
	ActionRenamed = "session.renamed"
	// ActionRenameSettled is the session having run the rename, whether Claude
	// took it or refused it.
	ActionRenameSettled = "session.rename-settled"
)

// Renamed is the data of a session.renamed line: the session renamed and the
// name the owner gave it. Its Change is what the session names once it has run
// the rename.
type Renamed struct {
	Mark

	Session string `json:"session"`
	Name    string `json:"name"`
}

// RenameSettled is the data of a session.rename-settled line, logged under the
// session: the change id of the rename it ran.
type RenameSettled struct {
	Change string `json:"change"`
}

// Rename is a rename the session has not run.
type Rename struct {
	Change, Name string
}

// WaitingRename returns the last rename of the session, and whether the session
// has still to run it.
func (s *sessions) WaitingRename(id string) (Rename, bool) {
	name := s.Names[id]
	if !name.Unsettled {
		return Rename{}, false
	}
	return Rename{Change: name.Change, Name: name.Name}, true
}

// ChosenName returns the name the owner gave the session on the page, "" when it
// has none or the session files have named it since.
func (s *sessions) ChosenName(id string) string {
	if name := s.Names[id]; name.Change != "" {
		return name.Name
	}
	return ""
}

// planRenamed takes a session.renamed line.
func (s *sessions) planRenamed(l log.Line) (func(), error) {
	var d Renamed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Session == "" || d.Name == "" || d.Change == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs a session, a name and a change", l.Action)
	}
	return func() {
		s.Names[d.Session] = sessionName{Name: d.Name, Changed: l.Seq, At: l.At, Change: d.Change, Unsettled: true}
	}, nil
}

// planRenameSettled takes a session.rename-settled line.
func (s *sessions) planRenameSettled(l log.Line) (func(), error) {
	var d RenameSettled
	if err := decode(l, &d); err != nil {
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

// readRenameSettledMark is readMark for a session.rename-settled line. Its change
// is that of the rename, so the line has no mark of its own.
func readRenameSettledMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	if format, present := keys["format"]; present {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	return Mark{}, nil
}
