// Package scheduler keeps the slots filled with ready beads: on or off, the
// runs, which bead is next, when a run is over and what a run is started with.
// Opening the tab of a run is not of it.
package scheduler

import (
	"errors"
	"slices"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

const (
	// Session tags the lines the scheduler logs.
	Session = "scheduler"
	// runKept is how long after its start a run that is over is kept.
	runKept = 7 * 24 * time.Hour
)

// Run is a run of the scheduler as the page shows it. Token is that of its last
// tab, and StartedAt is in UTC, to the second.
type Run struct {
	Epic      string    `json:"epic"`
	Title     string    `json:"title"`
	Project   string    `json:"project"`
	Token     string    `json:"token"`
	StartedAt time.Time `json:"startedAt"`
	Standing  string    `json:"standing"`
	Flag      *RunFlag  `json:"flag,omitempty"`
}

// RunFlag is what the owner's attention is called to on a run: its kind, since
// when it stands and, for an ended run, why.
type RunFlag struct {
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
	Why  string    `json:"why,omitempty"`
}

// Runs is the runs of the scheduler and whether it is on. It changes by a line
// alone, told to its Projection and its Marks, and is not safe for concurrent
// use.
type Runs struct {
	kept kept
	// marks holds, by session, the seq of the scheduler.started line that named
	// it, which changed what is shown of it. No state file holds it: the lines of
	// Marks are all in the current log file.
	marks map[string]int
}

// New returns a scheduler that is off and has started nothing.
func New() *Runs {
	return &Runs{marks: map[string]int{}}
}

// Projection returns what the Runs take of the log, and their state file.
func (rs *Runs) Projection() projection.Projection {
	// Its first format is 2, as projection.Set.Load does not use one of format 1 as it stands.
	return projection.Projection{Name: "scheduler", Format: 2, Holds: &rs.kept, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionStatus: rs.kept.planStatus,
		logline.ActionStarted: rs.kept.planSuccessor, logline.ActionLinked: rs.kept.planLinked,
		logline.ActionSchedulerSwitched: rs.kept.planSwitched, logline.ActionSchedulerStarted: rs.kept.planStarted,
		logline.ActionSchedulerEnded: rs.kept.planEnded, logline.ActionSchedulerLeft: rs.kept.planLeft,
		logline.ActionSchedulerPasted: rs.kept.planPasted, logline.ActionSchedulerNudged: rs.kept.planNudged,
		logline.ActionPosted: rs.kept.planPosted,
	}, Added: true, Whole: rs.kept.whole}
}

// kept is what the state file of the scheduler holds, under the names of its
// fields. Each is exported, as encoding/json leaves out any other in silence.
type kept struct {
	// On is what the last scheduler.switched line says.
	On bool
	// Started holds each bead ever started.
	Started []string
	// Runs holds the runs not yet taken out, in the order they started.
	Runs []run
}

// run is one bead the scheduler started.
type run struct {
	Epic, Title, Project string
	StartedAt            time.Time
	// Tabs are the run's first tab and those of its successors.
	Tabs     []runTab
	Sessions []string
	// Status is what the last status line of the run's unit says.
	Status runStatus
	// Finished says that a status line after the start gave the run's unit the
	// standing done or landed.
	Finished bool
	// CardSinceDone says that a card was posted since the unit was done, Pasted
	// and Block hold the text pasted and not submitted and the block it is in,
	// Nudged says when docket nudged the run and Resumed when it resumed it,
	// which no line sets yet, and Ended and Why say when and why the run ended.
	CardSinceDone bool
	Pasted, Block string
	Nudged        time.Time
	Resumed       time.Time
	Ended         time.Time
	Why           string
}

// whole fails unless each run has an epic, a project and a tab, each of its
// tabs has a token and a window, and its epic is among those started.
func (s *kept) whole() error {
	broken := slices.ContainsFunc(s.Runs, func(r run) bool {
		return r.Epic == "" || r.Project == "" || len(r.Tabs) == 0 || !slices.Contains(s.Started, r.Epic) ||
			slices.ContainsFunc(r.Tabs, func(t runTab) bool { return t.Token == "" || t.Window == "" })
	})
	if broken {
		return errors.New("holds a run that is not whole")
	}
	return nil
}

type runTab struct {
	Token, Window string
}

type runStatus struct {
	Standing, State, Why string
}

// landed reports whether the last status of the run's unit is landed.
func (r run) landed() bool { return r.Status.Standing == "landed" }

// over reports whether the run has landed or ended.
func (r run) over() bool { return r.landed() || !r.Ended.IsZero() }

// unfinished reports whether the run has neither finished nor ended.
func (r run) unfinished() bool { return !r.Finished && r.Ended.IsZero() }

// UnfinishedRun is what tells whether a run that has neither finished nor ended
// is to end.
type UnfinishedRun struct {
	Epic string
	// Window is that of the run's last tab.
	Window string
	// Failed says that the last status of the run's unit has the state failed,
	// and Why is that status's why.
	Failed bool
	Why    string
}

// On reports whether the scheduler was last switched on. It is off before any
// switch.
func (rs *Runs) On() bool {
	return rs.kept.On
}

// Scheduled reports whether the scheduler has ever started the bead.
func (rs *Runs) Scheduled(bead string) bool {
	return slices.Contains(rs.kept.Started, bead)
}

// ScheduledFor returns the bead of the run the scheduler holds that the tab of
// token is of, as its first tab or one of a successor, "" for any other tab.
func (rs *Runs) ScheduledFor(token string) string {
	if r := rs.kept.runOfTab(token); r != nil {
		return r.Epic
	}
	return ""
}

// HasUnfinished reports whether a run has not ended and has had no status line
// with the standing done or landed for its unit since it started.
func (rs *Runs) HasUnfinished() bool {
	return slices.ContainsFunc(rs.kept.Runs, run.unfinished)
}

// Unfinished returns the runs that HasUnfinished counts, in the order they
// started.
func (rs *Runs) Unfinished() []UnfinishedRun {
	var runs []UnfinishedRun
	for _, r := range rs.kept.Runs {
		if r.unfinished() {
			runs = append(runs, UnfinishedRun{Epic: r.Epic, Window: r.lastTab().Window,
				Failed: r.Status.State == "failed", Why: r.Status.Why})
		}
	}
	return runs
}

// List returns each run the scheduler holds, in the order they started, never
// nil. Only an ended run has a Flag.
func (rs *Runs) List() []Run {
	runs := []Run{}
	for _, r := range rs.kept.Runs {
		runs = append(runs, r.shown())
	}
	return runs
}

// NotOver is a run that has neither landed nor ended, as what tells whether it
// sits idle needs it. Token and Window are those of its last tab.
type NotOver struct {
	Epic, Project, Token, Window, Block string
	Nudged                              time.Time
	// AwaitsNobody reports whether the unit of the run shows no work under way
	// and nothing that docket or dispatch will take further, given whether the
	// live scan found the unit and what a blocked one waits on.
	AwaitsNobody func(found bool, waitingOn string) bool
}

// NotOver returns each run that has neither landed nor ended, in the order they
// started.
func (rs *Runs) NotOver() []NotOver {
	var runs []NotOver
	for _, r := range rs.kept.Runs {
		if r.over() {
			continue
		}
		tab := r.lastTab()
		runs = append(runs, NotOver{Epic: r.Epic, Project: r.Project, Token: tab.Token, Window: tab.Window,
			Block: r.Block, Nudged: r.Nudged, AwaitsNobody: r.awaitsNobody})
	}
	return runs
}

// awaitsNobody reports whether the unit of the run shows no work under way and
// nothing that docket or dispatch will take further: it is absent, done with no
// card posted since, or blocked waiting on the owner.
func (r run) awaitsNobody(found bool, waitingOn string) bool {
	switch {
	case r.Status.State == "failed":
		return false
	case r.Status.Standing == "":
		return !found
	case r.Status.Standing == "done":
		return !r.CardSinceDone
	}
	return r.Status.Standing == "blocked" && waitingOn == "human"
}

// shown is the run as the page shows it.
func (r run) shown() Run {
	shown := Run{Epic: r.Epic, Title: r.Title, Project: r.Project, Token: r.lastTab().Token,
		StartedAt: toSecond(r.StartedAt), Standing: r.standing()}
	if !r.Ended.IsZero() {
		shown.Flag = &RunFlag{Kind: "ended", At: toSecond(r.Ended), Why: r.Why}
	}
	return shown
}

// standing is where the run stands, as the page says it.
func (r run) standing() string {
	switch {
	case !r.Ended.IsZero():
		return "ended"
	case r.Status.Standing == "":
		return "starting"
	case r.Status.Standing == "done":
		return "ready to land"
	case r.Status.Standing == "blocked", r.Status.Standing == "landed":
		return r.Status.Standing
	}
	return "working"
}

// lastTab is the run's first tab, or that of its last successor.
func (r run) lastTab() runTab { return r.Tabs[len(r.Tabs)-1] }

// toSecond is the instant in UTC, to the second.
func toSecond(at time.Time) time.Time { return at.UTC().Truncate(time.Second) }

// UnderWay reports whether the session is of a run that has neither ended nor
// landed.
func (rs *Runs) UnderWay(session string) bool {
	return slices.ContainsFunc(rs.kept.Runs, func(r run) bool { return !r.over() && slices.Contains(r.Sessions, session) })
}

// runOfTab returns the run one of whose tabs has the token, nil when there is
// none.
func (s *kept) runOfTab(token string) *run {
	for i, r := range s.Runs {
		if slices.ContainsFunc(r.Tabs, func(t runTab) bool { return t.Token == token }) {
			return &s.Runs[i]
		}
	}
	return nil
}

// LongOver returns the line of each run that is over, started more than seven
// days before now and with no session that onPage reports.
func (rs *Runs) LongOver(now time.Time, onPage func(session string) bool) []log.Entry {
	var lines []log.Entry
	for _, r := range rs.kept.Runs {
		if r.over() && now.Sub(r.StartedAt) > runKept && !slices.ContainsFunc(r.Sessions, onPage) {
			lines = append(lines, log.Entry{Session: Session, Action: logline.ActionSchedulerLeft, Data: logline.SchedulerLeft{Epic: r.Epic}})
		}
	}
	return lines
}

// planSwitched takes a scheduler.switched line.
func (s *kept) planSwitched(l log.Line) (func(), error) {
	var d logline.SchedulerSwitched
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.On = d.On }, nil
}

// planStarted takes a scheduler.started line.
func (s *kept) planStarted(l log.Line) (func(), error) {
	var d logline.SchedulerStarted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Epic == "" || d.Project == "" || d.Token == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs an epic, a project and a token", l.Action)
	}
	started := run{Epic: d.Epic, Title: d.Title, Project: d.Project, StartedAt: l.At, Tabs: []runTab{{d.Token, d.Window}}}
	if d.Session != "" {
		started.Sessions = []string{d.Session}
	}
	return func() {
		if !slices.Contains(s.Started, d.Epic) {
			s.Started = append(s.Started, d.Epic)
		}
		s.Runs = append(s.Runs, started)
	}, nil
}

// planLinked takes a session.linked line, which puts the session in the run of
// its tab.
func (s *kept) planLinked(l log.Line) (func(), error) {
	var d logline.Linked
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	r := s.runOfTab(d.Tab)
	if r == nil || slices.Contains(r.Sessions, l.Session) {
		return nil, nil
	}
	return func() { r.Sessions = append(r.Sessions, l.Session) }, nil
}

// planSuccessor takes a session.started line, which under the session of a run
// is the tab of its successor.
func (s *kept) planSuccessor(l log.Line) (func(), error) {
	var d logline.Started
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return slices.Contains(r.Sessions, l.Session) })
	if i < 0 || s.runOfTab(d.Token) != nil {
		return nil, nil
	}
	return func() {
		s.Runs[i].Tabs = append(s.Runs[i].Tabs, runTab{d.Token, d.Window})
		// A text pasted into the tab before is not to be submitted in this one.
		s.Runs[i].Pasted, s.Runs[i].Block = "", ""
	}, nil
}

// planStatus takes a status line, which can finish the run of its unit.
func (s *kept) planStatus(l log.Line) (func(), error) {
	var d map[string]any
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	// A field that is not text names no run and no standing.
	text := func(name string) string {
		value, _ := d[name].(string)
		return value
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Project == text("project") && r.Epic == text("unit") })
	if i < 0 {
		return nil, nil
	}
	status := runStatus{Standing: text("standing"), State: text("state"), Why: text("why")}
	return func() {
		s.Runs[i].Status = status
		s.Runs[i].Finished = s.Runs[i].Finished || status.Standing == "done" || status.Standing == "landed"
		if status.Standing == "done" {
			s.Runs[i].CardSinceDone = false
		}
	}, nil
}

// planPosted takes an asks.posted line, which under the session of a run whose
// unit is done shows that the run has reached the docket since.
func (s *kept) planPosted(l log.Line) (func(), error) {
	i := slices.IndexFunc(s.Runs, func(r run) bool {
		return r.Status.Standing == "done" && !r.CardSinceDone && slices.Contains(r.Sessions, l.Session)
	})
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].CardSinceDone = true }, nil
}

// planPasted takes a scheduler.pasted line.
func (s *kept) planPasted(l log.Line) (func(), error) {
	var d logline.SchedulerPasted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Epic == "" || d.Block == "" || d.Text == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs an epic, a block and a text", l.Action)
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Epic == d.Epic })
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].Pasted, s.Runs[i].Block = d.Text, d.Block }, nil
}

// planNudged takes a scheduler.nudged line.
func (s *kept) planNudged(l log.Line) (func(), error) {
	var d logline.SchedulerNudged
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Epic == d.Epic })
	if i < 0 {
		return nil, nil
	}
	return func() {
		s.Runs[i].Nudged = l.At
		s.Runs[i].Pasted, s.Runs[i].Block = "", ""
	}, nil
}

// planEnded takes a scheduler.ended line.
func (s *kept) planEnded(l log.Line) (func(), error) {
	var d logline.SchedulerEnded
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Epic == d.Epic })
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].Ended, s.Runs[i].Why = l.At, d.Why }, nil
}

// planLeft takes a scheduler.left line.
func (s *kept) planLeft(l log.Line) (func(), error) {
	var d logline.SchedulerLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.Runs = slices.DeleteFunc(s.Runs, func(r run) bool { return r.Epic == d.Epic }) }, nil
}
