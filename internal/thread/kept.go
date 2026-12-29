package thread

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// keptThreads is what docket keeps of the threads of each session, those of older
// log files too. A field kept over a restart also goes into sessions_file.go in
// things.
type keptThreads struct {
	// LastID is the number of the last thread id given.
	LastID int
	// threadsOf holds the threads of each session on the board, in the order they
	// were posted.
	threadsOf map[string][]Kept
}

// Kept is what is kept of a thread until its session leaves: a later ask can
// follow it.
type Kept struct {
	ID, Question string
	// Settled is "sent" or "withdrawn", "" for a thread that is neither.
	Settled string
	// Answer is in the option's words, and Reply as the session was sent it; both
	// are "" for a thread not sent.
	Answer, Reply string
}

func newKeptThreads() keptThreads { return keptThreads{threadsOf: map[string][]Kept{}} }

// settle keeps that the session's thread is sent or withdrawn. It may have none.
func (k *keptThreads) settle(session string, settled Kept) {
	threads := k.threadsOf[session]
	for i, t := range threads {
		if t.ID == settled.ID {
			settled.Question = t.Question
			threads[i] = settled
		}
	}
}

// settled returns the session's thread that is sent or withdrawn, nil for any other.
func (k *keptThreads) settled(session, id string) *Kept {
	threads := k.threadsOf[session]
	i := slices.IndexFunc(threads, func(t Kept) bool { return t.ID == id && t.Settled != "" })
	if i < 0 {
		return nil
	}
	return &threads[i]
}

// planPosted takes an asks.posted line.
func (k *keptThreads) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, a := range d.Asks {
			k.threadsOf[l.Session] = append(k.threadsOf[l.Session], Kept{ID: a.ID, Question: a.Question})
		}
		k.LastID += len(d.Asks)
	}, nil
}

// planSent takes a session.sent line.
func (k *keptThreads) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, a := range d.Answers {
			k.settle(d.Session, Kept{ID: a.Thread, Settled: "sent", Answer: a.Answer, Reply: a.Reply})
		}
	}, nil
}

// planWithdrawn takes a cards.withdrawn line.
func (k *keptThreads) planWithdrawn(l log.Line) (func(), error) {
	var d logline.Withdrawn
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		for _, id := range d.Threads {
			k.settle(l.Session, Kept{ID: id, Settled: "withdrawn"})
		}
	}, nil
}

// planRemoved takes a session.removed line. It withdraws the threads named that are
// neither sent nor withdrawn, every such thread of the session when none is named.
func (k *keptThreads) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		threads := k.threadsOf[d.Session]
		for i, t := range threads {
			if t.Settled == "" && RemoveCovers(d, t.ID) {
				threads[i].Settled = "withdrawn"
			}
		}
	}, nil
}

// RemoveCovers reports whether the remove is of the thread: one that names none
// is of each thread of its session.
func RemoveCovers(d logline.Removed, id string) bool {
	return d.Threads == nil || slices.Contains(d.Threads, id)
}

// planLeft takes a session.left line.
func (k *keptThreads) planLeft(l log.Line) (func(), error) {
	return func() { delete(k.threadsOf, l.Session) }, nil
}
