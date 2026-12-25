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
// and it has posted no ask since.
func (s *State) RemovedAt(id string) (int, bool) {
	sess := s.session(id)
	if sess == nil || sess.removed == 0 {
		return 0, false
	}
	return sess.removed, true
}

// RemovedSince reports whether a line after seq is a remove of the session,
// whether or not that took it off the board.
func (s *State) RemovedSince(id string, seq int) bool {
	sess := s.session(id)
	return sess != nil && sess.lastRemoved > seq
}

// planRemoved is plan for a session.removed line.
func (s *State) planRemoved(l log.Line) (func(), error) {
	var d Removed
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	sess := s.session(d.Session)
	if sess == nil {
		return nil, refuse(NotFound, "unknown session %s", d.Session)
	}
	named := slices.Clone(d.Cards)
	return func() { s.remove(sess, named) }, nil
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
	if sess.land.typed > 0 && !sess.land.over {
		sess.land.typed = 0
		sess.label(s.seq, "")
	}
	sess.lastRemoved = s.seq
	if len(sess.outstandingCards()) == 0 {
		delete(s.states, sess.id)
		sess.removed = s.seq
	}
}
