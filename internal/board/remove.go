package board

import (
	"slices"

	"docket/internal/log"
)

// ActionRemoved is the owner removing a session from the board.
const ActionRemoved = "session.removed"

// Removed is the data of a session.removed line: the session removed, and the
// cards the owner named. A nil Cards, which the line then leaves out, names
// every card of the session; an empty one names none.
type Removed struct {
	Mark

	Session string   `json:"session"`
	Cards   []string `json:"cards,omitzero"`
}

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

// LandStoppedSince reports whether a line after seq stopped the landing of the
// session: a remove, whether or not that took it off the board, or an end with
// no finished hand-off.
func (s *sessions) LandStoppedSince(id string, seq int) bool {
	sess := s.session(id)
	return sess != nil && sess.LastStopped > seq
}

// planRemoved takes a session.removed line. It withdraws the cards named, every
// one of the session when none is, and ends a land still in progress. When that
// leaves no card neither sent nor withdrawn, the session is taken off the board and
// what it last said it is doing is forgotten; its tab is kept. Of a session the
// board does not hold it forgets what the session last said and keeps it removed.
func (s *sessions) planRemoved(l log.Line) (func(), error) {
	var d Removed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() {
		sess := s.session(d.Session)
		if sess == nil {
			delete(s.States, d.Session)
			s.keptStated(d.Session).Removed = l.Seq
			return
		}
		left := false
		for i, t := range sess.Threads {
			switch {
			case t.Settled != "":
			case d.Cards == nil || slices.Contains(d.Cards, t.ID):
				sess.Threads[i].Settled = "withdrawn"
			default:
				left = true
			}
		}
		sess.stopLand(l.Seq, "")
		if !left {
			delete(s.States, sess.ID)
			sess.Removed = l.Seq
		}
	}, nil
}
