// What keeps the free slots empty, as a round found it.

package scheduler

import "errors"

// Holdup is what the last round found to keep the free slots empty: either the
// Tally, or, when the round stopped early, why in Failed.
type Holdup struct {
	*Tally

	Failed string `json:"failed,omitempty"`
}

// Tally counts the beads that take no slot, by why, and names the projects
// whose beads could not be read and the first start that was refused.
type Tally struct {
	Waiting        int `json:"waiting"`
	StartedBefore  int `json:"startedBefore"`
	WorkedOn       int `json:"workedOn"`
	OnHold         int `json:"onHold"`
	InUnmarkedEpic int `json:"inUnmarkedEpic"`
	// The marked open beads that can never start, by why.
	NoMarkedSubEpic    int      `json:"noMarkedSubEpic"`
	StoryBesideSubEpic int      `json:"storyBesideSubEpics"`
	EmptyEpic          int      `json:"emptyEpic"`
	Startable          int      `json:"startable"`
	Unreadable         []string `json:"unreadable"`
	Refused            *Refusal `json:"refused,omitempty"`
}

// Refusal is a start that was refused: of which bead, and why.
type Refusal struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}

// keepHoldup remembers the holdup for ShownHoldup, and nothing once the
// scheduler is off. It takes a look.
func (rd *Round) keepHoldup(holdup *Holdup) {
	rd.Look(func(held Held) {
		rd.holdup = nil
		if held.Runs.On() {
			rd.holdup = holdup
		}
	})
}

// loadingBeads returns the beads the runs that load are of. The caller is in a
// look or the scheduler's loop.
func (rd *Round) loadingBeads() map[beadKey]bool {
	loading := map[beadKey]bool{}
	for _, b := range rd.loading {
		loading[beadKey{b.Project, b.Bead.ID}] = true
	}
	return loading
}

// ForgetHoldup drops what the last round found to keep the free slots empty,
// and why any start was refused. The caller is in a look, and calls it at a
// switch off.
func (rd *Round) ForgetHoldup() {
	rd.holdup = nil
	rd.forgetRefusals()
}

// holdupOf is the Holdup of a round that read the beads, with incomplete as
// Beads gave it: nil while a prefix is looked up, as the counts would lack that
// project. It takes a look.
func (rd *Round) holdupOf(beads []Bead, unreadable []string, refused map[beadKey]string, incomplete error) (holdup *Holdup) {
	if errors.Is(incomplete, ErrLookingUp) {
		return nil
	}
	if incomplete != nil {
		return &Holdup{Failed: incomplete.Error()}
	}
	loading := rd.loadingBeads()
	rd.Look(func(held Held) {
		holdup = &Holdup{Tally: held.Runs.tally(beads, unreadable, refused, loading, held.Taken)}
	})
	return holdup
}

// ShownTaken is how many slots the unfinished runs and those that load take, as
// the board shows it. The caller is in a look, which gave it held.
func (rd *Round) ShownTaken(held Held) int {
	taken := len(held.Runs.Unfinished())
	// A run is logged before its load is dropped.
	for _, b := range rd.loading {
		if !held.Runs.hasUnfinishedRunOf(b.Bead.ID) {
			taken++
		}
	}
	return taken
}

// ShownHoldup is what keeps the free slots empty, as the board shows it, nil
// for nothing to show. The caller is in a look, which gave it held.
func (rd *Round) ShownHoldup(Held) *Holdup {
	return rd.holdup
}
