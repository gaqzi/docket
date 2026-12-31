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

// Candidates returns the beads a run can be started of, in the order of beads,
// each with ForStories saying what for. A bead that awaits its stories is taken
// to have them written, and for nothing else, and any other bead is taken to be
// built when it is ready, an epic only with an open child. No epic with an open
// epic under it is taken. That a story with a parent is neither ready nor awaits
// its stories is the backlog's rule. beads are all those of a round, as an epic's
// children are looked for among them.
func Candidates(beads []Bead) []Bead {
	children := openChildren(beads)
	var candidates []Bead
	for _, b := range beads {
		own := children[beadKey{b.Project, b.Bead.ID}]
		switch {
		case b.Bead.AwaitsStories:
			if canWriteStories(b.Bead, own) {
				b.ForStories = true
				candidates = append(candidates, b)
			}
		case b.Bead.Ready && canBuild(b.Bead, own):
			candidates = append(candidates, b)
		}
	}
	return candidates
}

// canBuild reports whether the scheduler builds beads of the kind of b, with
// these open children, whether or not bd ready lists it: an epic with an open
// child and no epic among them, or a bead of another type with no parent.
func canBuild(b backlog.Bead, children []backlog.Bead) bool {
	if b.Type != backlog.TypeEpic {
		return b.Parent == ""
	}
	return len(children) > 0 && oneRunTakes(b, children)
}

// canWriteStories is canBuild for the run that writes the stories of b: an epic
// or a bead with no parent, unless an open epic is under it.
func canWriteStories(b backlog.Bead, children []backlog.Bead) bool {
	return (b.Type == backlog.TypeEpic || b.Parent == "") && oneRunTakes(b, children)
}

// oneRunTakes reports whether the bead with these open children is the work of
// one run. An epic with an open epic under it is a feature, which the runs of
// its sub-epics take.
func oneRunTakes(b backlog.Bead, children []backlog.Bead) bool {
	isEpic := func(child backlog.Bead) bool { return child.Type == backlog.TypeEpic }
	return b.Type != backlog.TypeEpic || !slices.ContainsFunc(children, isEpic)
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

// tally counts, of the beads with either mark, those that take no slot, each
// under the first reason that fits, so that the counts and Next agree, and names
// the first of the beads whose start was refused, in the order of beads. refused
// holds why each start was, and worked is that of Next. A bead of loading, whose
// run holds a slot while it loads, is not counted as one that starts next.
func (rs *Runs) tally(beads []Bead, unreadable []string, refused map[beadKey]string, loading map[beadKey]bool, worked func(project, bead string) bool) *Tally {
	t := &Tally{Unreadable: append([]string{}, unreadable...)}
	tree := TreeOf(beads)
	for _, b := range beads {
		// Also of a bead bd ready does not list, so that its story run counts.
		b.ForStories = b.Bead.HasDefineLabel()
		key := beadKey{b.Project, b.Bead.ID}
		noRun := tree.NoRun(b)
		// A story of an unmarked epic is not built, though it is marked and idle.
		if noRun == backlog.EpicUnmarked && isMarkedAndIdle(b, worked) {
			t.InUnmarkedEpic++
		}
		why, isRefused := refused[key]
		counted := 0
		if noRun == backlog.RunOfItsKind && isMarked(b.Bead) {
			counted = 1
		}
		if counted == 0 && isMarked(b.Bead) && !rs.hasUnfinishedRunOf(b.Bead.ID) {
			t.countNeverStartable(b, noRun, worked)
		}
		switch {
		case rs.hasUnfinishedRunOf(b.Bead.ID):
		case b.Bead.Status == "in_progress" || worked(b.Project, b.Bead.ID):
			t.WorkedOn += counted
		case rs.startedBefore(b):
			t.StartedBefore += counted
		case isOnHold(b.Bead.Status):
			t.OnHold += counted
		case !b.Bead.Ready && !b.Bead.AwaitsStories:
			t.Waiting += counted
		case isRefused:
			if t.Refused == nil {
				t.Refused = &Refusal{ID: b.Bead.ID, Why: why}
			}
		case loading[key]:
		default:
			t.Startable += counted
		}
	}
	return t
}

// countNeverStartable counts b, a marked bead that no run is started of, if
// noRun is one of the three cases that are counted: an epic in progress or
// worked on as that, another bead under its case when it is open and not worked
// on, and an epic that is put aside as on hold.
func (t *Tally) countNeverStartable(b Bead, noRun backlog.NoRun, worked func(project, bead string) bool) {
	count := t.neverStartCount(b, noRun)
	isEpic := b.Bead.Type == backlog.TypeEpic
	switch {
	case count == nil:
	case isEpic && (b.Bead.Status == "in_progress" || worked(b.Project, b.Bead.ID)):
		t.WorkedOn++
	case isIdle(b, worked):
		*count++
	case isEpic && isOnHold(b.Bead.Status):
		t.OnHold++
	}
}

// neverStartCount returns the count of the case of b, a marked bead, nil when it
// is not counted. A story is one only when marked ready.
func (t *Tally) neverStartCount(b Bead, noRun backlog.NoRun) *int {
	switch {
	case noRun == backlog.BesideSubEpics && b.Bead.HasReadyLabel():
		return &t.StoryBesideSubEpic
	case noRun == backlog.NothingOpen:
		return &t.EmptyEpic
	case noRun == backlog.NoMarkedSubEpic:
		return &t.NoMarkedSubEpic
	}
	return nil
}

// isMarkedAndIdle reports whether b is marked ready and idle.
func isMarkedAndIdle(b Bead, worked func(project, bead string) bool) bool {
	return b.Bead.HasReadyLabel() && isIdle(b, worked)
}

// isIdle reports whether b is open and not worked on.
func isIdle(b Bead, worked func(project, bead string) bool) bool {
	return b.Bead.Status == "open" && !worked(b.Project, b.Bead.ID)
}

// isMarked reports whether b has either mark, to be built or to have its stories
// written.
func isMarked(b backlog.Bead) bool {
	return b.HasReadyLabel() || b.HasDefineLabel()
}

// hasMarkedSubEpic reports whether an open epic under the epic, at any depth,
// is marked. seen holds the epics looked under, so that epics under each other
// end the look.
func hasMarkedSubEpic(epic beadKey, children map[beadKey][]backlog.Bead, seen map[beadKey]bool) bool {
	seen[epic] = true
	return slices.ContainsFunc(children[epic], func(child backlog.Bead) bool {
		key := beadKey{epic.project, child.ID}
		return child.Type == backlog.TypeEpic && !seen[key] && (isMarked(child) || hasMarkedSubEpic(key, children, seen))
	})
}

// epicsByKey returns the beads that are epics.
func epicsByKey(beads []Bead) map[beadKey]backlog.Bead {
	epics := map[beadKey]backlog.Bead{}
	for _, b := range beads {
		if b.Bead.Type == backlog.TypeEpic {
			epics[beadKey{b.Project, b.Bead.ID}] = b.Bead
		}
	}
	return epics
}

// isOnHold reports whether a bead of the status is put aside.
func isOnHold(status string) bool {
	switch status {
	case "blocked", "deferred", "hooked":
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
