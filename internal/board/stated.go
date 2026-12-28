package board

import "docket/internal/thread"

// statedSession is what is kept of a session that has said what it is doing,
// or that was removed or closed while the board did not hold it, for showing it
// while the board does not.
type statedSession struct {
	ID, Project string
	// unflagged is the seq of the last line that took the idle flag of its state
	// away, removed that of the line that removed it while the board did not
	// hold it; 0 for none.
	Unflagged, Removed int
	// closed says that its tab was closed while the board did not hold it.
	Closed bool
}

func (s *sessions) statedSession(id string) *statedSession {
	for _, st := range s.Stated {
		if st.ID == id {
			return st
		}
	}
	return nil
}

// keptStated returns what is kept of the session, starting to keep it when
// nothing is yet.
func (s *sessions) keptStated(id string) *statedSession {
	st := s.statedSession(id)
	if st == nil {
		st = &statedSession{ID: id}
		s.Stated = append(s.Stated, st)
	}
	return st
}

// noteStated remembers the session and the project it last said it is in.
func (s *sessions) noteStated(id, project string) {
	s.keptStated(id).Project = project
}

// changeState runs change, with which the line at seq changes what the session
// last said it is doing, and notes when that takes the idle flag of its state away.
func (s *sessions) changeState(id string, seq int, change func()) {
	flagged := s.States[id].idleFlag() != 0
	change()
	if flagged && s.States[id].idleFlag() == 0 {
		s.statedSession(id).Unflagged = seq
	}
}

// idleSince returns the idle flag of a session on the board, whose view is sv:
// 0 unless its state flags it and it has no card neither sent nor withdrawn, is
// not replaced, is not landing, landed or waiting for its hand-off, and has no
// tab open that docket failed to close.
func (s *State) idleSince(sess *session, sv SessionView) int64 {
	if len(s.outstandingCards(sess.ID)) > 0 || sess.ReplacedTab != "" || sv.Landing || sv.LandNote == landedNote || sv.LandNote == waitingNote ||
		sess.Land.CloseFailed && !sess.Land.Closed {
		return 0
	}
	return s.States[sess.ID].idleFlag()
}

// Flagged returns the ids of the sessions that Shown flags as idle, in its
// order.
func (s *State) Flagged() []string {
	var ids []string
	for _, sv := range s.Shown().Sessions {
		if sv.IdleSince != 0 {
			ids = append(ids, sv.Session)
		}
	}
	return ids
}

// showsEnded reports whether the session is shown as ended, when it is shown.
func (s *sessions) showsEnded(id string) bool {
	if sess := s.session(id); sess != nil {
		return sess.Ended
	}
	st := s.statedSession(id)
	return s.EndedAt[id] > 0 || st != nil && st.Closed
}

// statedViews returns, in the order they were first kept, the views picked of
// the sessions the board does not hold.
func (s *State) statedViews(pick func(*statedSession) (SessionView, bool)) []SessionView {
	var views []SessionView
	for _, st := range s.Stated {
		if s.session(st.ID) != nil {
			continue
		}
		if sv, ok := pick(st); ok {
			views = append(views, sv)
		}
	}
	return views
}

// shownStated is the view of a session the board does not hold, while it is
// flagged as idle or has a message not claimed.
func (s *State) shownStated(st *statedSession) (SessionView, bool) {
	since := s.States[st.ID].idleFlag()
	sv := SessionView{Session: st.ID, Project: st.Project, Cards: []thread.Card{}, IdleSince: since}
	sv.Ended = since != 0 && s.showsEnded(st.ID)
	return s.withAbout(sv), st.Removed == 0 && (since != 0 || s.answers.hasMessage(st.ID))
}

// changedStated is the view of a session the board does not hold, when it was
// removed, its idle flag changed or went, or a message of it was added, claimed
// or dropped, after seq.
func (s *State) changedStated(st *statedSession, seq int) (SessionView, bool) {
	sv, shown := s.shownStated(st)
	switch {
	case st.Removed > 0:
		sv = SessionView{Session: st.ID, Name: s.Name(st.ID), Project: st.Project, Cards: []thread.Card{}, Removed: true}
		return sv, st.Removed > seq
	case shown:
		return sv, st.Unflagged > seq || s.stateChangedAfter(st.ID, seq) || s.nameChangedAfter(st.ID, seq) || s.answers.messagesChangedAfter(st.ID, seq)
	}
	return sv, st.Unflagged > seq || s.answers.messagesChangedAfter(st.ID, seq)
}
