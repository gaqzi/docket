// Package logline is every kind of line there is, but the two a log file
// starts with, which are in log. What belongs here is each kind, what a line of
// it holds, and how its data and format are read; the data of a status line
// stays in work, and that of a file.opened line in server. A rule about a line
// belongs to the package of the thing the line is about.
package logline

import (
	"slices"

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

// Posted is the data of an asks.posted line.
type Posted struct {
	Mark

	Project string `json:"project"`
	Source  string `json:"source"`
	// Topic is the larger piece of work the source is part of, "" for none.
	Topic    string `json:"topic,omitempty"`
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

// ReadPosted returns the data of an asks.posted line.
func ReadPosted(l log.Line) (Posted, error) {
	var d Posted
	if err := Read(l, &d); err != nil {
		return Posted{}, err
	}
	return d, nil
}

// Sent is the data of a session.sent line. Prompt is the id of the prompt its
// answers are claimed under. A line with no Answers is one from before lines held
// them, and sent what the cards then held.
type Sent struct {
	Mark

	Session string       `json:"session"`
	Prompt  string       `json:"batch"`
	Answers []SentAnswer `json:"answers,omitzero"`
}

// SentAnswer is one answer: in the option's words, and as the session receives
// it.
type SentAnswer struct {
	Thread string `json:"card"`
	Answer string `json:"answer"`
	Reply  string `json:"reply"`
}

// ReadSent returns the data of a session.sent line. It returns a line with no
// answers as it is; thread puts those of the cards in their place.
func ReadSent(l log.Line) (Sent, error) {
	var d Sent
	if err := Read(l, &d); err != nil {
		return Sent{}, err
	}
	return d, nil
}

// Quote is what a follow-up shows of the card it follows: its question, and its
// answer in the option's words, "" unless that card is answered or sent.
type Quote struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}
