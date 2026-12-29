package server

import (
	"slices"

	"docket/internal/backlog/scheduler"
	"docket/internal/session/landing"
)

// liveUnit is what the last scan found of the unit of a run. The caller holds
// s.mu.
func (s *server) liveUnit(project, bead string) scheduler.LiveUnit {
	var live scheduler.LiveUnit
	for _, u := range s.units {
		if u.ProjectPath != project || u.Unit != bead {
			continue
		}
		live.Found = true
		if on, blocked := u.BlockedOn(); blocked {
			live.WaitingOn = on
		}
	}
	return live
}

// holdNudge is scheduler.ErrHeld when the session waits on the owner or has
// docket turned off, is landing, or is no longer in the tab of tabLabel. It
// takes mu.
func (s *server) holdNudge(session, tabLabel string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Session.OffLimits(session) != nil {
		return scheduler.ErrHeld
	}
	typedLand := slices.ContainsFunc(s.board.Landing.Open(), func(l landing.InProgress) bool { return l.Session == session })
	if s.runningLandings[session] || typedLand || !s.board.Session.IsLinked(session, tabLabel) {
		return scheduler.ErrHeld
	}
	return nil
}
