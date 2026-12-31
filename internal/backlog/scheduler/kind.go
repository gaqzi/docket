package scheduler

import "docket/internal/backlog"

// Tree is how the beads of all projects stand under one another.
type Tree struct {
	children map[beadKey][]backlog.Bead
	epics    map[beadKey]backlog.Bead
}

// TreeOf returns the tree of the beads, which are all the unclosed ones.
func TreeOf(beads []Bead) Tree {
	return Tree{children: openChildren(beads), epics: epicsByKey(beads)}
}

// FillNoRuns sets NoRun on each section, for the backlog to read.
func FillNoRuns(sections []backlog.Section) {
	for i, section := range sections {
		beads := make([]Bead, len(section.Beads))
		for j, b := range section.Beads {
			beads[j] = Bead{Project: section.Project, Bead: b}
		}
		tree := TreeOf(beads)
		sections[i].NoRun = make(map[string]backlog.NoRun, len(beads))
		for _, b := range beads {
			sections[i].NoRun[b.Bead.ID] = tree.NoRun(b)
		}
		// The tree holds them, though they are no work under an epic.
		for _, note := range backlog.NotesWithParent(section.Listed) {
			sections[i].NoRun[note.ID] = tree.NoRun(Bead{Project: section.Project, Bead: note})
		}
	}
}

// NoRun says why docket starts no run of the kind of b.
func (t Tree) NoRun(b Bead) backlog.NoRun {
	key, parentKey := beadKey{b.Project, b.Bead.ID}, beadKey{b.Project, b.Bead.Parent}
	own := t.children[key]
	switch {
	case canBuild(b.Bead, own) || b.Bead.HasDefineLabel() && canWriteStories(b.Bead, own):
		return backlog.RunOfItsKind
	case b.Bead.Type != backlog.TypeEpic:
		return t.storyNoRun(parentKey)
	case len(own) == 0:
		return backlog.NothingOpen
	case hasMarkedSubEpic(key, t.children, map[beadKey]bool{}):
		return backlog.TakenBySubEpics
	}
	return backlog.NoMarkedSubEpic
}

// storyNoRun is NoRun of a bead that is not an epic and has this parent.
func (t Tree) storyNoRun(parentKey beadKey) backlog.NoRun {
	parent, found := t.epics[parentKey]
	switch {
	case !found:
		return backlog.ParentNoEpic
	case !isMarked(parent):
		return backlog.EpicUnmarked
	case !oneRunTakes(parent, t.children[parentKey]):
		return backlog.BesideSubEpics
	}
	return backlog.GoesWithEpic
}
