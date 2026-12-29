package scheduler

import (
	"cmp"
	"slices"

	"docket/internal/backlog"
)

// Bead is a bead and the directory of its project.
type Bead struct {
	Project string
	Bead    backlog.Bead
}

// MaxRuns is how many runs the scheduler has unfinished at once on a machine
// with the CPUs: half of them, rounded down, and at least one.
func MaxRuns(cpus int) int {
	return max(cpus/2, 1)
}

// Sort sorts beads by priority, then bead id: the order runs are started in.
func Sort(beads []Bead) {
	slices.SortFunc(beads, func(a, b Bead) int {
		return cmp.Or(cmp.Compare(a.Bead.Priority, b.Bead.Priority), cmp.Compare(a.Bead.ID, b.Bead.ID))
	})
}

// Candidates returns the ready beads that have no parent.
func Candidates(beads []Bead) []Bead {
	var candidates []Bead
	for _, b := range beads {
		if b.Bead.Ready && b.Bead.Parent == "" {
			candidates = append(candidates, b)
		}
	}
	return candidates
}

// Next returns the first candidate the scheduler has never started and worked
// does not report, and the candidates after it. There is none while the
// unfinished runs take every one of the slots. worked reports whether a unit
// that has not landed works on the bead of the project.
func (rs *Runs) Next(candidates []Bead, slots int, worked func(project, bead string) bool) (next Bead, later []Bead, ok bool) {
	if len(rs.Unfinished()) >= slots {
		return Bead{}, nil, false
	}
	return rs.firstToStart(candidates, worked)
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
		if !rs.Scheduled(c.Bead.ID) && !worked(c.Project, c.Bead.ID) {
			return c, candidates[i+1:], true
		}
	}
	return Bead{}, nil, false
}
