package board

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
)

// withAnswers returns the line with the answers sent in it, taken from the cards
// for a session.sent line from before it held them. It returns any other as it is.
func (s *State) withAnswers(l log.Line) (log.Line, error) {
	if l.Action != logline.ActionSent {
		return l, nil
	}
	d, err := logline.ReadSent(l)
	if err != nil || d.Format == logline.FormatAnswers || d.Format == logline.FormatAnswersChange {
		return l, err
	}
	d.Answers, d.Mark = s.Answers(d.Session), logline.SentMarkOf(d.Change)
	if l.Data, err = json.Marshal(d); err != nil {
		return l, fmt.Errorf("cannot add the answers to line %d: %w", l.Seq, err)
	}
	return l, nil
}

// Answers returns the answers of the session that are not sent, in the order
// their cards were posted.
func (s *State) Answers(session string) []logline.SentAnswer {
	var answers []logline.SentAnswer
	for _, e := range s.answered(session) {
		answers = append(answers, logline.SentAnswer{Card: e.card.ID, Answer: e.card.Answer, Reply: sentAnswer(e.card)})
	}
	return answers
}

// answered returns the cards of the session that are answered and not sent.
func (s *State) answered(session string) []*entry {
	return slices.DeleteFunc(s.outstandingCards(session), func(e *entry) bool { return e.card.Status != "answered" })
}

// batchText is the prompt for a batch: one "<id>: <answer>" line per answer. An
// answer equal to one of the card's options is sent as that option's letter, a for
// the first; a typed answer that is one of those letters is sent in double quotes.
func batchText(answers []logline.SentAnswer) string {
	var text strings.Builder
	for _, a := range answers {
		fmt.Fprintf(&text, "%s: %s\n", a.Card, a.Reply)
	}
	return text.String()
}
