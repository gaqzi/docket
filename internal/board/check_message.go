package board

import "docket/internal/log"

// CheckMessage returns nil when docket takes a message for the session now.
// Else it returns a *log.RefusalError, the first that applies: NotFound for a
// session docket has had no ask and no state from, or that is removed, also one
// that has since left, Conflict for one a successor replaced, and Conflict for
// one that has ended or whose tab is closed, with no ask and no state since.
func (s *sessions) CheckMessage(id string) error {
	if _, removed := s.RemovedAt(id); removed || s.LeftRemoved[id] || !s.heardFrom(id) {
		return log.Refuse(log.NotFound, "unknown session %s", id)
	}
	if sess := s.session(id); sess != nil && sess.ReplacedTab != "" {
		return log.Refuse(log.Conflict, "session %s was replaced", id)
	}
	if s.endedLast(id) {
		return log.Refuse(log.Conflict, "session %s has ended", id)
	}
	return nil
}

// heardFrom reports whether the session has posted an ask or a state. It says so
// too of one closed while the board did not hold it.
func (s *sessions) heardFrom(id string) bool {
	return s.hasAsked(id) || s.statedSession(id) != nil
}

func (s *sessions) hasAsked(id string) bool {
	sess := s.session(id)
	return sess != nil && sess.Asked
}

// endedLast reports whether the session has ended, or its tab was closed, and it
// has posted no state and no ask since. An end or a close forgets its state.
func (s *sessions) endedLast(id string) bool {
	if _, said := s.States[id]; said {
		return false
	}
	if sess := s.session(id); sess != nil && (sess.Ended || s.hasAsked(id)) {
		// Its next ask clears the mark.
		return sess.Ended
	}
	st := s.statedSession(id)
	return s.EndedAt[id] > 0 || st != nil && st.Closed
}
