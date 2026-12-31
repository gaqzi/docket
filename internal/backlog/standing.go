package backlog

import (
	"slices"
	"strings"
)

// The states a bead's standing names that more than one rule gives.
const (
	statePutAside = "put aside"
	stateStuck    = "stuck"
	stateWaiting  = "waiting"
)

// The reasons that are not said while what they rest on is unknown: that a bead
// was left takes knowing its units, and that no session can be started takes
// the workspace listed.
const (
	reasonEndedUnfinished = "its run ended unfinished"
	reasonStartedBefore   = "was started before"
	reasonNoSessions      = "sessions cannot be started in its project"
)

// awaitingUseLabel marks a bead that has landed and waits for the owner to try
// it.
const awaitingUseLabel = "awaiting-use"

// Standing is a bead's state with its reason, both blank when there is none to
// say.
type Standing struct {
	State  string `json:"state,omitzero"`
	Reason string `json:"reason,omitzero"`
}

// firstStanding returns the standing of the bead by the rules that come before
// any waiting: what the bead itself says, what docket knows of the work on it,
// and a loop it is in. It is none when none of them fits.
func (w waiting) firstStanding(id string, loop []string) Standing {
	bead := w.listed[id]
	_, worked := w.section.Units[id]
	switch {
	case bead.Status == "deferred":
		return Standing{State: statePutAside, Reason: "deferred"}
	case slices.Contains(bead.Labels, awaitingUseLabel) && bead.Type != TypeEpic:
		return Standing{State: stateStuck, Reason: "awaits your use"}
	case w.endedUnfinished(id):
		return Standing{State: stateStuck, Reason: reasonEndedUnfinished}
	case w.awaitsAnswer(id):
		return Standing{State: stateStuck, Reason: "waits for your answer"}
	case w.section.Runs[id].Flagged:
		return Standing{State: stateStuck, Reason: "its run is idle"}
	case bead.Status == "in_progress" || w.section.Going[id] || worked:
		return Standing{State: "running", Reason: "in progress"}
	case loop != nil:
		return Standing{State: stateStuck, Reason: "in a loop with " + strings.Join(loop, ", ")}
	}
	return Standing{}
}

// endedUnfinished reports whether the run of the bead ended and nobody has
// taken it up: no other running session works on it, and the run's own, if it
// runs, has not gone on from the failure. A run that wrote the stories of a bead
// now marked to be built says nothing of it. One also marked for its stories is
// not marked to be built, as it is started for them only.
func (w waiting) endedUnfinished(id string) bool {
	run := w.section.Runs[id]
	unit := w.section.Units[id]
	own := slices.Contains(run.Sessions, unit.Session)
	takenOver := unit.Running && (!own || !unit.Failed && !run.ForStories)
	labels := w.listed[id].Labels
	past := run.ForStories && slices.Contains(labels, readyLabel) && !slices.Contains(labels, defineLabel)
	return run.Ended && !takenOver && !past
}

// awaitsAnswer reports whether the going run of the bead waits for the owner:
// its unit is blocked on them, or its last session asks in its tab, or sits idle
// with a thread.
func (w waiting) awaitsAnswer(id string) bool {
	run, held := w.section.Runs[id]
	if !held || run.Ended {
		return false
	}
	var said Said
	if len(run.Sessions) > 0 {
		said = w.section.Said[run.Sessions[len(run.Sessions)-1]]
	}
	return said.Waiting || said.Idle && said.OpenThread || !run.ForStories && w.section.Units[id].AwaitsOwner
}

// standing returns the standing of the bead: that of the first rule that fits
// it, and none when no rule does, or when what that rule says cannot be told
// yet. loop holds the other beads of the loop it is in.
func (w waiting) standing(id string, loop []string) Standing {
	standing := w.ruled(id, loop)
	if w.untold(standing.Reason) {
		return Standing{}
	}
	return standing
}

// untold reports whether what the reason rests on is not known yet.
func (w waiting) untold(reason string) bool {
	switch reason {
	case reasonEndedUnfinished, reasonStartedBefore:
		return w.section.UnitsUnread
	case reasonNoSessions:
		return w.section.StartsUnlisted
	}
	return false
}

// ruled is the standing of the first rule that fits the bead.
func (w waiting) ruled(id string, loop []string) Standing {
	bead := w.listed[id]
	first := w.firstStanding(id, loop)
	switch {
	case first != (Standing{}):
		return first
	// A waiting bead: nothing is said of it yet.
	case w.waits(id):
		return Standing{}
	case w.section.NoRun[id] == GoesWithEpic:
		return Standing{State: stateWaiting, Reason: "goes with epic " + bead.Parent}
	case bead.Status == "blocked" || bead.Status == "hooked":
		return Standing{State: stateStuck, Reason: "blocked by hand"}
	case w.section.NoRun[id] == NothingOpen:
		return w.emptyEpic(id)
	case w.section.NoRun[id] == TakenBySubEpics:
		return Standing{State: stateWaiting, Reason: "for its sub-epics"}
	case !bead.marked() && len(w.waiters[id]) == 0:
		return Standing{}
	case !bead.marked():
		return Standing{State: stateStuck, Reason: "nothing marks it ready"}
	}
	return w.markedStanding(id)
}

// neverStarted holds the reason of each case in which docket never starts a
// marked bead as the tree stands, or as it does not see it.
var neverStarted = map[NoRun]string{
	NeverSeen:       "docket never starts it",
	NoMarkedSubEpic: "no marked sub-epic",
	EpicUnmarked:    "its epic is not marked ready",
	BesideSubEpics:  "a story beside sub-epics",
	ParentNoEpic:    "its parent is closed or not an epic",
}

// markedStanding returns the standing of a marked bead that no earlier rule
// fits.
func (w waiting) markedStanding(id string) Standing {
	if reason := neverStarted[w.section.NoRun[id]]; reason != "" {
		return Standing{State: stateStuck, Reason: reason}
	}
	return w.startStanding(id)
}

// startStanding returns the standing of a marked bead of a kind docket starts,
// of which no run is going: what keeps it from starting, or that it waits for a
// slot.
func (w waiting) startStanding(id string) Standing {
	why, refused := w.section.Refused[id]
	switch {
	case w.section.StartAs == "":
		return Standing{State: stateStuck, Reason: reasonNoSessions}
	case w.section.StartedBefore[id]:
		return Standing{State: stateStuck, Reason: reasonStartedBefore}
	case w.notReady[id]:
		return Standing{State: stateWaiting, Reason: "bd does not call it ready"}
	case refused:
		return Standing{State: stateStuck, Reason: "could not be started: " + why}
	case w.section.SchedulerOff:
		return Standing{State: stateWaiting, Reason: "the scheduler is off"}
	// bd ready failed, so whether it is ready cannot be told.
	case w.section.ReadyError != "":
		return Standing{}
	}
	return Standing{State: stateWaiting, Reason: "for a slot"}
}

// emptyEpic returns the standing of an epic with no open bead under it.
func (w waiting) emptyEpic(id string) Standing {
	for _, bead := range w.listed {
		if bead.Parent == id && bead.Status == "deferred" && !bead.isNote() {
			return Standing{State: stateStuck, Reason: "everything in it is put aside"}
		}
	}
	return Standing{State: stateStuck, Reason: "needs stories or closing"}
}

// marked reports whether a label marks the bead ready to build or to have its
// stories written.
func (l Listed) marked() bool {
	return slices.Contains(l.Labels, readyLabel) || slices.Contains(l.Labels, defineLabel)
}
