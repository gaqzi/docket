package board

import (
	"time"

	"docket/internal/log"
)

// ActionSessionNamed is the action of the line that says what a session is
// called.
const ActionSessionNamed = "session.named"

// Named is the data of a session.named line.
type Named struct {
	Name string `json:"name"`
}

type sessionName struct {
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
func (s *sessions) planNamed(l log.Line) (func(), error) {
	var d Named
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Name == "" {
		return nil, log.Refuse(log.Invalid, "name of session %s is empty", l.Session)
	}
	return func() { s.Names[l.Session] = sessionName{Name: d.Name, Changed: l.Seq, At: l.At} }, nil
}

// Name returns the name the session's last session.named or session.renamed
// line gave it, "" when it has none.
func (s *sessions) Name(id string) string {
	return s.Names[id].Name
}

// NamedAt returns the time of the session's last session.named or
// session.renamed line, the zero time when it has none.
func (s *sessions) NamedAt(id string) time.Time {
	return s.Names[id].At
}

// KnownSessions returns the ids of the sessions the board holds, removed ones
// included, and of those that have only said what they are doing.
func (s *sessions) KnownSessions() []string {
	ids := []string{}
	for _, sess := range s.Board {
		ids = append(ids, sess.ID)
	}
	for _, st := range s.Stated {
		if s.session(st.ID) == nil {
			ids = append(ids, st.ID)
		}
	}
	return ids
}

func (s *sessions) nameChangedAfter(id string, seq int) bool {
	return s.Names[id].Changed > seq
}

// withAbout is the view with the session's name, its messages not claimed and,
// while it is flagged as idle, the last message and the last prompt of its
// state.
func (s *State) withAbout(sv SessionView) SessionView {
	sv.Name = s.Name(sv.Session)
	sv.Messages = s.answers.messages(sv.Session)
	if sv.IdleSince == 0 {
		return sv
	}
	held := s.States[sv.Session]
	sv.LastPrompt = held.State.LastPrompt
	if held.State.LastMessage != "" {
		sv.LastMessageDoc = s.renderedMessage(sv.Session)
	}
	return sv
}
