// Package session is one Claude Code session, from its start until nothing of it
// is left: the prompts that wait for it. Its landing is not of it, nor is what it
// asks the owner.
package session

import (
	"fmt"
	"slices"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Prompts are the prompts no session has picked up: the answers and the messages
// of the owner. They change by a line alone, told to their Projection, and are
// not safe for concurrent use.
type Prompts struct {
	answers

	// textOf returns the text a session is given for the answers of a send.
	textOf func(answers []logline.SentAnswer) string
}

// NewPrompts returns Prompts with none. textOf returns the text a session is
// given for the answers of a send.
func NewPrompts(textOf func(answers []logline.SentAnswer) string) *Prompts {
	return &Prompts{MessagesChanged: map[string]int{}, textOf: textOf}
}

// Projection returns what the Prompts take of the log.
func (p *Prompts) Projection() projection.Projection {
	a := &p.answers
	return projection.Projection{Name: "answers", Format: 3, Holds: a, Takes: map[string]projection.Plan{
		log.ActionOpened: a.planOpened, log.ActionStarted: a.planLogStarted,
		logline.ActionSent: p.planSent, logline.ActionMessaged: a.planMessaged, logline.ActionClaimed: a.planClaimed,
		logline.ActionRemoved: a.planRemoved,
	}}
}

// Batch is a sent set of answers or a message waiting to be claimed, with the
// prompt text. Kind is "message" for a message and "" for answers.
type Batch struct {
	ID   string
	Text string
	Kind string
}

// answers are the answers and the messages no session has picked up.
type answers struct {
	// Last is the number of the last batch id given.
	Last int
	// Waiting are the batches, oldest first.
	Waiting []batch
	// MessagesChanged holds the seq of the last line of the current log file that
	// added, claimed or dropped a message of each session.
	MessagesChanged map[string]int
}

// batch is what a claim gives out. Kind and Change, the change id it was sent
// with, are set for a message only.
type batch struct {
	ID, Session, Text string
	Kind, Change      string
}

// NextBatchID returns the id the next batch gets.
func (a *answers) NextBatchID() string {
	return fmt.Sprintf("b%d", a.Last+1)
}

// NextBatch returns the session's oldest unclaimed batch, of answers or a
// message, also for a session the board does not hold.
func (a *answers) NextBatch(id string) (Batch, bool) {
	for _, b := range a.Waiting {
		if b.Session == id {
			return Batch{ID: b.ID, Text: b.Text, Kind: b.Kind}, true
		}
	}
	return Batch{}, false
}

func (a *answers) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "b", func(d log.Started) string { return d.Batch })
	if err != nil {
		return nil, err
	}
	return func() { a.Last = last }, nil
}

func (p *Prompts) planSent(l log.Line) (func(), error) {
	d, err := logline.ReadSent(l)
	if err != nil {
		return nil, err
	}
	return func() {
		p.Waiting = append(p.Waiting, batch{ID: d.Batch, Session: d.Session, Text: p.textOf(d.Answers)})
		p.Last++
	}, nil
}

func (a *answers) planClaimed(l log.Line) (func(), error) {
	var d logline.Claimed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(a.Waiting, func(b batch) bool { return b.ID == d.Batch })
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown batch %s", d.Batch)
	}
	return func() {
		if claimed := a.Waiting[i]; claimed.Kind == logline.MessageKind {
			a.MessagesChanged[claimed.Session] = l.Seq
		}
		a.Waiting = slices.Delete(a.Waiting, i, i+1)
	}, nil
}
