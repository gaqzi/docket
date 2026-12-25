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
// once a remove forgot its state.
func (s *State) RemovedAt(id string) (int, bool) {
	removed := 0
	if sess := s.session(id); sess != nil {
		removed = sess.removed
	} else if st := s.statedSession(id); st != nil {
		removed = st.removed
	}
	return removed, removed > 0
}

// LandStoppedSince reports whether a line after seq stopped the landing of the
// session: a remove, whether or not that took it off the board, or an end with
// no finished hand-off.
func (s *State) LandStoppedSince(id string, seq int) bool {
	sess := s.session(id)
	return sess != nil && sess.lastStopped > seq
}

// planRemoved is plan for a session.removed line.
func (s *State) planRemoved(l log.Line) (func(), error) {
	var d Removed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	sess := s.session(d.Session)
	if sess == nil {
		return s.planRemovedStated(d.Session)
	}
	named := slices.Clone(d.Cards)
	return func() { s.remove(sess, named) }, nil
}

// planRemovedStated is planRemoved for a session the board does not hold, which
// it knows by the state it holds.
func (s *State) planRemovedStated(id string) (func(), error) {
	if _, held := s.states[id]; !held {
		return nil, refuse(NotFound, "unknown session %s", id)
	}
	return func() {
		delete(s.states, id)
		s.statedSession(id).removed = s.seq
	}, nil
}

// remove withdraws those of the named cards of the session that are neither
// sent nor withdrawn, all of them when named is nil, and ends a land still in
// progress. When that leaves no such card, the session is taken off the board
// and what it last said it is doing is forgotten. Its tab is kept.
func (s *State) remove(sess *session, named []string) {
	withdrawing := sess.outstandingCards()
	if named != nil {
		withdrawing = slices.DeleteFunc(withdrawing, func(e *entry) bool { return !slices.Contains(named, e.card.ID) })
	}
	s.withdraw(withdrawing)
	sess.stopLand(s.seq, "")
	if len(sess.outstandingCards()) == 0 {
		delete(s.states, sess.id)
		sess.removed = s.seq
	}
}
