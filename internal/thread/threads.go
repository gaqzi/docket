package thread

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Threads is the threads of every session. It changes by a line alone, told to
// its Projections, and is not safe for concurrent use.
type Threads struct {
	keptThreads
}

// New returns Threads with none.
func New() *Threads {
	return &Threads{keptThreads: newKeptThreads()}
}

// Projections returns what the Threads take of the log: the kept threads, a part
// of the file in.
func (t *Threads) Projections(in *projection.File) projection.Projection {
	k := &t.keptThreads
	return projection.Projection{In: in, Takes: map[string]projection.Plan{
		log.ActionStarted:    k.planLogStarted,
		logline.ActionPosted: k.planPosted, logline.ActionSent: k.planSent, logline.ActionWithdrawn: k.planWithdrawn,
		logline.ActionRemoved: k.planRemoved, logline.ActionSessionLeft: k.planLeft,
	}}
}

// Part returns what the Threads hold of their state file: the number of the last
// card id given, and the kept threads of each session.
func (t *Threads) Part() (last int, bySession map[string][]Kept) {
	return t.LastCard, t.threadsOf
}

// SetPart takes what was read of the state file for the Threads.
func (t *Threads) SetPart(last int, bySession map[string][]Kept) {
	t.LastCard, t.threadsOf = last, bySession
}
