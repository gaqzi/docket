package backlog

import (
	"slices"
	"strings"
)

// The states a bead's standing names.
const stateStuck = "stuck"

// awaitingUseLabel marks a bead that has landed and waits for the owner to try
// it.
const awaitingUseLabel = "awaiting-use"

// Standing is a bead's state with its reason, both blank when there is none to
// say.
type Standing struct {
	State  string `json:"state,omitzero"`
	Reason string `json:"reason,omitzero"`
}

// standing returns the standing of the bead: that of the first rule that fits
// it, and none when no rule does. loop holds the other beads of the loop it is
// in.
func (w waiting) standing(id string, loop []string) Standing {
	bead := w.listed[id]
	switch {
	case bead.Status == "deferred":
		return Standing{State: "put aside", Reason: "deferred"}
	case slices.Contains(bead.Labels, awaitingUseLabel) && bead.Type != TypeEpic:
		return Standing{State: stateStuck, Reason: "awaits your use"}
	case bead.Status == "in_progress":
		return Standing{State: "running", Reason: "in progress"}
	case loop != nil:
		return Standing{State: stateStuck, Reason: "in a loop with " + strings.Join(loop, ", ")}
	// A waiting bead: nothing is said of it yet.
	case w.waits(id):
		return Standing{}
	case bead.Status == "blocked" || bead.Status == "hooked":
		return Standing{State: stateStuck, Reason: "blocked by hand"}
	case bead.marked() || bead.Type == TypeEpic || len(w.waiters[id]) == 0:
		return Standing{}
	}
	return Standing{State: stateStuck, Reason: "nothing marks it ready"}
}

// marked reports whether a label marks the bead ready to build or to have its
// stories written.
func (l Listed) marked() bool {
	return slices.Contains(l.Labels, readyLabel) || slices.Contains(l.Labels, defineLabel)
}
