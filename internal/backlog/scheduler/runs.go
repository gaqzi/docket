// Package scheduler keeps the slots filled with ready beads, each run writing a
// bead's stories or building it: on or off, the number of slots the owner set,
// the runs, which bead is next, what keeps a free slot empty, when a run is over
// or stalled, when it is nudged or flagged, what is typed or said to its session,
// what it hands the backlog of each bead for its standing, and a round: the
// order of its steps, with Rex and bd handed in. Reading the beads is not of it.
// Deciding a standing is not of it. Opening the tab of a run is not of it, and
// neither is telling whether a session is idle, or whether something else holds
// back a nudge.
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

// Run is a run of the scheduler as the page shows it. TabLabel is that of its
// last tab, and StartedAt is in UTC, to the second.
type Run struct {
	Bead      string    `json:"epic"`
	Title     string    `json:"title"`
	Project   string    `json:"project"`
	TabLabel  string    `json:"token"`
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

// Runs is the runs of the scheduler, whether it is on and the number of slots
// the owner set. It changes by a line alone, told to its Projection and its
// Marks, and is not safe for concurrent use.
type Runs struct {
	kept kept
	// marks holds what the lines of Marks said, which are all in the current log
	// file. No state file holds it.
	marks marks
	// linkedFrom and idleSince are what New was handed.
	linkedFrom func(tabLabel string) string
	idleSince  func(session string) time.Time
}

// New returns a scheduler that is off and has started nothing. linkedFrom
// returns the session that last reported in from the tab of a tab label, and
// idleSince since when the session has been idle with nothing on its way to it,
// zero when it is not.
func New(linkedFrom func(tabLabel string) string, idleSince func(session string) time.Time) *Runs {
	return &Runs{marks: newMarks(), linkedFrom: linkedFrom, idleSince: idleSince}
}

// Projection returns what the Runs take of the log, and their state file.
func (rs *Runs) Projection() projection.Projection {
	// Its first format is 2, as projection.Set.Load does not use one of format 1
	// as it stands. Format 3 added Slots and format 4 Stories, so a file of an
	// earlier one is read with none.
	return projection.Projection{Name: "scheduler", Format: 5, Holds: &rs.kept, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionStatus: rs.kept.planStatus,
		logline.ActionStarted: rs.kept.planSuccessor, logline.ActionLinked: rs.kept.planLinked,
		logline.ActionSchedulerSwitched: rs.kept.planSwitched, logline.ActionSchedulerStarted: rs.kept.planStarted,
		logline.ActionSchedulerEnded: rs.kept.planEnded, logline.ActionSchedulerLeft: rs.kept.planLeft,
		logline.ActionSchedulerPasted: rs.kept.planPasted, logline.ActionSchedulerNudged: rs.kept.planNudged,
		logline.ActionPosted: rs.kept.planPosted, logline.ActionSchedulerSlots: rs.kept.planSlots,
		logline.ActionSchedulerDefined: rs.kept.planDefined,
	}, Added: true, Whole: rs.kept.whole}
}

// kept is what the state file of the scheduler holds, under the names of its
// fields. Each is exported, as encoding/json leaves out any other in silence.
type kept struct {
	// On is what the last scheduler.switched line says.
	On bool
	// Slots is what the last scheduler.slots line says, nil before any.
	Slots *int `json:",omitempty"`
	// Started holds each bead whose build was ever started, and Stories each whose
	// stories were.
	Started []string
	Stories []string `json:",omitempty"`
	// TakenOut holds each story run that another run of its bead took out of Runs.
	// Its tabs and sessions still grow by those of successors, and it stays when
	// the run that took it out leaves.
	TakenOut []run `json:",omitempty"`
	// Runs holds the runs not yet taken out, in the order they started.
	Runs []run
}

// run is one bead the scheduler started.
type run struct {
	Bead           string `json:"Epic"`
	Title, Project string
	StartedAt      time.Time
	// For is logline.ForStories for a run that writes the bead's stories, and ""
	// for one that builds it.
	For string `json:",omitempty"`
	// Tabs are the run's first tab and those of its successors.
	Tabs     []runTab
	Sessions []string
	// Status is what the last status line of the run's unit says.
	Status runStatus
	// Finished says that a status line after the start gave the run's unit the
	// standing done or landed, or, of a story run, that a scheduler.defined line
	// said the stories are written.
	Finished bool
	// ThreadSinceDone says that a thread was posted since the unit was done, Pasted
	// and Block hold the text pasted and not submitted and the block it is in,
	// Nudged says when docket nudged the run and Resumed when it resumed it,
	// which no line sets yet, and Ended and Why say when and why the run ended.
	ThreadSinceDone bool `json:"CardSinceDone"`
	Pasted, Block   string
	Nudged          time.Time
	Resumed         time.Time
	Ended           time.Time
	Why             string
}

// knownFor reports whether a run can be for what value says: to write the
// stories of its bead, or, with "", to build it.
func knownFor(value string) bool { return value == "" || value == logline.ForStories }

// whole fails unless each run, held or taken out, is for something known and has
// a bead, a project and a tab, each of its tabs has a tab label and a place in
// Rex, and its bead is among those started for what the run is for. A run taken
// out is also to be one that writes stories.
func (s *kept) whole() error {
	broken := func(r run) bool {
		started := s.Started
		if r.For == logline.ForStories {
			started = s.Stories
		}
		return !knownFor(r.For) || r.Bead == "" || r.Project == "" || len(r.Tabs) == 0 || !slices.Contains(started, r.Bead) ||
			slices.ContainsFunc(r.Tabs, func(t runTab) bool { return t.TabLabel == "" || t.Tab == "" })
	}
	if slices.ContainsFunc(s.Runs, broken) ||
		slices.ContainsFunc(s.TakenOut, func(r run) bool { return r.For != logline.ForStories || broken(r) }) {
		return errors.New("holds a run that is not whole")
	}
	return nil
}

// runTab is one tab of a run: its tab label, and as Tab the id Rex gave it.
type runTab struct {
	TabLabel string `json:"Token"`
	Tab      string `json:"Window"`
}

type runStatus struct {
	Standing, State, Why string
}

// landed reports whether the last status of the run's unit is landed.
func (r run) landed() bool { return r.Status.Standing == "landed" }

// over reports whether the run has landed or ended, or has written its stories.
func (r run) over() bool {
	return r.landed() || !r.Ended.IsZero() || r.For == logline.ForStories && r.Finished
}

// unfinished reports whether the run has neither finished nor ended.
func (r run) unfinished() bool { return !r.Finished && r.Ended.IsZero() }

// UnfinishedRun is what tells whether a run that has neither finished nor ended
// is to end.
type UnfinishedRun struct {
	Bead string
	// Tab is the id Rex gave the run's last tab.
	Tab string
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

// Slots returns how many runs the scheduler may have unfinished at once: the
// number the owner last set, or cores when that is lower, and unset while the
// owner has set none.
func (rs *Runs) Slots(unset, cores int) int {
	if rs.kept.Slots == nil {
		return unset
	}
	return min(*rs.kept.Slots, cores)
}

// Scheduled reports whether the scheduler has ever started the build of the
// bead.
func (rs *Runs) Scheduled(bead string) bool {
	return slices.Contains(rs.kept.Started, bead)
}

// startedBefore reports whether the run that would be started of b is not to
// be: each bead is started once to have its stories written and once to be
// built, and never for its stories once its build has been.
func (rs *Runs) startedBefore(b Bead) bool {
	return rs.kept.startedBefore(b)
}

// startedBefore is Runs.startedBefore.
func (s *kept) startedBefore(b Bead) bool {
	return slices.Contains(s.Started, b.Bead.ID) || b.ForStories && slices.Contains(s.Stories, b.Bead.ID)
}

// ScheduledFor returns the bead of the run the scheduler holds that the tab of
// tabLabel is of, as its first tab or one of a successor, "" for any other tab.
func (rs *Runs) ScheduledFor(tabLabel string) string {
	if r := rs.kept.runOfTabLabel(tabLabel); r != nil {
		return r.Bead
	}
	return ""
}

// HasUnfinished reports whether a run has not ended and has had no status line
// with the standing done or landed for its unit since it started, and, of a story
// run, no scheduler.defined line.
func (rs *Runs) HasUnfinished() bool {
	return slices.ContainsFunc(rs.kept.Runs, run.unfinished)
}

// hasUnfinishedRunOf reports whether the run held of the bead is unfinished.
func (rs *Runs) hasUnfinishedRunOf(bead string) bool {
	return slices.ContainsFunc(rs.kept.Runs, func(r run) bool { return r.Bead == bead && r.unfinished() })
}

// Unfinished returns the runs that HasUnfinished counts, in the order they
// started.
func (rs *Runs) Unfinished() []UnfinishedRun {
	var runs []UnfinishedRun
	for _, r := range rs.kept.Runs {
		if r.unfinished() {
			runs = append(runs, UnfinishedRun{Bead: r.Bead, Tab: r.lastTab().Tab,
				Failed: r.Status.State == "failed", Why: r.Status.Why})
		}
	}
	return runs
}

// writingStories returns the bead of each unfinished run that writes stories.
func (rs *Runs) writingStories() []beadKey {
	var keys []beadKey
	for _, r := range rs.kept.Runs {
		if r.For == logline.ForStories && r.unfinished() {
			keys = append(keys, beadKey{r.Project, r.Bead})
		}
	}
	return keys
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

// shown is the run as the page shows it.
func (r run) shown() Run {
	shown := Run{Bead: r.Bead, Title: r.Title, Project: r.Project, TabLabel: r.lastTab().TabLabel,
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
	case r.For == logline.ForStories && r.Finished:
		return "stories written"
	case r.For == logline.ForStories:
		return "writing stories"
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

// UnderWay reports whether the session is of a run that is not over.
func (rs *Runs) UnderWay(session string) bool {
	return slices.ContainsFunc(rs.kept.Runs, func(r run) bool { return !r.over() && slices.Contains(r.Sessions, session) })
}

// runOfTabLabel returns the run held one of whose tabs has the tab label, nil
// when there is none.
func (s *kept) runOfTabLabel(tabLabel string) *run {
	if i := slices.IndexFunc(s.Runs, hasTab(tabLabel)); i >= 0 {
		return &s.Runs[i]
	}
	return nil
}

// hasTab reports of a run whether one of its tabs has the tab label.
func hasTab(tabLabel string) func(run) bool {
	return func(r run) bool {
		return slices.ContainsFunc(r.Tabs, func(t runTab) bool { return t.TabLabel == tabLabel })
	}
}

// heldOrTakenOut returns the first run that is reports, of those held and then of
// those taken out, nil when there is none.
func (s *kept) heldOrTakenOut(is func(run) bool) *run {
	for _, runs := range [][]run{s.Runs, s.TakenOut} {
		if i := slices.IndexFunc(runs, is); i >= 0 {
			return &runs[i]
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
			lines = append(lines, log.Entry{Session: Session, Action: logline.ActionSchedulerLeft, Data: logline.SchedulerLeft{Bead: r.Bead}})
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

// planSlots takes a scheduler.slots line.
func (s *kept) planSlots(l log.Line) (func(), error) {
	var d logline.SchedulerSlots
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.Slots = &d.Slots }, nil
}

// planStarted takes a scheduler.started line, which takes any earlier run of its
// bead out of the runs.
func (s *kept) planStarted(l log.Line) (func(), error) {
	var d logline.SchedulerStarted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Bead == "" || d.Project == "" || d.TabLabel == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs an epic, a project and a token", l.Action)
	}
	if !knownFor(d.For) {
		return nil, log.Refuse(log.Invalid, "data of %s has for %q, want %q or none", l.Action, d.For, logline.ForStories)
	}
	started := run{Bead: d.Bead, Title: d.Title, Project: d.Project, StartedAt: l.At, For: d.For,
		Tabs: []runTab{{d.TabLabel, d.Tab}}}
	if d.Session != "" {
		started.Sessions = []string{d.Session}
	}
	return func() {
		beads := &s.Started
		if d.For == logline.ForStories {
			beads = &s.Stories
		}
		if !slices.Contains(*beads, d.Bead) {
			*beads = append(*beads, d.Bead)
		}
		// At most one run of a bead is held, so that a line that names a run by its
		// bead means one run.
		if i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Bead == d.Bead }); i >= 0 {
			if s.Runs[i].For == logline.ForStories {
				s.TakenOut = append(s.TakenOut, s.Runs[i])
			}
			s.Runs = slices.Delete(s.Runs, i, i+1)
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
	r := s.heldOrTakenOut(hasTab(d.TabLabel))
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
	r := s.heldOrTakenOut(func(r run) bool { return slices.Contains(r.Sessions, l.Session) })
	if r == nil || s.heldOrTakenOut(hasTab(d.TabLabel)) != nil {
		return nil, nil
	}
	return func() {
		r.Tabs = append(r.Tabs, runTab{d.TabLabel, d.Tab})
		// A text pasted into the tab before is not to be submitted in this one.
		r.Pasted, r.Block = "", ""
	}, nil
}

// planStatus takes a status line, which can finish the run that builds its unit.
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
	// A run that writes stories has no work record, so no unit is its own.
	i := slices.IndexFunc(s.Runs, func(r run) bool {
		return r.For != logline.ForStories && r.Project == text("project") && r.Bead == text("unit")
	})
	if i < 0 {
		return nil, nil
	}
	status := runStatus{Standing: text("standing"), State: text("state"), Why: text("why")}
	return func() {
		s.Runs[i].Status = status
		s.Runs[i].Finished = s.Runs[i].Finished || status.Standing == "done" || status.Standing == "landed"
		if status.Standing == "done" {
			s.Runs[i].ThreadSinceDone = false
		}
	}, nil
}

// planPosted takes an asks.posted line, which under the session of a run whose
// unit is done shows that the run has reached the docket since.
func (s *kept) planPosted(l log.Line) (func(), error) {
	i := slices.IndexFunc(s.Runs, func(r run) bool {
		return r.Status.Standing == "done" && !r.ThreadSinceDone && slices.Contains(r.Sessions, l.Session)
	})
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].ThreadSinceDone = true }, nil
}

// planPasted takes a scheduler.pasted line.
func (s *kept) planPasted(l log.Line) (func(), error) {
	var d logline.SchedulerPasted
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Bead == "" || d.Block == "" || d.Text == "" {
		return nil, log.Refuse(log.Invalid, "data of %s needs an epic, a block and a text", l.Action)
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Bead == d.Bead })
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
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Bead == d.Bead })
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
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Bead == d.Bead })
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].Ended, s.Runs[i].Why = l.At, d.Why }, nil
}

// planDefined takes a scheduler.defined line, which finishes the run of its
// bead.
func (s *kept) planDefined(l log.Line) (func(), error) {
	var d logline.SchedulerDefined
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(s.Runs, func(r run) bool { return r.Bead == d.Bead })
	if i < 0 {
		return nil, nil
	}
	return func() { s.Runs[i].Finished = true }, nil
}

// planLeft takes a scheduler.left line.
func (s *kept) planLeft(l log.Line) (func(), error) {
	var d logline.SchedulerLeft
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() { s.Runs = slices.DeleteFunc(s.Runs, func(r run) bool { return r.Bead == d.Bead }) }, nil
}
