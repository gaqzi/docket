package logline

// The actions of the scheduler.
const (
	// ActionSchedulerSwitched is the owner turning the scheduler on or off.
	ActionSchedulerSwitched = "scheduler.switched"
	// ActionSchedulerSlots is the owner setting the number of slots.
	ActionSchedulerSlots = "scheduler.slots"
	// ActionSchedulerStarted is the scheduler having opened a tab for a bead,
	// which starts its run.
	ActionSchedulerStarted = "scheduler.started"
	// ActionSchedulerDefined is docket having found that the stories a run was to
	// write are written, which finishes the run.
	ActionSchedulerDefined = "scheduler.defined"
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

// SchedulerSwitched is the data of a scheduler.switched line.
type SchedulerSwitched struct {
	Mark

	On bool `json:"on"`
}

// SchedulerSlots is the data of a scheduler.slots line.
type SchedulerSlots struct {
	Mark

	Slots int `json:"slots"`
}

// ForStories is the For of a scheduler.started line whose run writes the stories
// of its bead.
const ForStories = "stories"

// SchedulerStarted is the data of a scheduler.started line: the bead and its
// title, the directory of its project, the run's tab and its tab label
// and the session that has reported in from it, "" when none has, and what the
// run is for: ForStories, or "" to build the bead.
type SchedulerStarted struct {
	Bead     string `json:"epic"`
	Title    string `json:"title"`
	Project  string `json:"project"`
	TabLabel string `json:"token"`
	Tab      string `json:"window"`
	Session  string `json:"session,omitempty"`
	For      string `json:"for,omitempty"`
}

// SchedulerDefined is the data of a scheduler.defined line: the bead of the run.
type SchedulerDefined struct {
	Bead string `json:"epic"`
}

// SchedulerEnded is the data of a scheduler.ended line: the bead of the run and
// why it ended.
type SchedulerEnded struct {
	Bead string `json:"epic"`
	Why  string `json:"why"`
}

// SchedulerLeft is the data of a scheduler.left line.
type SchedulerLeft struct {
	Bead string `json:"epic"`
}

// SchedulerPasted is the data of a scheduler.pasted line: the bead of the run,
// the block the text was pasted into and the text.
type SchedulerPasted struct {
	Bead  string `json:"epic"`
	Block string `json:"block"`
	Text  string `json:"text"`
}

// SchedulerNudged is the data of a scheduler.nudged line: the bead of the run
// and the tab label of its last tab.
type SchedulerNudged struct {
	Bead     string `json:"epic"`
	TabLabel string `json:"token"`
}
