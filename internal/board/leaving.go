package board

import (
	"time"

	"docket/internal/log"
)

// Outside is what Leaving needs to know that the log does not hold. No func of
// it may be nil.
type Outside struct {
	// Runs reports whether a running process holds the session. told is false
	// when the session files cannot tell.
	Runs func(session string) (runs, told bool)
	// Landing reports whether docket is running a land of the session now.
	Landing func(session string) bool
	// Found reports whether the last look for work found the unit.
	Found func(project, unit string) bool
	// Projects are folders docket knows that the log may not show.
	Projects []string
	// Now is the time of the new log file.
	Now time.Time
}

// Leaving returns the lines that take out of the state files what is over with,
// and that keep the folders of o.Projects. A run long over leaves once no session
// of it stays on the board.
func (s *State) Leaving(o Outside) []log.Entry {
	waits := func(id string) bool {
		_, waits := s.Prompts.NextBatch(id)
		return waits
	}
	toClose := func(id string) bool {
		_, pending := s.pendingClose(id)
		return pending
	}
	// A landing keeps its session while docket is landing or restarting it, its
	// restart failed and the owner has not removed it, or docket is still to
	// close its tab.
	keeps := func(id string, removed bool) bool {
		land := s.landingOf(id)
		return land.goesOn(o.Landing(id)) || toClose(id) || land.restartFailed() && !removed
	}
	lines := s.Session.Leaving(o.Runs, s.scheduler.isUnderWay, waits, keeps)
	left := map[string]bool{}
	for _, l := range lines {
		left[l.Session] = true
	}
	onPage := func(id string) bool {
		sess := s.Session.Find(id)
		return sess != nil && sess.Removed == 0 && !left[id]
	}
	lines = append(lines, s.scheduler.longOver(o.Now, onPage)...)
	lines = append(lines, s.Work.Over(o.Found)...)
	return append(lines, s.Session.NewFolders(o.Projects)...)
}
