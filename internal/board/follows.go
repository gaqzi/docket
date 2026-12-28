package board

// Quote is what a follow-up shows of the card it follows: its question, and its
// answer in the option's words, "" unless that card is answered or sent.
type Quote struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// CardQuote is a Quote as a card carries it: with the id of the card it quotes.
type CardQuote struct {
	Quote

	Card string `json:"card"`
}

// FinalQuote is asked before a session's ask that follows the card is logged.
// It returns the quote the line holds, nil for a card that is neither sent nor
// withdrawn, whose quote changes with it. It returns a *log.RefusalError of
// kind NotFound for an unknown card, and of kind Conflict for another session's.
func (s *State) FinalQuote(session, card string) (*Quote, error) {
	if c := s.settled(session, card); c != nil {
		return &Quote{Question: c.Question, Answer: c.Answer}, nil
	}
	e, err := s.ownCard(session, card)
	if err != nil || e.outstanding() {
		return nil, err
	}
	return quoteOf(e), nil
}

// followedCards returns, for each ask, the card whose current state its card
// quotes: nil when it follows none or its line holds the quote.
func (s *State) followedCards(session string, asks []Ask) ([]*entry, error) {
	followed := make([]*entry, len(asks))
	for i, a := range asks {
		if a.Follows == "" || a.Quoted != nil {
			continue
		}
		e, err := s.ownCard(session, a.Follows)
		if err != nil {
			return nil, err
		}
		followed[i] = e
	}
	return followed, nil
}

// quoteOf is the quote of the card as it now stands.
func quoteOf(e *entry) *Quote {
	q := &Quote{Question: e.card.Question}
	// A withdrawn card keeps the pick made before it was withdrawn.
	if e.card.Status == "answered" || e.card.Status == "sent" {
		q.Answer = e.card.Answer
	}
	return q
}

// loggedQuote is the quote the ask's line holds, nil when it holds none.
func loggedQuote(a Ask) *CardQuote {
	if a.Quoted == nil {
		return nil
	}
	return &CardQuote{Card: a.Follows, Quote: *a.Quoted}
}

// quote is a copy of what the card quotes, nil when it follows none.
func (e *entry) quote() *CardQuote {
	switch {
	case e.follows != nil:
		return &CardQuote{Card: e.follows.card.ID, Quote: *quoteOf(e.follows)}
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
