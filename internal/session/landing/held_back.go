// Which sessions docket types no nudge into for now.

package landing

import "slices"

// HeldBack reports whether docket types no nudge into the session in the tab of
// tabLabel for now: the session is off limits, is landing now, has a typed land
// still open, or is not linked to that tab. The caller holds the lock that
// guards ls, its sessions and now.
func (ls *Landings) HeldBack(id, tabLabel string, now *Now) bool {
	if ls.sessions.OffLimits(id) != nil {
		return true
	}
	// A land typed before docket started has no mark in now.
	typedLand := slices.ContainsFunc(ls.Open(), func(l InProgress) bool { return l.Session == id })
	return now.Is(id) || typedLand || !ls.sessions.IsLinked(id, tabLabel)
}
