package thread

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Threads is the threads of every session: those of the current log file and what
// is kept of each. It changes by a line alone, told to its Projections, and is
// not safe for concurrent use.
type Threads struct {
	current
	keptThreads
}

// New returns Threads with none. onBoard reports whether the session is on the
// board.
func New(onBoard func(session string) bool) *Threads {
	t := &Threads{current: newCurrent(), keptThreads: newKeptThreads()}
	// All that the threads of the current log file ask of sessions.json.
	t.onBoard, t.settledEarlier, t.given = onBoard, t.keptThreads.settled, t.Given
	return t
}

// Projections returns what the Threads take of the log: the threads of the
// current log file, in no state file, and the kept threads, a part of the file
// in.
func (t *Threads) Projections(in *projection.File) (ofLogFile, kept projection.Projection) {
	c, k := &t.current, &t.keptThreads
	ofLogFile = projection.Projection{Holds: &c.currentCards, Takes: map[string]projection.Plan{
		log.ActionOpened:     c.planOpened,
		logline.ActionPosted: c.planPosted, logline.ActionAnswered: c.planAnswered, logline.ActionParked: c.planParked, logline.ActionUndone: c.planUndone,
		logline.ActionSent: c.planSent, logline.ActionWithdrawn: c.planWithdrawn, logline.ActionRemoved: c.planCardsRemoved,
	}, Open: func() bool { return !c.IsEmpty() }}
	kept = projection.Projection{In: in, Takes: map[string]projection.Plan{
		log.ActionStarted:    k.planLogStarted,
		logline.ActionPosted: k.planPosted, logline.ActionSent: k.planSent, logline.ActionWithdrawn: k.planWithdrawn,
		logline.ActionRemoved: k.planRemoved, logline.ActionSessionLeft: k.planLeft,
	}}
	return ofLogFile, kept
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
