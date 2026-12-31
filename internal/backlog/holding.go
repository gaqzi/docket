package backlog

import (
	"cmp"
	"maps"
	"slices"
)

// Entry is a bead that holds the backlog back: others wait for it and it waits
// for none, or it is in a loop of beads that wait for each other, or it is
// stuck.
type Entry struct {
	Standing

	Project string   `json:"project"`
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Behind  []Behind `json:"behind"`
}

// Behind is a bead that waits for an entry, directly or through others. Under
// is the bead it is shown below.
type Behind struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Under string `json:"under"`
}

// Holding returns what holds back the backlog of the sections, in the order the
// page lists it. looking says that a project may still get its prefix: with no
// entry and no error it then returns nil, as nothing can be said to hold the
// backlog while a project is not read, and otherwise never nil.
func Holding(sections []Section, looking bool) []Entry {
	var found []holder
	for _, section := range sections {
		w := whoWaits(section)
		for id, bead := range section.Listed {
			if bead.Status == statusClosed {
				continue
			}
			loop := w.loop(id)
			standing := w.standing(id, loop)
			if !w.listsAsEntry(bead, loop, standing) {
				continue
			}
			found = append(found, holder{priority: bead.Priority, entry: Entry{Project: section.Project,
				ID: id, Title: bead.Title, Standing: standing, Behind: w.behind(id)}})
		}
	}
	slices.SortFunc(found, func(a, b holder) int {
		return cmp.Or(cmp.Compare(len(b.entry.Behind), len(a.entry.Behind)), cmp.Compare(a.priority, b.priority),
			cmp.Compare(a.entry.ID, b.entry.ID), cmp.Compare(a.entry.Project, b.entry.Project))
	})
	failed := slices.ContainsFunc(sections, func(s Section) bool { return s.Error != "" || s.ReadyError != "" })
	if looking && len(found) == 0 && !failed {
		return nil
	}
	entries := []Entry{}
	for _, h := range found {
		entries = append(entries, h.entry)
	}
	return entries
}

// holder is an entry with the priority it is ordered by.
type holder struct {
	entry    Entry
	priority int
}

// waiting is who waits for whom among the beads of one project's bd list that
// are not closed. own holds, by bead, the blockers of its own, epic those of
// the epics above it and the epic that holds it, and waiters, by blocker, the
// beads that wait for it either way. section is that of the project, and
// notReady holds the beads of it that bd ready does not list.
type waiting struct {
	listed             map[string]Listed
	own, epic, waiters map[string][]string
	section            Section
	notReady           map[string]bool
}

func whoWaits(section Section) waiting {
	listed := section.Listed
	w := waiting{listed: listed, own: map[string][]string{}, epic: map[string][]string{}, waiters: map[string][]string{},
		section: section, notReady: notListedReady(section)}
	for id, bead := range listed {
		if bead.Status == statusClosed {
			continue
		}
		w.own[id], w.epic[id] = blockers(listed, bead), epicBlockers(listed, bead)
		on := slices.Concat(w.own[id], w.epic[id])
		slices.Sort(on)
		for _, blocker := range slices.Compact(on) {
			w.waiters[blocker] = append(w.waiters[blocker], id)
		}
	}
	w.holdStories()
	return w
}

// holdStories makes each story of a marked epic that is stuck or put aside wait
// for the epic, unless a rule of its own says what it does. That the stories go
// with the epic holds only while the epic runs or waits, also when nothing says
// so of it yet. No new loop comes of it, as a story waits for all its epic
// waits for already.
func (w waiting) holdStories() {
	for id, bead := range w.listed {
		if w.section.NoRun[id] != GoesWithEpic || w.firstStanding(id, w.loop(id)) != (Standing{}) {
			continue
		}
		switch w.standing(bead.Parent, w.loop(bead.Parent)).State {
		case stateStuck, statePutAside:
			w.epic[id] = append(w.epic[id], bead.Parent)
			w.waiters[bead.Parent] = append(w.waiters[bead.Parent], id)
		}
	}
}

// notListedReady returns the beads of the section that are neither ready nor
// await their stories, and none when bd ready failed. A marked epic or bead
// with no parent is one of them only if bd ready does not list it.
func notListedReady(section Section) map[string]bool {
	notReady := map[string]bool{}
	for _, bead := range section.Beads {
		if section.ReadyError == "" && !bead.Ready && !bead.AwaitsStories {
			notReady[bead.ID] = true
		}
	}
	return notReady
}

// waits reports whether the bead waits for any.
func (w waiting) waits(id string) bool {
	return len(w.own[id]) > 0 || len(w.epic[id]) > 0
}

// listsAsEntry reports whether the unclosed bead is an entry: others wait for
// it and it waits for none, or it is in a loop, or it is stuck. A feedback or
// ruling bead that none waits for is never one.
func (w waiting) listsAsEntry(bead Listed, loop []string, standing Standing) bool {
	waitedFor := len(w.waiters[bead.ID]) > 0
	if !waitedFor && bead.isNote() {
		return false
	}
	return waitedFor && !w.waits(bead.ID) || loop != nil || standing.State == stateStuck
}

// blockers returns the unclosed beads of the list that the bead's "blocks"
// dependencies are on.
func blockers(listed map[string]Listed, bead Listed) []string {
	var on []string
	for _, dependency := range bead.Dependencies {
		blocker, held := listed[dependency.On]
		if dependency.Type == "blocks" && held && blocker.Status != statusClosed {
			on = append(on, dependency.On)
		}
	}
	return on
}

// epicBlockers returns the blockers of every epic above the bead.
func epicBlockers(listed map[string]Listed, bead Listed) []string {
	var on []string
	for _, above := range epicsAbove(listed, bead) {
		on = append(on, blockers(listed, above)...)
	}
	return on
}

// epicsAbove returns the epics of the list above the bead, at any depth, each
// once.
func epicsAbove(listed map[string]Listed, bead Listed) []Listed {
	var epics []Listed
	passed := map[string]bool{}
	for id := bead.Parent; !passed[id]; id = listed[id].Parent {
		passed[id] = true
		if above := listed[id]; above.Type == TypeEpic {
			epics = append(epics, above)
		}
	}
	return epics
}

// after returns the beads that wait for the entry, directly or through others.
func (w waiting) after(entry string) map[string]bool {
	found := map[string]bool{}
	for next := []string{entry}; len(next) > 0; {
		last := next[len(next)-1]
		next = next[:len(next)-1]
		for _, id := range w.waiters[last] {
			if !found[id] {
				found[id] = true
				next = append(next, id)
			}
		}
	}
	return found
}

// loop returns, by id, the other beads of the loop the bead is in: those it
// waits for that wait for it too. In a loop of one they are the epics above it
// that it blocks. It is nil when the bead does not wait for itself.
func (w waiting) loop(id string) []string {
	after := w.after(id)
	if !after[id] {
		return nil
	}
	others := []string{}
	for _, other := range slices.Sorted(maps.Keys(after)) {
		if other != id && w.after(other)[id] {
			others = append(others, other)
		}
	}
	if len(others) == 0 {
		return w.epicsBlockedBy(id)
	}
	return others
}

// epicsBlockedBy returns, by id, the epics above the bead that it blocks.
func (w waiting) epicsBlockedBy(id string) []string {
	epics := []string{}
	for _, above := range epicsAbove(w.listed, w.listed[id]) {
		if slices.Contains(blockers(w.listed, above), id) {
			epics = append(epics, above.ID)
		}
	}
	slices.Sort(epics)
	return epics
}

// behind returns the rows of the beads that wait for the entry, by depth, then
// priority, then id. They are placed in rounds outward from the entry. A bead
// with blockers of its own among the entry and those behind it is placed once
// one of those was placed in an earlier round, any other once a blocker of its
// epics was. Where own blockers hang in a loop, a round places nothing by that:
// then the first bead left, by priority and id, that has a placed blocker of
// its epics goes under it.
func (w waiting) behind(entry string) []Behind {
	after := w.after(entry)
	delete(after, entry)
	left := slices.SortedFunc(maps.Keys(after), w.compare)
	// round and depth hold the placed beads: the round each was placed in,
	// and how many stand above it.
	round, depth := map[string]int{entry: 0}, map[string]int{entry: 0}
	var rows []Behind
	for n := 1; len(left) > 0; n++ {
		under := map[string]string{}
		for _, id := range left {
			on := slices.DeleteFunc(slices.Clone(w.own[id]), func(b string) bool { return b != entry && !after[b] })
			if len(on) == 0 {
				on = w.epic[id]
			}
			if above, ok := w.earliest(on, round); ok {
				under[id] = above
			}
		}
		if len(under) == 0 {
			for _, id := range left {
				if above, ok := w.earliest(w.epic[id], round); ok {
					under[id] = above
					break
				}
			}
		}
		for id, above := range under {
			round[id], depth[id] = n, depth[above]+1
			rows = append(rows, Behind{ID: id, Title: w.listed[id].Title, Under: above})
		}
		left = slices.DeleteFunc(left, func(id string) bool { return under[id] != "" })
	}
	slices.SortFunc(rows, func(a, b Behind) int {
		return cmp.Or(cmp.Compare(depth[a.ID], depth[b.ID]), w.compare(a.ID, b.ID))
	})
	return rows
}

// compare orders beads by priority, then id.
func (w waiting) compare(a, b string) int {
	return cmp.Or(cmp.Compare(w.listed[a].Priority, w.listed[b].Priority), cmp.Compare(a, b))
}

// earliest returns the placed one of the beads that was placed first, of those
// of one round the first by priority and id; ok is false when none is placed.
func (w waiting) earliest(beads []string, round map[string]int) (first string, ok bool) {
	for _, id := range beads {
		n, placed := round[id]
		if placed && (!ok || cmp.Or(cmp.Compare(n, round[first]), w.compare(id, first)) < 0) {
			first, ok = id, true
		}
	}
	return first, ok
}
