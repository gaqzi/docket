package thread

import (
	"encoding/json/v2"
	"fmt"
	"slices"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
)

// FillIn returns the line with the answers sent in it, taken from the threads
// for a session.sent line from before it held them. It returns any other as it is.
func (c *current) FillIn(l log.Line) (log.Line, error) {
	if l.Action != logline.ActionSent {
		return l, nil
	}
	d, err := logline.ReadSent(l)
	if err != nil || d.Format == logline.FormatAnswers || d.Format == logline.FormatAnswersChange {
		return l, err
	}
	d.Answers, d.Mark = c.Answers(d.Session), logline.SentMarkOf(d.Change)
	if l.Data, err = json.Marshal(d, logjson.Writing); err != nil {
		return l, fmt.Errorf("cannot add the answers to line %d: %w", l.Seq, err)
	}
	return l, nil
}

// Answers returns the answers of the session that are not sent, in the order
// their threads were posted.
func (c *current) Answers(session string) []logline.SentAnswer {
	var answers []logline.SentAnswer
	for _, e := range c.answered(session) {
		answers = append(answers, logline.SentAnswer{Thread: e.view.ID, Answer: e.view.Answer, Reply: Reply(e.view)})
	}
	return answers
}

// answered returns the threads of the session that are answered and not sent.
func (c *current) answered(session string) []*entry {
	return slices.DeleteFunc(c.outstandingEntries(session), func(e *entry) bool { return e.view.Status != "answered" })
}
