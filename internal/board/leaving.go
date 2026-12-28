package board

import (
	"maps"
	"slices"
	"time"

	"docket/internal/log"
	"docket/internal/logline"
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
		_, waits := s.NextBatch(id)
		return waits
	}
	toClose := func(id string) bool {
		_, pending := s.pendingClose(id)
		return pending
	}
	lines := s.sessionsLeaving(o.Runs, o.Landing, s.scheduler.isUnderWay, waits, toClose)
	left := map[string]bool{}
	for _, l := range lines {
		left[l.Session] = true
	}
	onPage := func(id string) bool {
		sess := s.session(id)
		return sess != nil && sess.Removed == 0 && !left[id]
	}
	for _, bead := range s.scheduler.longOver(o.Now, onPage) {
		lines = append(lines, log.Entry{Session: SchedulerSession, Action: logline.ActionSchedulerLeft, Data: logline.SchedulerLeft{Epic: bead}})
	}
	for _, project := range slices.Sorted(maps.Keys(s.units.Statuses)) {
		for _, unit := range slices.Sorted(maps.Keys(s.units.Statuses[project])) {
			if !o.Found(project, unit) {
				lines = append(lines, log.Entry{Action: logline.ActionUnitLeft, Data: logline.UnitLeft{Project: project, Unit: unit}})
			}
		}
	}
	known := slices.Clone(s.Folders)
	for _, dir := range o.Projects {
		if !slices.Contains(known, dir) {
			known = append(known, dir)
			lines = append(lines, log.Entry{Action: logline.ActionProjectKnown, Data: logline.ProjectKnown{Dir: dir}})
		}
	}
	return lines
}

// planProjectKnown takes a project.known line.
func (s *sessions) planProjectKnown(l log.Line) (func(), error) {
	var d logline.ProjectKnown
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Dir) }, nil
}
