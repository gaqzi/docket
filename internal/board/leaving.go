package board

import (
	"maps"
	"slices"

	"docket/internal/log"
)

// The actions of the lines that take an entry out of a state file and that
// docket writes itself, as a new log file starts.
const (
	// ActionReviewed is docket having seen that a report is reviewed.
	ActionReviewed = "report.reviewed"
	// ActionSessionLeft is docket having found that a session is gone with
	// nothing open.
	ActionSessionLeft = "session.left"
	// ActionUnitLeft is docket's last look for work not having found the unit.
	ActionUnitLeft = "unit.left"
	// ActionProjectKnown is docket keeping the folder of a project it found.
	ActionProjectKnown = "project.known"
)

// Reviewed is the data of a report.reviewed line.
type Reviewed struct {
	ID string `json:"id"`
}

// UnitLeft is the data of a unit.left line.
type UnitLeft struct {
	Project string `json:"project"`
	Unit    string `json:"unit"`
}

// ProjectKnown is the data of a project.known line.
type ProjectKnown struct {
	Dir string `json:"dir"`
}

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
}

// Leaving returns the lines that take out of the state files what is over with,
// and that keep the folders of o.Projects.
func (s *State) Leaving(o Outside) []log.Entry {
	var lines []log.Entry
	for _, id := range s.everySession() {
		if s.isGone(id, o) && !s.hasOpen(id, o) {
			lines = append(lines, log.Entry{Session: id, Action: ActionSessionLeft, Data: struct{}{}})
		}
	}
	for _, project := range slices.Sorted(maps.Keys(s.units.Statuses)) {
		for _, unit := range slices.Sorted(maps.Keys(s.units.Statuses[project])) {
			if !o.Found(project, unit) {
				lines = append(lines, log.Entry{Action: ActionUnitLeft, Data: UnitLeft{Project: project, Unit: unit}})
			}
		}
	}
	known := slices.Clone(s.Folders)
	for _, dir := range o.Projects {
		if !slices.Contains(known, dir) {
			known = append(known, dir)
			lines = append(lines, log.Entry{Action: ActionProjectKnown, Data: ProjectKnown{Dir: dir}})
		}
	}
	return lines
}

// everySession returns each session the state files name, each once.
func (s *sessions) everySession() []string {
	ids := s.KnownSessions()
	add := func(id string) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.Names)) {
		add(id)
	}
	for _, id := range slices.Sorted(maps.Keys(s.EndedAt)) {
		add(id)
	}
	for _, id := range slices.Sorted(maps.Keys(s.Off)) {
		add(id)
	}
	return ids
}

// isGone reports whether no running process holds the session or, when the
// session files cannot tell, whether it is shown ended.
func (s *sessions) isGone(id string, o Outside) bool {
	runs, told := o.Runs(id)
	if runs {
		return false
	}
	return told || s.showsEnded(id)
}

// hasOpen reports whether an answer waits for the session, docket is landing or
// restarting it, its restart failed and the owner has not removed it, or docket
// is still to close its tab.
func (s *State) hasOpen(id string, o Outside) bool {
	if _, waits := s.NextBatch(id); waits {
		return true
	}
	sess := s.session(id)
	if sess == nil {
		return false
	}
	// The server goes on marking a land that is over.
	if o.Landing(id) && (!sess.Land.Over || sess.Land.Requested > sess.Land.Typed) {
		return true
	}
	if _, pending := s.pendingClose(id); pending {
		return true
	}
	return sess.Land.Typed > 0 && !sess.Land.Over || sess.Land.Failed && sess.Removed == 0
}

// planSessionLeft takes a session.left line.
func (s *sessions) planSessionLeft(l log.Line) (func(), error) {
	id := l.Session
	return func() {
		s.Board = slices.DeleteFunc(s.Board, func(sess *session) bool { return sess.ID == id })
		s.Stated = slices.DeleteFunc(s.Stated, func(st *statedSession) bool { return st.ID == id })
		delete(s.States, id)
		delete(s.Names, id)
		delete(s.Off, id)
		delete(s.EndedAt, id)
	}, nil
}

// planProjectKnown takes a project.known line.
func (s *sessions) planProjectKnown(l log.Line) (func(), error) {
	var d ProjectKnown
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() { s.addFolder(d.Dir) }, nil
}
