package board

import (
	"slices"
	"time"

	"docket/internal/log"
)

// The actions of the scheduler.
const (
	// ActionSchedulerSwitched is the owner turning the scheduler on or off.
	ActionSchedulerSwitched = "scheduler.switched"
	// ActionSchedulerStarted is the scheduler having opened a tab for a bead,
	// which starts its run.
	ActionSchedulerStarted = "scheduler.started"
	// ActionSchedulerEnded is docket having found that a run ended before it was
	// ready to land, which frees its slot.
	ActionSchedulerEnded = "scheduler.ended"
	// ActionSchedulerLeft is docket having found that a run is long over, which
	// takes it out of the state files.
	ActionSchedulerLeft = "scheduler.left"
	// ActionSchedulerPasted is docket having pasted the nudge of a run and not
	// submitted it: it held Enter back, or rex refused it.
	ActionSchedulerPasted = "scheduler.pasted"
	// ActionSchedulerNudged is docket having nudged an idle run.
	ActionSchedulerNudged = "scheduler.nudged"
)

const (
	// SchedulerSession tags the lines the scheduler logs.
	SchedulerSession = "scheduler"
	// SchedulerFile is the name of the state file of the scheduler.
	SchedulerFile = "scheduler"
	// runKept is how long after its start a run that is over is kept.
	runKept = 7 * 24 * time.Hour
)

// SchedulerSwitched is the data of a scheduler.switched line.
type SchedulerSwitched struct {
	Mark

	On bool `json:"on"`
}

// SchedulerStarted is the data of a scheduler.started line: the bead and its
// title, the directory of its project, the token and window of the run's tab
// and the session that has reported in from it, "" when none has.
type SchedulerStarted struct {
	Epic    string `json:"epic"`
	Title   string `json:"title"`
	Project string `json:"project"`
	Token   string `json:"token"`
	Window  string `json:"window"`
	Session string `json:"session,omitempty"`
}

// SchedulerEnded is the data of a scheduler.ended line: the bead of the run and
// why it ended.
type SchedulerEnded struct {
	Epic string `json:"epic"`
	Why  string `json:"why"`
}

// SchedulerLeft is the data of a scheduler.left line.
type SchedulerLeft struct {
	Epic string `json:"epic"`
}

// SchedulerPasted is the data of a scheduler.pasted line: the bead of the run,
// the block the text was pasted into and the text.
type SchedulerPasted struct {
	Epic  string `json:"epic"`
	Block string `json:"block"`
	Text  string `json:"text"`
}

// SchedulerNudged is the data of a scheduler.nudged line: the bead of the run
// and the token of its last tab.
type SchedulerNudged struct {
	Epic  string `json:"epic"`
	Token string `json:"token"`
}

// Run is a run of the scheduler as the board shows it. Token is that of its last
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

// scheduler is what the scheduler has to remember.
type scheduler struct {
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

// runsAreWhole reports whether each run has an epic, a project and a tab, each of
// its tabs has a token and a window, and its epic is among those started.
func (s *scheduler) runsAreWhole() bool {
	return !slices.ContainsFunc(s.Runs, func(r run) bool {
		return r.Epic == "" || r.Project == "" || len(r.Tabs) == 0 || !slices.Contains(s.Started, r.Epic) ||
			slices.ContainsFunc(r.Tabs, func(t runTab) bool { return t.Token == "" || t.Window == "" })
	})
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

// MaxRuns is how many runs the scheduler has unfinished at once on a machine
// with the CPUs: half of them, rounded down, and at least one.
func MaxRuns(cpus int) int {
	return max(cpus/2, 1)
}

// SchedulerOn reports whether the scheduler was last switched on. It is off
// before any switch.
func (s *State) SchedulerOn() bool {
	return s.scheduler.On
}

// Scheduled reports whether the scheduler has ever started the bead.
func (s *State) Scheduled(bead string) bool {
	return slices.Contains(s.scheduler.Started, bead)
}

// IsRunTab reports whether token is that of a tab of a run the scheduler holds:
// the run's first tab or one of a successor.
func (s *State) IsRunTab(token string) bool {
	return s.scheduler.runOfTab(token) != nil
}

// HasUnfinishedRun reports whether a run has not ended and has had no status
// line with the standing done or landed for its unit since it started.
func (s *State) HasUnfinishedRun() bool {
	return slices.ContainsFunc(s.scheduler.Runs, run.unfinished)
}

// UnfinishedRuns returns the runs that HasUnfinishedRun counts, in the order
// they started.
func (s *State) UnfinishedRuns() []UnfinishedRun {
	var runs []UnfinishedRun
	for _, r := range s.scheduler.Runs {
		if r.unfinished() {
			runs = append(runs, UnfinishedRun{Epic: r.Epic, Window: r.lastTab().Window,
				Failed: r.Status.State == "failed", Why: r.Status.Why})
		}
	}
	return runs
}

// Runs returns each run the scheduler holds, in the order they started, never
// nil. Only an ended run has a Flag.
func (s *State) Runs() []Run {
	runs := []Run{}
	for _, r := range s.scheduler.Runs {
		runs = append(runs, r.shown())
	}
	return runs
}

// shown is the run as the board shows it.
func (r run) shown() Run {
	shown := Run{Epic: r.Epic, Title: r.Title, Project: r.Project, Token: r.lastTab().Token,
		StartedAt: toSecond(r.StartedAt), Standing: r.standing()}
	if !r.Ended.IsZero() {
		shown.Flag = &RunFlag{Kind: "ended", At: toSecond(r.Ended), Why: r.Why}
	}
	return shown
}

// standing is where the run stands, as the board says it.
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
func (s *State) UnderWay(session string) bool {
	return s.scheduler.isUnderWay(session)
}

// runOfTab returns the run one of whose tabs has the token, nil when there is
// none.
func (s *scheduler) runOfTab(token string) *run {
	for i, r := range s.Runs {
		if slices.ContainsFunc(r.Tabs, func(t runTab) bool { return t.Token == token }) {
			return &s.Runs[i]
		}
	}
	return nil
}

// scheduledFor returns the bead the scheduler opened the tab of the token for,
// "" for any other tab.
func (s *scheduler) scheduledFor(token string) string {
	if r := s.runOfTab(token); r != nil {
		return r.Epic
	}
	return ""
}

// isUnderWay reports whether the session is of a run that has neither ended nor
// landed.
func (s *scheduler) isUnderWay(session string) bool {
	return slices.ContainsFunc(s.Runs, func(r run) bool { return !r.over() && slices.Contains(r.Sessions, session) })
}

// longOver returns the bead of each run that is over, started more than runKept
// before now and with no session that onPage reports.
func (s *scheduler) longOver(now time.Time, onPage func(session string) bool) []string {
	var beads []string
	for _, r := range s.Runs {
		if r.over() && now.Sub(r.StartedAt) > runKept && !slices.ContainsFunc(r.Sessions, onPage) {
			beads = append(beads, r.Epic)
		}
	}
	return beads
}

// planSwitched takes a scheduler.switched line.
func (s *scheduler) planSwitched(l log.Line) (func(), error) {
	var d SchedulerSwitched
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() { s.On = d.On }, nil
}

// planStarted takes a scheduler.started line.
func (s *scheduler) planStarted(l log.Line) (func(), error) {
	var d SchedulerStarted
	if err := decode(l, &d); err != nil {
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
func (s *scheduler) planLinked(l log.Line) (func(), error) {
	var d Linked
	if err := decode(l, &d); err != nil {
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
func (s *scheduler) planSuccessor(l log.Line) (func(), error) {
	var d Started
	if err := decode(l, &d); err != nil {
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
func (s *scheduler) planStatus(l log.Line) (func(), error) {
	var d map[string]any
	if err := decode(l, &d); err != nil {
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
func (s *scheduler) planPosted(l log.Line) (func(), error) {
	i := slices.IndexFunc(s.Runs, func(r run) bool {
		return r.Status.Standing == "done" && !r.CardSinceDone && slices.Contains(r.Sessions, l.Session)
	})
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].CardSinceDone = true }, nil
}

// planPasted takes a scheduler.pasted line.
func (s *scheduler) planPasted(l log.Line) (func(), error) {
	var d SchedulerPasted
	if err := decode(l, &d); err != nil {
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
func (s *scheduler) planNudged(l log.Line) (func(), error) {
	var d SchedulerNudged
	if err := decode(l, &d); err != nil {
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
func (s *scheduler) planEnded(l log.Line) (func(), error) {
	var d SchedulerEnded
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Epic == d.Epic })
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].Ended, s.Runs[i].Why = l.At, d.Why }, nil
}

// planLeft takes a scheduler.left line.
func (s *scheduler) planLeft(l log.Line) (func(), error) {
	var d SchedulerLeft
	if err := decode(l, &d); err != nil {
		return nil, err
	}
	return func() { s.Runs = slices.DeleteFunc(s.Runs, func(r run) bool { return r.Epic == d.Epic }) }, nil
}
