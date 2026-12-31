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
// any waiting: what the bead itself says, and a loop it is in. It is none when
// none of them fits.
func (w waiting) firstStanding(id string, loop []string) Standing {
	bead := w.listed[id]
	switch {
	case bead.Status == "deferred":
		return Standing{State: statePutAside, Reason: "deferred"}
	case slices.Contains(bead.Labels, awaitingUseLabel) && bead.Type != TypeEpic:
		return Standing{State: stateStuck, Reason: "awaits your use"}
	case bead.Status == "in_progress":
		return Standing{State: "running", Reason: "in progress"}
	case loop != nil:
		return Standing{State: stateStuck, Reason: "in a loop with " + strings.Join(loop, ", ")}
	}
	return Standing{}
}

// standing returns the standing of the bead: that of the first rule that fits
// it, and none when no rule does. loop holds the other beads of the loop it is
// in.
func (w waiting) standing(id string, loop []string) Standing {
	bead := w.listed[id]
	first := w.firstStanding(id, loop)
	switch {
	case first != (Standing{}):
		return first
	// A waiting bead: nothing is said of it yet.
	case w.waits(id):
		return Standing{}
	case w.noRun[id] == GoesWithEpic:
		return Standing{State: stateWaiting, Reason: "goes with epic " + bead.Parent}
	case bead.Status == "blocked" || bead.Status == "hooked":
		return Standing{State: stateStuck, Reason: "blocked by hand"}
	case w.noRun[id] == NothingOpen:
		return w.emptyEpic(id)
	case w.noRun[id] == TakenBySubEpics:
		return Standing{State: stateWaiting, Reason: "for its sub-epics"}
	case !bead.marked() && len(w.waiters[id]) == 0:
		return Standing{}
	case !bead.marked():
		return Standing{State: stateStuck, Reason: "nothing marks it ready"}
	}
	return w.markedStanding(id)
}

// neverStarted holds the reason of each case in which docket never starts a
// marked bead as the tree stands.
var neverStarted = map[NoRun]string{
	NoMarkedSubEpic: "no marked sub-epic",
	EpicUnmarked:    "its epic is not marked ready",
	BesideSubEpics:  "a story beside sub-epics",
	ParentNoEpic:    "its parent is closed or not an epic",
}

// markedStanding returns the standing of a marked bead that no earlier rule
// fits.
func (w waiting) markedStanding(id string) Standing {
	if reason := neverStarted[w.noRun[id]]; reason != "" {
		return Standing{State: stateStuck, Reason: reason}
	}
	if w.notReady[id] {
		return Standing{State: stateWaiting, Reason: "bd does not call it ready"}
	}
	return Standing{}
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
