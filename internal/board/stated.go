package board

// Flagged returns the ids of the sessions that Shown flags as idle, in its
// order.
func (s *State) Flagged() []string {
	return s.Session.Flagged(s.Thread.HasOutstanding, s.Landing.HidesIdle)
}
