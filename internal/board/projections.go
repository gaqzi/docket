package board

// projections is what the state files hold of what board keeps itself, which is
// only the landings; a thing with a package of its own keeps its part there. The
// landings are a part of one file with the sessions (in session) and the kept
// threads (in thread): the three ask each other what New hands them, and what
// they keep is copied to and from a sessionsFile.
type projections struct {
	landings
}

func newProjections() projections {
	return projections{landings: newLandings()}
}
