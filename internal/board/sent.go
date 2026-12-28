package board

import (
	"encoding/json"
	"fmt"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread"
)

// withAnswers returns the line with the answers sent in it, taken from the cards
// for a session.sent line from before it held them. It returns any other as it is.
func (c *current) withAnswers(l log.Line) (log.Line, error) {
	if l.Action != logline.ActionSent {
		return l, nil
	}
	d, err := logline.ReadSent(l)
	if err != nil || d.Format == logline.FormatAnswers || d.Format == logline.FormatAnswersChange {
		return l, err
	}
	d.Answers, d.Mark = c.Answers(d.Session), logline.SentMarkOf(d.Change)
	if l.Data, err = json.Marshal(d); err != nil {
		return l, fmt.Errorf("cannot add the answers to line %d: %w", l.Seq, err)
	}
	return l, nil
}

// Answers returns the answers of the session that are not sent, in the order
// their cards were posted.
func (c *current) Answers(session string) []logline.SentAnswer {
	var answers []logline.SentAnswer
	for _, e := range c.answered(session) {
		answers = append(answers, logline.SentAnswer{Card: e.card.ID, Answer: e.card.Answer, Reply: thread.Reply(e.card)})
	}
	return answers
}

// answered returns the cards of the session that are answered and not sent.
func (c *current) answered(session string) []*entry {
	return slices.DeleteFunc(c.outstandingCards(session), func(e *entry) bool { return e.card.Status != "answered" })
}
