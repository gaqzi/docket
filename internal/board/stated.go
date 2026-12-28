package board

import (
	"docket/internal/session"
	"docket/internal/thread"
)

// idleSince returns the idle flag of a session on the board, whose view is sv:
// 0 unless its state flags it and it has no card neither sent nor withdrawn, is
// not replaced, is not landing, landed or waiting for its hand-off, and has no
// tab open that docket failed to close.
func (s *State) idleSince(sess *session.Session, sv SessionView) int64 {
	if s.Thread.HasOutstanding(sess.ID) || sess.ReplacedTab != "" || sv.Landing || sv.LandNote == landedNote || sv.LandNote == waitingNote ||
		s.landingOf(sess.ID).closeFailed() {
		return 0
	}
	return s.Session.States[sess.ID].IdleFlag()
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

// statedViews returns, in the order they were first kept, the views picked of
// the sessions the board does not hold.
func (s *State) statedViews(pick func(*session.StatedSession) (SessionView, bool)) []SessionView {
	var views []SessionView
	for _, st := range s.Session.Stated {
		if s.Session.Find(st.ID) != nil {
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
func (s *State) shownStated(st *session.StatedSession) (SessionView, bool) {
	since := s.Session.States[st.ID].IdleFlag()
	sv := SessionView{Session: st.ID, Project: st.Project, Cards: []thread.Card{}, IdleSince: since}
	sv.Ended = since != 0 && s.Session.ShowsEnded(st.ID)
	return s.withAbout(sv), st.Removed == 0 && (since != 0 || s.Prompts.HasMessage(st.ID))
}

// changedStated is the view of a session the board does not hold, when it was
// removed, its idle flag changed or went, or a message of it was added, claimed
// or dropped, after seq.
func (s *State) changedStated(st *session.StatedSession, seq int) (SessionView, bool) {
	sv, shown := s.shownStated(st)
	switch {
	case st.Removed > 0:
		sv = SessionView{Session: st.ID, Name: s.Session.Name(st.ID), Project: st.Project, Cards: []thread.Card{}, Removed: true}
		return sv, st.Removed > seq
	case shown:
		return sv, st.Unflagged > seq || s.Session.StateChangedAfter(st.ID, seq) || s.Session.NameChangedAfter(st.ID, seq) || s.Prompts.MessagesChangedAfter(st.ID, seq)
	}
	return sv, st.Unflagged > seq || s.Prompts.MessagesChangedAfter(st.ID, seq)
}
