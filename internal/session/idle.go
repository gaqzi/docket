package session

import "time"

// IdleSince returns the idle flag of a session on the board: 0 unless its state
// flags it and it has no open thread, is not replaced and its landing does not
// hide that it is idle. openThread reports whether it has a thread neither sent
// nor withdrawn in the current log file, and hidden whether its landing hides
// that it is idle, given whether it has ended.
func (s *Sessions) IdleSince(sess *Session, openThread func(session string) bool, hidden func(session string, ended bool) bool) int64 {
	if openThread(sess.ID) || sess.ReplacedTabLabel != "" || hidden(sess.ID, sess.Ended) {
		return 0
	}
	return s.States[sess.ID].IdleFlag()
}

// IdleWithNothingDue returns since when the session has been flagged as idle
// with nothing on its way to it, zero when it is not: also for a session not on
// the board, removed or ended, and for one with an answer or a message not
// picked up, which waits says, or picked up with nothing said since. openThread
// and hidden are those of IdleSince.
func (s *Sessions) IdleWithNothingDue(id string, waits bool, openThread func(session string) bool, hidden func(session string, ended bool) bool) time.Time {
	sess := s.Find(id)
	if sess == nil || sess.Removed > 0 || s.EndedSince(id, sess.Linked) {
		return time.Time{}
	}
	if waits || s.States[id] != nil && s.States[id].Claimed {
		return time.Time{}
	}
	since := s.IdleSince(sess, openThread, hidden)
	if since == 0 {
		return time.Time{}
	}
	return time.UnixMilli(since)
}

// Flagged returns the ids of the sessions flagged as idle: those on the board
// and not removed, then, in the order of their first state line, those the board
// does not hold. openThread and hidden are those of IdleSince.
func (s *Sessions) Flagged(openThread func(session string) bool, hidden func(session string, ended bool) bool) []string {
	var ids []string
	for _, sess := range s.Board {
		if sess.Removed == 0 && s.IdleSince(sess, openThread, hidden) != 0 {
			ids = append(ids, sess.ID)
		}
	}
	for _, st := range s.Stated {
		if s.Find(st.ID) == nil && st.Removed == 0 && s.States[st.ID].IdleFlag() != 0 {
			ids = append(ids, st.ID)
		}
	}
	return ids
}
