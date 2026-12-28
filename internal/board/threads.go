package board

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// keptThreads is what docket keeps of the threads of each session, those of older
// log files too. A field kept over a restart also goes into sessions_file.go.
type keptThreads struct {
	// LastCard is the number of the last card id given.
	LastCard int
	// threadsOf holds the threads of each session on the board, in the order they
	// were posted.
	threadsOf map[string][]keptThread
}

// keptThread is what is kept of a card until its session leaves: a later ask can
// follow it.
type keptThread struct {
	ID, Question string
	// Settled is "sent" or "withdrawn", "" for a card that is neither.
	Settled string
	// Answer is in the option's words, and Reply as the session was sent it; both
	// are "" for a card not sent.
	Answer, Reply string
}

func newKeptThreads() keptThreads { return keptThreads{threadsOf: map[string][]keptThread{}} }

// settle keeps that the session's card is sent or withdrawn. It may have none.
func (k *keptThreads) settle(session string, settled keptThread) {
	threads := k.threadsOf[session]
	for i, t := range threads {
		if t.ID == settled.ID {
			settled.Question = t.Question
			threads[i] = settled
		}
	}
}

// settled returns the session's card that is sent or withdrawn, nil for any other.
func (k *keptThreads) settled(session, id string) *keptThread {
	threads := k.threadsOf[session]
	i := slices.IndexFunc(threads, func(t keptThread) bool { return t.ID == id && t.Settled != "" })
	if i < 0 {
		return nil
	}
	return &threads[i]
}

// settled returns the session's card settled in an earlier log file, nil for any
// other. One of the current file is not looked for: after a start sessions.json may
// hold it settled by a line not told here yet.
func (c *current) settled(session, id string) *keptThread {
	if c.cards[id] != nil {
		return nil
	}
	return c.settledEarlier(session, id)
}

// planPosted takes an asks.posted line.
func (k *keptThreads) planPosted(l log.Line) (func(), error) {
	d, err := logline.ReadPosted(l)
	if err != nil {
		return nil, err
	}
	return func() {
		for _, a := range d.Asks {
			k.threadsOf[l.Session] = append(k.threadsOf[l.Session], keptThread{ID: a.ID, Question: a.Question})
		}
		k.LastCard += len(d.Asks)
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
			k.settle(d.Session, keptThread{ID: a.Card, Settled: "sent", Answer: a.Answer, Reply: a.Reply})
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
		for _, id := range d.Cards {
			k.settle(l.Session, keptThread{ID: id, Settled: "withdrawn"})
		}
	}, nil
}

// planRemoved takes a session.removed line. It withdraws the cards named that are
// neither sent nor withdrawn, every such card of the session when none is named.
func (k *keptThreads) planRemoved(l log.Line) (func(), error) {
	var d logline.Removed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return func() {
		threads := k.threadsOf[d.Session]
		for i, t := range threads {
			if t.Settled == "" && names(d, t.ID) {
				threads[i].Settled = "withdrawn"
			}
		}
	}, nil
}

// names reports whether the remove is of the card: one that names none is of each
// card of its session.
func names(d logline.Removed, card string) bool {
	return d.Cards == nil || slices.Contains(d.Cards, card)
}

// planLeft takes a session.left line.
func (k *keptThreads) planLeft(l log.Line) (func(), error) {
	return func() { delete(k.threadsOf, l.Session) }, nil
}
