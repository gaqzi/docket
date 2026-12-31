package backlog

// NoRun is why docket starts no run of the kind of a bead, neither to build it
// nor to write its stories, as the beads around it stand. The scheduler says it
// of each bead.
type NoRun int

const (
	// NeverSeen is a bead the scheduler does not see. It is the zero value.
	NeverSeen NoRun = 0
)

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

// byEpic reports whether it is what the epic of a story decides.
func (n NoRun) byEpic() bool {
	return n == GoesWithEpic || n == BesideSubEpics || n == EpicUnmarked
}
