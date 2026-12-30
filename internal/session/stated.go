package session

// StatedSession is what is kept of a session that has said what it is doing,
// or that was removed or closed while the board did not hold it, for showing it
// while the board does not.
type StatedSession struct {
	ID, Project string
	// unflagged is the seq of the last line that took the idle flag of its state
	// away, removed that of the line that removed it while the board did not
	// hold it; 0 for none.
	Unflagged, Removed int
	// closed says that its tab was closed while the board did not hold it.
	Closed bool
}

func (s *Sessions) statedSession(id string) *StatedSession {
	for _, st := range s.Stated {
		if st.ID == id {
			return st
		}
	}
	return nil
}

// keptStated returns what is kept of the session, starting to keep it when
// nothing is yet.
func (s *Sessions) keptStated(id string) *StatedSession {
	st := s.statedSession(id)
	if st == nil {
		st = &StatedSession{ID: id}
		s.Stated = append(s.Stated, st)
	}
	return st
}

// noteStated remembers the session and the project it last said it is in.
func (s *Sessions) noteStated(id, project string) {
	s.keptStated(id).Project = project
}

// changeState runs change, with which the line at seq changes what the session
// last said it is doing, and notes when that takes the idle flag of its state away.
func (s *Sessions) changeState(id string, seq int, change func()) {
	flagged := s.States[id].IdleFlag() != 0
	change()
	if flagged && s.States[id].IdleFlag() == 0 {
		s.statedSession(id).Unflagged = seq
	}
}

// ShowsEnded reports whether the session is shown as ended, when it is shown.
func (s *Sessions) ShowsEnded(id string) bool {
	if sess := s.Find(id); sess != nil {
		return sess.Ended
	}
	st := s.statedSession(id)
	return s.EndedAt[id] > 0 || st != nil && st.Closed
}

// Ended reports whether the session has ended, or its tab was closed, and it has
// posted no state and no ask since, also for a session not on the board.
func (s *Sessions) Ended(id string) bool {
	return s.endedLast(id)
}
