package thread

import (
	"docket/internal/logline"
)

// FinalQuote is asked before a session's ask that follows the thread is logged.
// It returns the quote the line holds, nil for a thread that is neither sent nor
// withdrawn, whose quote changes with it. It returns a *log.RefusalError of
// kind NotFound for an unknown thread, and of kind Conflict for another session's.
func (c *current) FinalQuote(session, id string) (*logline.Quote, error) {
	if t := c.settled(session, id); t != nil {
		return &logline.Quote{Question: t.Question, Answer: t.Answer}, nil
	}
	e, err := c.ownEntry(session, id)
	if err != nil || e.outstanding() {
		return nil, err
	}
	return quoteOf(e), nil
}

// followedEntries returns, for each ask, the thread whose current state the ask's
// own thread quotes: nil when it follows none or its line holds the quote.
func (c *current) followedEntries(session string, asks []logline.Ask) ([]*entry, error) {
	followed := make([]*entry, len(asks))
	for i, a := range asks {
		if a.Follows == "" || a.Quoted != nil {
			continue
		}
		e, err := c.ownEntry(session, a.Follows)
		if err != nil {
			return nil, err
		}
		followed[i] = e
	}
	return followed, nil
}

// quoteOf is the quote of the thread as it now stands.
func quoteOf(e *entry) *logline.Quote {
	q := &logline.Quote{Question: e.view.Question}
	// A withdrawn thread keeps the pick made before it was withdrawn.
	if e.view.Status == "answered" || e.view.Status == "sent" {
		q.Answer = e.view.Answer
	}
	return q
}

// quote is a copy of what the thread quotes, nil when it follows none.
func (e *entry) quote() *Quote {
	switch {
	case e.follows != nil:
		return &Quote{Thread: e.follows.view.ID, Quote: *quoteOf(e.follows)}
	case e.view.Follows != nil:
		q := *e.view.Follows
		return &q
	}
	return nil
}

// changedAfter reports whether a line after seq changed the thread or the thread it
// quotes.
func (e *entry) changedAfter(seq int) bool {
	return e.changed > seq || e.follows != nil && e.follows.changed > seq
}
