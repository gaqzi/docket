package board

// projections is what the state files hold of what board keeps itself; a thing
// with a package of its own keeps that there. Each here is a type of its own
// whose methods see no other, so that it changes by a line alone; but the sessions
// and the landings are parts of one file with the kept threads, which thread
// holds, and ask each other what New hands them.
// Every field of the others is exported, as encoding/json leaves out any other in
// silence; what the parts of that file keep is copied to and from a sessionsFile.
type projections struct {
	sessions
	landings

	scheduler scheduler
}

func newProjections() projections {
	return projections{
		sessions: newSessions(),
		landings: newLandings(),
	}
}
