package board

import (
	"maps"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// RemovedAt returns the seq of the line that removed the session, and whether
// the session is removed: a remove left it no card neither sent nor withdrawn,
// and it has posted no ask since. A session the board does not hold is removed
// once a remove named it. One that has left since is not reported: LeftRemoved holds
// it until its next ask.
func (s *sessions) RemovedAt(id string) (int, bool) {
	removed := 0
	if sess := s.session(id); sess != nil {
		removed = sess.Removed
	} else if st := s.statedSession(id); st != nil {
		removed = st.Removed
	}
	return removed, removed > 0
}

// Removable reports whether a session.removed line of the session has something
// to remove: the board holds the session, the state it last said it is in, or a
// message not claimed.
func (s *State) Removable(id string) bool {
	_, stated := s.States[id]
	return stated || s.session(id) != nil || s.answers.hasMessage(id)
}

// planRemoved takes a session.removed line. It withdraws the cards named, every
// one of the session when none is. When that leaves no card neither sent nor
// withdrawn, the session is taken off the board and what it last said it is doing
// is forgotten; its tab is kept. Of a session the board does not hold it forgets
// what the session last said and keeps it removed.
func (s *sessions) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		sess := s.session(d.Session)
		if sess == nil {
			delete(s.States, d.Session)
			s.keptStated(d.Session).Removed = l.Seq
			return
		}
		withdrawn := func(id string) bool { return d.Cards == nil || slices.Contains(d.Cards, id) }
		for i, t := range sess.Threads {
			if t.Settled == "" && withdrawn(t.ID) {
				sess.Threads[i].Settled = "withdrawn"
			}
		}
		maps.DeleteFunc(sess.Open, func(id string, _ bool) bool { return withdrawn(id) })
		if len(sess.Open) == 0 {
			delete(s.States, sess.ID)
			sess.Removed = l.Seq
		}
	}, nil
}
