package scheduler

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"docket/internal/backlog"
)

// Bead is a bead and the directory of its project.
type Bead struct {
	Project string
	Bead    backlog.Bead
	// ForStories says that the run of the bead writes its stories, and does not
	// build it. Candidates and the look for open tabs set it.
	ForStories bool
}

// MaxRuns is how many runs the scheduler has unfinished at once on a machine
// with the CPUs: half of them, rounded down, and at least one.
func MaxRuns(cpus int) int {
	return max(cpus/2, 1)
}

// ReadSlots returns the number of slots raw holds, raw being a JSON value or ""
// for none. When raw is not a whole number from 0 to cores, violation says what
// is taken, and it is "" otherwise.
func ReadSlots(raw string, cores int) (slots int, violation string) {
	slots, err := strconv.Atoi(raw)
	if err != nil || slots < 0 || slots > cores {
		return 0, fmt.Sprintf("a whole number from 0 to %d", cores)
	}
	return slots, ""
}

// Sort sorts beads by priority, then bead id: the order runs are started in.
func Sort(beads []Bead) {
	slices.SortFunc(beads, func(a, b Bead) int {
		return cmp.Or(cmp.Compare(a.Bead.Priority, b.Bead.Priority), cmp.Compare(a.Bead.ID, b.Bead.ID))
	})
}

// typeEpic is the type of a bead that is an epic.
const typeEpic = "epic"

// Candidates returns the beads a run can be started of, in the order of beads,
// each with ForStories saying what for. A bead that awaits its stories is taken
// to have them written, and for nothing else: an epic with no open child that is
// an epic, whatever its parent, or another bead that has no parent. Any other
// bead is taken to be built when it is ready and is such a bead, an epic only
// with an open child. beads are all those of a round, as an epic's children are
// looked for among them.
func Candidates(beads []Bead) []Bead {
	children := openChildren(beads)
	var candidates []Bead
	for _, b := range beads {
		own := children[beadKey{b.Project, b.Bead.ID}]
		switch {
		case b.Bead.AwaitsStories:
			if oneRunTakes(b.Bead, own) {
				b.ForStories = true
				candidates = append(candidates, b)
			}
		case b.Bead.Ready && canBuild(b.Bead, own):
			candidates = append(candidates, b)
		}
	}
	return candidates
}

// canBuild reports whether a run can build the ready bead with these open
// children: an epic with none has nothing to build.
func canBuild(b backlog.Bead, children []backlog.Bead) bool {
	return oneRunTakes(b, children) && (b.Type != typeEpic || len(children) > 0)
}

// oneRunTakes reports whether the bead with these open children is the work of
// one run. An epic with an open epic under it is a feature, which the runs of
// its sub-epics take, and another bead with a parent is taken by its parent's.
func oneRunTakes(b backlog.Bead, children []backlog.Bead) bool {
	if b.Type != typeEpic {
		return b.Parent == ""
	}
	isEpic := func(child backlog.Bead) bool { return child.Type == typeEpic }
	return !slices.ContainsFunc(children, isEpic)
}

// beadKey names a bead among those of all projects.
type beadKey struct{ project, id string }

// openChildren returns the open beads that have a parent, by that parent.
func openChildren(beads []Bead) map[beadKey][]backlog.Bead {
	children := map[beadKey][]backlog.Bead{}
	for _, b := range beads {
		if b.Bead.Parent != "" && isOpen(b.Bead.Status) {
			parent := beadKey{b.Project, b.Bead.Parent}
			children[parent] = append(children[parent], b.Bead)
		}
	}
	return children
}

// isOpen reports whether dispatch counts a bead of the status as open.
func isOpen(status string) bool {
	switch status {
	case "open", "in_progress", "blocked", "hooked":
		return true
	}
	return false
}

// Next returns the first candidate the scheduler may still start, of which it has
// no unfinished run and worked does not report, and the candidates after it.
// There is none while the unfinished runs take every one of the slots. worked
// reports whether a unit that has not landed works on the bead of the project.
func (rs *Runs) Next(candidates []Bead, slots int, worked func(project, bead string) bool) (next Bead, later []Bead, ok bool) {
	if !rs.hasFreeSlot(slots) {
		return Bead{}, nil, false
	}
	return rs.firstToStart(candidates, worked)
}

// hasFreeSlot reports whether the unfinished runs take fewer than the slots.
func (rs *Runs) hasFreeSlot(slots int) bool {
	return len(rs.Unfinished()) < slots
}

// Upcoming returns the bead Next returns once one of the slots is free, also
// while the unfinished runs take them all. There is none with no slots, as none
// comes free.
func (rs *Runs) Upcoming(candidates []Bead, slots int, worked func(project, bead string) bool) (Bead, bool) {
	if slots < 1 {
		return Bead{}, false
	}
	upcoming, _, ok := rs.firstToStart(candidates, worked)
	return upcoming, ok
}

// firstToStart is Next, whatever the unfinished runs take.
func (rs *Runs) firstToStart(candidates []Bead, worked func(project, bead string) bool) (first Bead, later []Bead, ok bool) {
	for i, c := range candidates {
		if !rs.startedBefore(c) && !rs.hasUnfinishedRunOf(c.Bead.ID) && !worked(c.Project, c.Bead.ID) {
			return c, candidates[i+1:], true
		}
	}
	return Bead{}, nil, false
}
