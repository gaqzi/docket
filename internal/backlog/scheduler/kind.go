package scheduler

import "docket/internal/backlog"

// NoRun is why docket starts no run of the kind of a bead, neither to build it
// nor to write its stories, as the beads around it stand.
type NoRun int

const (
	// RunOfItsKind says that docket starts beads of that kind.
	RunOfItsKind NoRun = iota + 1
	// GoesWithEpic is a story that the run of its marked epic takes.
	GoesWithEpic
	// BesideSubEpics is a story of a marked epic that has open sub-epics.
	BesideSubEpics
	// NothingOpen is an epic with no open bead under it.
	NothingOpen
	// TakenBySubEpics is an epic whose marked sub-epics take its work.
	TakenBySubEpics
	// NoMarkedSubEpic is an epic with open sub-epics, none of them marked.
	NoMarkedSubEpic
	// EpicUnmarked is a story in an epic that is not marked.
	EpicUnmarked
	// ParentNoEpic is a bead whose parent is closed or not an epic.
	ParentNoEpic
)

// Tree is how the beads of all projects stand under one another.
type Tree struct {
	children map[beadKey][]backlog.Bead
	epics    map[beadKey]backlog.Bead
}

// TreeOf returns the tree of the beads, which are all the unclosed ones.
func TreeOf(beads []Bead) Tree {
	return Tree{children: openChildren(beads), epics: epicsByKey(beads)}
}

// NoRun says why docket starts no run of the kind of b.
func (t Tree) NoRun(b Bead) NoRun {
	key, parentKey := beadKey{b.Project, b.Bead.ID}, beadKey{b.Project, b.Bead.Parent}
	own := t.children[key]
	switch {
	case canBuild(b.Bead, own) || b.Bead.HasDefineLabel() && canWriteStories(b.Bead, own):
		return RunOfItsKind
	case b.Bead.Type != backlog.TypeEpic:
		return t.storyNoRun(parentKey)
	case len(own) == 0:
		return NothingOpen
	case hasMarkedSubEpic(key, t.children, map[beadKey]bool{}):
		return TakenBySubEpics
	}
	return NoMarkedSubEpic
}

// storyNoRun is NoRun of a bead that is not an epic and has this parent.
func (t Tree) storyNoRun(parentKey beadKey) NoRun {
	parent, found := t.epics[parentKey]
	switch {
	case !found:
		return ParentNoEpic
	case !isMarked(parent):
		return EpicUnmarked
	case !oneRunTakes(parent, t.children[parentKey]):
		return BesideSubEpics
	}
	return GoesWithEpic
}
