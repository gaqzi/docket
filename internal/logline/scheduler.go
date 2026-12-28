package logline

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
