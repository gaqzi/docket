package server

import "docket/internal/backlog/scheduler"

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

// holdNudge is scheduler.ErrHeld when docket types no nudge into the session in
// the tab of tabLabel for now. It takes mu.
func (s *server) holdNudge(session, tabLabel string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.board.Landing.HeldBack(session, tabLabel, &s.landingNow) {
		return scheduler.ErrHeld
	}
	return nil
}
