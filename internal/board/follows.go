package board

import (
	"docket/internal/logline"
	"docket/internal/thread"
)

// FinalQuote is asked before a session's ask that follows the card is logged.
// It returns the quote the line holds, nil for a card that is neither sent nor
// withdrawn, whose quote changes with it. It returns a *log.RefusalError of
// kind NotFound for an unknown card, and of kind Conflict for another session's.
func (c *current) FinalQuote(session, card string) (*logline.Quote, error) {
	if t := c.settled(session, card); t != nil {
		return &logline.Quote{Question: t.Question, Answer: t.Answer}, nil
	}
	e, err := c.ownCard(session, card)
	if err != nil || e.outstanding() {
		return nil, err
	}
	return quoteOf(e), nil
}

// followedCards returns, for each ask, the card whose current state its card
// quotes: nil when it follows none or its line holds the quote.
func (c *current) followedCards(session string, asks []logline.Ask) ([]*entry, error) {
	followed := make([]*entry, len(asks))
	for i, a := range asks {
		if a.Follows == "" || a.Quoted != nil {
			continue
		}
		e, err := c.ownCard(session, a.Follows)
		if err != nil {
			return nil, err
		}
		followed[i] = e
	}
	return followed, nil
}

// quoteOf is the quote of the card as it now stands.
func quoteOf(e *entry) *logline.Quote {
	q := &logline.Quote{Question: e.card.Question}
	// A withdrawn card keeps the pick made before it was withdrawn.
	if e.card.Status == "answered" || e.card.Status == "sent" {
		q.Answer = e.card.Answer
	}
	return q
}

// quote is a copy of what the card quotes, nil when it follows none.
func (e *entry) quote() *thread.CardQuote {
	switch {
	case e.follows != nil:
		return &thread.CardQuote{Card: e.follows.card.ID, Quote: *quoteOf(e.follows)}
	case e.card.Follows != nil:
		q := *e.card.Follows
		return &q
	}
	return nil
}

// changedAfter reports whether a line after seq changed the card or the card it
// quotes.
func (e *entry) changedAfter(seq int) bool {
	return e.changed > seq || e.follows != nil && e.follows.changed > seq
}
