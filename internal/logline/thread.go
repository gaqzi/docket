// Package logline is every kind of line there is, but the two a log file
// starts with, which are in log. What belongs here is each kind, what a line of
// it holds, and how its data and format are read; the data of a status line
// stays in work, and that of a file.opened line in server. A rule about a line
// belongs to the package of the thing the line is about.
package logline

import (
	"encoding/json"
	"slices"
	"strconv"

	"docket/internal/log"
)

// The actions of what a session asks the owner, and what the owner answers.
const (
	ActionPosted    = "asks.posted"
	ActionAnswered  = "card.answered"
	ActionParked    = "card.later"
	ActionUndone    = "card.undone"
	ActionSent      = "session.sent"
	ActionWithdrawn = "cards.withdrawn"
)

// The Mark.Format values of an asks.posted line: formatKind says the line
// carries the kind of work its asks come from, formatKindChange that it carries
// a change id too. The follows formats say the same, and that an ask of the line
// follows an earlier card.
const (
	formatKind              = "kind"
	formatKindChange        = "kind-change"
	formatKindFollows       = "kind-follows"
	formatKindChangeFollows = "kind-change-follows"
)

// Posted is the data of an asks.posted line. A line of the kind format has
// Format set to formatKind and a Kind; one of the kind-change format has Format
// set to formatKindChange, a Kind and a Change; one of the kind-follows or
// kind-change-follows format has the same as these and an ask with Follows; a
// line from before these formats has none of them.
type Posted struct {
	Mark

	Project  string `json:"project"`
	Source   string `json:"source"`
	Kind     string `json:"kind,omitempty"`
	Briefing string `json:"briefing"`
	// Blocks is the briefing as lines written before the rename carry it.
	Blocks string `json:"blocks,omitempty"`
	Asks   []Ask  `json:"asks"`
}

// Detail is a titled note under an ask.
type Detail struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Option string `json:"option,omitempty"`
}

// Ask is one question with its options, recommendation and reasons, under the
// card id it was given.
type Ask struct {
	ID             string   `json:"id"`
	Question       string   `json:"question"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Why            string   `json:"why"`
	Details        []Detail `json:"details"`
	// Follows is the id of the session's earlier card this ask continues, ""
	// for none. Quoted is set when that card was already sent or withdrawn.
	Follows string `json:"follows,omitempty"`
	Quoted  *Quote `json:"quoted,omitempty"`
}

// PostedMarkOf returns the Format and Change of the asks.posted line of the
// asks for the change id. For "", asks sent with no id, the format is formatKind
// and there is no Change; else it is formatKindChange. When one of the asks
// follows a card, it is the follows format of either.
func PostedMarkOf(id string, asks []Ask) Mark {
	follows := anyFollows(asks)
	switch {
	case id == "" && follows:
		return Mark{Format: formatKindFollows}
	case id == "":
		return Mark{Format: formatKind}
	case follows:
		return Mark{Change: id, Format: formatKindChangeFollows}
	}
	return Mark{Change: id, Format: formatKindChange}
}

func anyFollows(asks []Ask) bool {
	return slices.ContainsFunc(asks, func(a Ask) bool { return a.Follows != "" })
}

// Answered is the data of a card.answered line.
type Answered struct {
	Mark

	Thread string `json:"card"`
	Answer string `json:"answer"`
}

// Parked is the data of a card.later line.
type Parked struct {
	Mark

	Thread string `json:"card"`
}

// Undone is the data of a card.undone line.
type Undone struct {
	Mark

	Thread string `json:"card"`
}

// Withdrawn is the data of a cards.withdrawn line.
type Withdrawn struct {
	Mark

	Threads []string `json:"cards"`
}

// readPostedMark returns the Mark of an asks.posted line, refusing what
// ReadPosted refuses.
func readPostedMark(l log.Line) (Mark, error) {
	d, err := ReadPosted(l)
	return d.Mark, err
}

// ReadPosted returns the data of an asks.posted line, refusing a format it does
// not know, a line of a known format that has no kind, one of a kind-change
// format that has no change and one of a follows format with no ask that
// follows.
func ReadPosted(l log.Line) (Posted, error) {
	var keys map[string]json.RawMessage
	if err := Read(l, &keys); err != nil {
		return Posted{}, err
	}
	known := []string{strconv.Quote(formatKind), strconv.Quote(formatKindChange), strconv.Quote(formatKindFollows), strconv.Quote(formatKindChangeFollows)}
	if format, present := keys["format"]; present && !slices.Contains(known, string(format)) {
		return Posted{}, log.Refuse(log.Invalid, "unknown %s format %s", l.Action, format)
	}
	var d Posted
	if err := Read(l, &d); err != nil {
		return Posted{}, err
	}
	if d.Format != "" && d.Kind == "" {
		return Posted{}, log.Refuse(log.Invalid, "data of %s has the format %q and no kind", l.Action, d.Format)
	}
	if (d.Format == formatKindChange || d.Format == formatKindChangeFollows) && d.Change == "" {
		return Posted{}, log.Refuse(log.Invalid, "data of %s has the format %q and no change", l.Action, d.Format)
	}
	if (d.Format == formatKindFollows || d.Format == formatKindChangeFollows) && !anyFollows(d.Asks) {
		return Posted{}, log.Refuse(log.Invalid, "data of %s has the format %q and no follows", l.Action, d.Format)
	}
	return d, nil
}

// The Mark.Format values of a session.sent line: FormatAnswers says the line
// carries the answers sent, FormatAnswersChange that it carries a change id too.
const (
	FormatAnswers       = "answers"
	FormatAnswersChange = "answers-change"
)

// Sent is the data of a session.sent line. Prompt is the id of the prompt its
// answers are claimed under. A line of the answers or
// answers-change format has Answers; one from before these formats has none, and
// sent what the cards then held.
type Sent struct {
	Mark

	Session string       `json:"session"`
	Prompt  string       `json:"batch"`
	Answers []SentAnswer `json:"answers,omitempty"`
}

// SentAnswer is one answer: in the option's words, and as the session receives
// it.
type SentAnswer struct {
	Thread string `json:"card"`
	Answer string `json:"answer"`
	Reply  string `json:"reply"`
}

// SentMarkOf returns the Format and Change of the session.sent line for the
// change id, "" for a send with none.
func SentMarkOf(id string) Mark {
	if id == "" {
		return Mark{Format: FormatAnswers}
	}
	return Mark{Change: id, Format: FormatAnswersChange}
}

// ReadSent returns the data of a session.sent line, refusing a format it does not
// know and a change format with no change. It returns the answers a line of an
// earlier format has as they are; thread puts those of the cards in their
// place.
func ReadSent(l log.Line) (Sent, error) {
	var d Sent
	if err := Read(l, &d); err != nil {
		return Sent{}, err
	}
	switch d.Format {
	case "", formatChange, FormatAnswers:
	case FormatAnswersChange:
		if d.Change == "" {
			return Sent{}, log.Refuse(log.Invalid, "data of %s has the format %q and no change", l.Action, d.Format)
		}
	default:
		return Sent{}, log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, strconv.Quote(d.Format))
	}
	return d, nil
}

// readSentMark returns the Mark of a session.sent line, refusing what ReadSent
// refuses.
func readSentMark(l log.Line) (Mark, error) {
	d, err := ReadSent(l)
	return d.Mark, err
}

// Quote is what a follow-up shows of the card it follows: its question, and its
// answer in the option's words, "" unless that card is answered or sent.
type Quote struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}
