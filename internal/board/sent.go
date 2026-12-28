package board

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
)

// The Mark.Format values of a session.sent line: formatAnswers says the line
// carries the answers sent, formatAnswersChange that it carries a change id too.
const (
	formatAnswers       = "answers"
	formatAnswersChange = "answers-change"
)

// Sent is the data of a session.sent line. A line of the answers or
// answers-change format has Answers; one from before these formats has none, and
// sent what the cards then held.
type Sent struct {
	logline.Mark

	Session string       `json:"session"`
	Batch   string       `json:"batch"`
	Answers []SentAnswer `json:"answers,omitempty"`
}

// SentAnswer is one answer: in the option's words, and as the session receives
// it.
type SentAnswer struct {
	Card   string `json:"card"`
	Answer string `json:"answer"`
	Reply  string `json:"reply"`
}

// SentMarkOf returns the Format and Change of the session.sent line for the
// change id, "" for a send with none.
func SentMarkOf(id string) logline.Mark {
	if id == "" {
		return logline.Mark{Format: formatAnswers}
	}
	return logline.Mark{Change: id, Format: formatAnswersChange}
}

// readSent returns the data of a session.sent line, refusing a format it does not
// know and a change format with no change. It returns the answers a line of an
// earlier format has as they are; withAnswers puts those of the cards in their
// place.
func readSent(l log.Line) (Sent, error) {
	var d Sent
	if err := logline.Read(l, &d); err != nil {
		return Sent{}, err
	}
	switch d.Format {
	case "", logline.FormatChange, formatAnswers:
	case formatAnswersChange:
		if d.Change == "" {
			return Sent{}, log.Refuse(log.Invalid, "data of %s has the format %q and no change", l.Action, d.Format)
		}
	default:
		return Sent{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, strconv.Quote(d.Format))
	}
	return d, nil
}

func readSentMark(l log.Line) (logline.Mark, error) {
	d, err := readSent(l)
	return d.Mark, err
}

// withAnswers returns the line with the answers sent in it, taken from the cards
// for a session.sent line from before it held them. It returns any other as it is.
func (s *State) withAnswers(l log.Line) (log.Line, error) {
	if l.Action != logline.ActionSent {
		return l, nil
	}
	d, err := readSent(l)
	if err != nil || d.Format == formatAnswers || d.Format == formatAnswersChange {
		return l, err
	}
	d.Answers, d.Mark = s.Answers(d.Session), SentMarkOf(d.Change)
	if l.Data, err = json.Marshal(d); err != nil {
		return l, fmt.Errorf("cannot add the answers to line %d: %w", l.Seq, err)
	}
	return l, nil
}

// Answers returns the answers of the session that are not sent, in the order
// their cards were posted.
func (s *State) Answers(session string) []SentAnswer {
	var answers []SentAnswer
	for _, e := range s.answered(session) {
		answers = append(answers, SentAnswer{Card: e.card.ID, Answer: e.card.Answer, Reply: sentAnswer(e.card)})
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
func batchText(answers []SentAnswer) string {
	var text strings.Builder
	for _, a := range answers {
		fmt.Fprintf(&text, "%s: %s\n", a.Card, a.Reply)
	}
	return text.String()
}
