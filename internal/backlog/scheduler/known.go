// What the standing of a bead takes of the scheduler, as plain values.

package scheduler

import (
	"maps"
	"slices"
	"sync"

	"docket/internal/backlog"
	"docket/internal/logline"
)

// Known is a copy of what the Runs hold that the standing of a bead depends on.
// It does not change with them.
type Known struct {
	kept kept
	// flagged holds each bead whose run is flagged as idle after its nudge.
	flagged map[string]bool
}

// Known returns a copy of what the standing of a bead depends on.
func (rs *Runs) Known() Known {
	return Known{kept: kept{On: rs.kept.On, Started: slices.Clone(rs.kept.Started), Stories: slices.Clone(rs.kept.Stories),
		Runs: slices.Clone(rs.kept.Runs)}}
}

// Known is Runs.Known with the flags of the runs, as ShownRuns gives them. The
// caller is in a look, which gave it held.
func (rd *Round) Known(held Held) Known {
	known := held.Runs.Known()
	known.flagged = map[string]bool{}
	for _, r := range rd.ShownRuns(held) {
		// The other flag is that of an ended run.
		if r.Flag != nil && r.Flag.Kind == flagIdle {
			known.flagged[r.Bead] = true
		}
	}
	return known
}

// Fill sets on each section what the backlog is to know of its beads.
func (k Known) Fill(sections []backlog.Section, tries Tries) {
	for i, section := range sections {
		beads := make([]Bead, len(section.Beads))
		for j, b := range section.Beads {
			beads[j] = Bead{Project: section.Project, Bead: b}
		}
		tree := TreeOf(beads)
		sections[i].NoRun = make(map[string]backlog.NoRun, len(beads))
		sections[i].Going, sections[i].StartedBefore = map[string]bool{}, map[string]bool{}
		sections[i].SchedulerOff = !k.kept.On
		sections[i].Refused = map[string]string{}
		sections[i].Runs = k.runs(section.Project)
		// The tree holds them, though they are no work under an epic.
		for _, note := range backlog.NotesWithParent(section.Listed) {
			sections[i].NoRun[note.ID] = tree.NoRun(Bead{Project: section.Project, Bead: note})
		}
		for _, b := range beads {
			key := beadKey{section.Project, b.Bead.ID}
			why, refused := tries.refused[key]
			if refused {
				sections[i].Refused[b.Bead.ID] = why
			}
			sections[i].NoRun[b.Bead.ID] = tree.NoRun(b)
			// A run that loads again after a try that failed is not going.
			if k.going(section.Project, b.Bead.ID) || tries.loading[key] && !refused {
				sections[i].Going[b.Bead.ID] = true
			}
			// As the tally takes it, a bead marked for its stories is next
			// started for them.
			b.ForStories = b.Bead.HasDefineLabel()
			if k.kept.startedBefore(b) {
				sections[i].StartedBefore[b.Bead.ID] = true
			}
		}
	}
}

// runs returns, by bead, each run of the project that is not over, and each that
// ended before its unit landed. A run whose unit failed has ended, also before a
// pass has written that down.
func (k Known) runs(project string) map[string]backlog.Run {
	runs := map[string]backlog.Run{}
	for _, r := range k.kept.Runs {
		ended := (!r.Ended.IsZero() || r.Status.State == "failed") && !r.landed()
		if r.Project == project && (ended || !r.over()) {
			runs[r.Bead] = backlog.Run{Ended: ended, ForStories: r.For == logline.ForStories, Sessions: slices.Clone(r.Sessions),
				Flagged: k.flagged[r.Bead]}
		}
	}
	return runs
}

// going reports whether a run of the bead is held that is not over.
func (k Known) going(project, bead string) bool {
	return slices.ContainsFunc(k.kept.Runs, func(r run) bool { return r.Project == project && r.Bead == bead && !r.over() })
}

// Tries is a copy of what a Round's tries to start runs have come to.
type Tries struct {
	refused map[beadKey]string
	loading map[beadKey]bool
}

// triesKept is what the tries of a Round have come to. It has a lock of its own,
// as the backlog reads it without a look.
type triesKept struct {
	mu sync.Mutex
	// refused holds why the last try to start each bead was refused.
	refused map[beadKey]string
	// loading holds each bead whose run loads.
	loading map[beadKey]bool
}

// Tries returns what the tries to start runs have come to. It is safe for
// concurrent use and takes no look.
func (rd *Round) Tries() Tries {
	rd.tries.mu.Lock()
	defer rd.tries.mu.Unlock()
	return Tries{refused: maps.Clone(rd.tries.refused), loading: maps.Clone(rd.tries.loading)}
}

// keepLoads keeps which beads the runs that load are of. The caller is in a
// look.
func (rd *Round) keepLoads() {
	loading := rd.loadingBeads()
	rd.tries.mu.Lock()
	defer rd.tries.mu.Unlock()
	rd.tries.loading = loading
}

// keepRefusal keeps why the start of the bead was refused, unless the scheduler
// has been switched off. It takes a look.
func (rd *Round) keepRefusal(bead beadKey, why string) {
	rd.Look(func(held Held) {
		if !held.Runs.On() {
			return
		}
		rd.tries.mu.Lock()
		defer rd.tries.mu.Unlock()
		if rd.tries.refused == nil {
			rd.tries.refused = map[beadKey]string{}
		}
		rd.tries.refused[bead] = why
	})
}

// forgetRefusals drops why any start was refused.
func (rd *Round) forgetRefusals() {
	rd.tries.mu.Lock()
	defer rd.tries.mu.Unlock()
	rd.tries.refused = nil
}

// dropRefusal forgets why a start of the bead was refused.
func (rd *Round) dropRefusal(bead beadKey) {
	rd.tries.mu.Lock()
	defer rd.tries.mu.Unlock()
	delete(rd.tries.refused, bead)
}
