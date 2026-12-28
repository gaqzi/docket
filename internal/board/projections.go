package board

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread"
)

// projections is what the state files hold of what board keeps itself; a thing
// with a package of its own keeps that there. Each here is a type of its own
// whose methods see no other, so that it changes by a line alone; but the sessions,
// the landings and the kept threads are parts of one file, and the first two ask
// each other what New hands them.
// Every field of the others is exported, as encoding/json leaves out any other in
// silence; what those three keep is copied to and from a sessionsFile.
type projections struct {
	sessions
	landings
	keptThreads

	answers   answers
	scheduler scheduler
}

func newProjections() projections {
	return projections{
		sessions:    newSessions(),
		landings:    newLandings(),
		keptThreads: newKeptThreads(),
		answers:     answers{MessagesChanged: map[string]int{}},
	}
}

// answers are the answers and the messages no session has picked up.
type answers struct {
	// Last is the number of the last batch id given.
	Last int
	// Waiting are the batches, oldest first.
	Waiting []batch
	// MessagesChanged holds the seq of the last line of the current log file that
	// added, claimed or dropped a message of each session.
	MessagesChanged map[string]int
}

// batch is what a claim gives out. Kind and Change, the change id it was sent
// with, are set for a message only.
type batch struct {
	ID, Session, Text string
	Kind, Change      string
}

func (a *answers) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "b", func(d log.Started) string { return d.Batch })
	if err != nil {
		return nil, err
	}
	return func() { a.Last = last }, nil
}

func (a *answers) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		a.Waiting = append(a.Waiting, batch{ID: d.Batch, Session: d.Session, Text: thread.TextOf(d.Answers)})
		a.Last++
	}, nil
}

func (a *answers) planClaimed(l log.Line) (func(), error) {
	var d logline.Claimed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(a.Waiting, func(b batch) bool { return b.ID == d.Batch })
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown batch %s", d.Batch)
	}
	return func() {
		if claimed := a.Waiting[i]; claimed.Kind == logline.MessageKind {
			a.MessagesChanged[claimed.Session] = l.Seq
		}
		a.Waiting = slices.Delete(a.Waiting, i, i+1)
	}, nil
}
