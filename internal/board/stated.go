package board

// statedSession is what is kept of a session that has said what it is doing,
// for showing it while the board does not hold it.
type statedSession struct {
	id, project string
	// unflagged is the seq of the last line that took the idle flag of its state
	// away, removed that of the line that removed it while the board did not
	// hold it; 0 for none.
	unflagged, removed int
}

func (s *State) statedSession(id string) *statedSession {
	for _, st := range s.stated {
		if st.id == id {
			return st
		}
	}
	return nil
}

// noteStated remembers the session and the project it last said it is in.
func (s *State) noteStated(id, project string) {
	st := s.statedSession(id)
	if st == nil {
		st = &statedSession{id: id}
		s.stated = append(s.stated, st)
	}
	st.project = project
}

// changeState runs change, which changes what the session last said it is
// doing, and notes when that takes the idle flag of its state away.
func (s *State) changeState(id string, change func()) {
	flagged := s.states[id].idleFlag() != 0
	change()
	if flagged && s.states[id].idleFlag() == 0 {
		s.statedSession(id).unflagged = s.seq
	}
}

// idleSince returns the idle flag of a session on the board, whose view is sv:
// 0 unless its state flags it and it has no card neither sent nor withdrawn, is
// not replaced, and is not landing, landed or waiting for its hand-off.
func (s *State) idleSince(sess *session, sv SessionView) int64 {
	if len(sess.outstandingCards()) > 0 || sess.replacedTab != "" || sv.Landing || sv.LandNote == landedNote || sv.LandNote == waitingNote {
		return 0
	}
	return s.states[sess.id].idleFlag()
}

// statedViews returns, in the order of their first state line, the views picked
// of the sessions the board does not hold.
func (s *State) statedViews(pick func(*statedSession) (SessionView, bool)) []SessionView {
	var views []SessionView
	for _, st := range s.stated {
		if s.session(st.id) != nil {
			continue
		}
		if sv, ok := pick(st); ok {
			views = append(views, sv)
		}
	}
	return views
}

// shownStated is the view of a session the board does not hold, while it is
// flagged as idle.
func (s *State) shownStated(st *statedSession) (SessionView, bool) {
	since := s.states[st.id].idleFlag()
	sv := SessionView{Session: st.id, Project: st.project, Cards: []Card{}, IdleSince: since}
	sv.Ended = since != 0 && s.endedAt[st.id] > 0
	return s.withAbout(sv), since != 0 && st.removed == 0
}

// changedStated is the view of a session the board does not hold, when it was
// removed, or its idle flag changed or went, after seq.
func (s *State) changedStated(st *statedSession, seq int) (SessionView, bool) {
	sv, shown := s.shownStated(st)
	switch {
	case st.removed > 0:
		sv = SessionView{Session: st.id, Name: s.Name(st.id), Project: st.project, Cards: []Card{}, Removed: true}
		return sv, st.removed > seq
	case shown:
		return sv, s.stateChangedAfter(st.id, seq) || s.nameChangedAfter(st.id, seq)
	}
	return sv, st.unflagged > seq
}
