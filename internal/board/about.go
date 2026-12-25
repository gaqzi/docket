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
	name string
	// changed is the seq of the line that gave the name.
	changed int
	// at is the time of that line.
	at time.Time
}

// planNamed is planAction for a session.named line.
func (s *State) planNamed(l log.Line) (func(), error) {
	var d Named
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	if d.Name == "" {
		return nil, refuse(Invalid, "name of session %s is empty", l.Session)
	}
	return func() { s.names[l.Session] = sessionName{name: d.Name, changed: s.seq, at: l.At} }, nil
}

// Name returns the name the session's last session.named line gave it, "" when
// it has none.
func (s *State) Name(id string) string {
	return s.names[id].name
}

// NamedAt returns the time of the session's last session.named line, the zero
// time when it has none.
func (s *State) NamedAt(id string) time.Time {
	return s.names[id].at
}

// KnownSessions returns the ids of the sessions the board holds, removed ones
// included, and of those that have only said what they are doing.
func (s *State) KnownSessions() []string {
	ids := []string{}
	for _, sess := range s.sessions {
		ids = append(ids, sess.id)
	}
	for _, st := range s.stated {
		if s.session(st.id) == nil {
			ids = append(ids, st.id)
		}
	}
	return ids
}

func (s *State) nameChangedAfter(id string, seq int) bool {
	return s.names[id].changed > seq
}

// withAbout is the view with the session's name and, while it is flagged as
// idle, the two messages of its state.
func (s *State) withAbout(sv SessionView) SessionView {
	sv.Name = s.Name(sv.Session)
	if sv.IdleSince == 0 {
		return sv
	}
	held := s.states[sv.Session]
	sv.LastPrompt = held.state.LastPrompt
	if held.state.LastMessage != "" {
		sv.LastMessageDoc = held.renderedMessage()
	}
	return sv
}
