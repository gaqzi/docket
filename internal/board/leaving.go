package board

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"time"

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

// The actions of the other lines docket writes about a report it lists.
const (
	// ActionReportClosed is docket having seen that the bead of a report is
	// closed.
	ActionReportClosed = "report.closed"
	// ActionReportRecovered is docket putting a report reviewed before it kept
	// reports in beads in its bead.
	ActionReportRecovered = "report.recovered"
	// ActionReportsRecovered is docket having gone through all of those.
	ActionReportsRecovered = "reports.recovered"
)

// FormatOutcome is the Reviewed.Format of a line that says what became of the
// report.
const FormatOutcome = "outcome"

// Reviewed is the data of a report.reviewed line. One of the format "outcome"
// names the bead the report went into, or none for a dropped report. A line from
// before this format has neither.
type Reviewed struct {
	ID     string `json:"id"`
	Format string `json:"format,omitempty"`
	Bead   string `json:"bead,omitempty"`
}

// ReportClosed is the data of a report.closed line.
type ReportClosed struct {
	ID   string `json:"id"`
	Bead string `json:"bead"`
}

// ReportRecovered is the data of a report.recovered line. At, Text and Files are
// those of the line that filed the report, and empty when no log file kept holds
// it.
type ReportRecovered struct {
	ID    string     `json:"id"`
	At    *time.Time `json:"at,omitempty"`
	Text  string     `json:"text,omitempty"`
	Files []string   `json:"files,omitempty"`
	Bead  string     `json:"bead"`
}

// readReviewedMark is readMark for a report.reviewed line, which has a format of
// its own.
func readReviewedMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	if format, present := keys["format"]; present && string(format) != strconv.Quote(FormatOutcome) {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	return Mark{}, nil
}

// formatRemoved is the SessionLeft.Format of the line of a removed session.
const formatRemoved = "removed"

// SessionLeft is the data of a session.left line. The line of a session that
// left while it was removed has Format "removed" and Removed set. That of any
// other has neither, as has every line from before this format.
type SessionLeft struct {
	Format  string `json:"format,omitempty"`
	Removed bool   `json:"removed,omitempty"`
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
	// Now is the time of the new log file.
	Now time.Time
}

// Leaving returns the lines that take out of the state files what is over with,
// and that keep the folders of o.Projects. A run long over leaves once no session
// of it stays on the board.
func (s *State) Leaving(o Outside) []log.Entry {
	var lines []log.Entry
	left := map[string]bool{}
	for _, id := range s.everySession() {
		if s.isGone(id, o) && !s.hasOpen(id, o) {
			left[id] = true
			lines = append(lines, log.Entry{Session: id, Action: ActionSessionLeft, Data: s.leftData(id)})
		}
	}
	onPage := func(id string) bool {
		sess := s.session(id)
		return sess != nil && sess.Removed == 0 && !left[id]
	}
	for _, bead := range s.scheduler.longOver(o.Now, onPage) {
		lines = append(lines, log.Entry{Session: SchedulerSession, Action: ActionSchedulerLeft, Data: SchedulerLeft{Epic: bead}})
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

// leftData is the data of the session.left line of the session.
func (s *sessions) leftData(id string) SessionLeft {
	if _, removed := s.RemovedAt(id); removed {
		return SessionLeft{Format: formatRemoved, Removed: true}
	}
	return SessionLeft{}
}

// everySession returns each session the state files name, each once, except one that
// has left already and is only in LeftRemoved.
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

// hasOpen reports whether an answer or a message waits for the session, its run is
// under way, docket is landing or restarting it, its restart failed and the owner
// has not removed it, or docket is still to close its tab.
func (s *State) hasOpen(id string, o Outside) bool {
	if _, waits := s.NextBatch(id); waits || s.scheduler.isUnderWay(id) {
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

// readLeftMark is readMark for a session.left line, which has a format of its
// own.
func readLeftMark(l log.Line) (Mark, error) {
	var keys map[string]json.RawMessage
	if err := decode(l, &keys); err != nil {
		return Mark{}, err
	}
	format, present := keys["format"]
	if !present {
		return Mark{}, nil
	}
	if string(format) != strconv.Quote(formatRemoved) {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
	}
	var d SessionLeft
	if err := decode(l, &d); err != nil {
		return Mark{}, err
	}
	if !d.Removed {
		return Mark{}, log.Refuse(log.Invalid, "data of %s has the format %q and no removed", l.Action, d.Format)
	}
	return Mark{}, nil
}

// planSessionLeft takes a session.left line. Whether the session left removed is
// read from the line alone, so that a replay marks what the writer marked.
func (s *sessions) planSessionLeft(l log.Line) (func(), error) {
	var d SessionLeft
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	id := l.Session
	return func() {
		if d.Removed {
			s.LeftRemoved[id] = true
		}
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
