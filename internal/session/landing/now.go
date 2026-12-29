// Which sessions are landing now.

package landing

// Now is the sessions docket runs a land of, or typed into since it started and
// whose landing has not been stopped since: called off, removed or ended. It is
// kept in memory, outside Landings, so that it outlives a new log file. The zero
// value holds none. It is not safe for concurrent use: the caller guards it.
type Now struct {
	bySession map[string]bool
}

// Is reports whether the session is landing now.
func (n *Now) Is(id string) bool { return n.bySession[id] }

// Begin marks the session as landing now and returns the tab to type into. It
// fails as ls.MayLand does, and then marks nothing.
func (n *Now) Begin(ls *Landings, id string) (tab string, err error) {
	tab, err = ls.MayLand(id, n.Is(id))
	if err != nil {
		return "", err
	}
	if n.bySession == nil {
		n.bySession = map[string]bool{}
	}
	n.bySession[id] = true
	return tab, nil
}

// Finish takes that a land begun at the seq since is over; typed says that the
// message was typed. A session docket typed into stays marked, so that one whose
// land.typed could not be written is not typed into again.
func (n *Now) Finish(ls *Landings, id string, since int, typed bool) {
	// After a stop the mark, if any, is a later land's.
	if !typed && !ls.LandStoppedSince(id, since) {
		n.Release(id)
	}
}

// Ended takes that the end of the session was written after the seq before. The
// land the end stopped no longer keeps the session from landing.
func (n *Now) Ended(ls *Landings, id string, before int) {
	if ls.LandStoppedSince(id, before) {
		n.Release(id)
	}
}

// Release takes the mark from the session: its landing was called off, or it was
// removed or left.
func (n *Now) Release(id string) { delete(n.bySession, id) }
