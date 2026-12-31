package session

import (
	"fmt"
	"slices"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Prompts are the prompts no session has picked up: the answers and the messages
// of the owner, and what docket tells a session by itself. They change by a line
// alone, told to their Projection, and are not safe for concurrent use.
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
	return projection.Projection{Name: "answers", Format: 4, Holds: a, Takes: map[string]projection.Plan{
		log.ActionOpened: a.planOpened, log.ActionStarted: a.planLogStarted,
		logline.ActionSent: p.planSent, logline.ActionMessaged: a.planMessaged, logline.ActionClaimed: a.planClaimed,
		logline.ActionRemoved: a.planRemoved, logline.ActionMergeFinished: a.planMergeFinished,
		logline.ActionMergeReturned: a.planMergeReturned,
	}}
}

// Prompt is a sent set of answers or a message waiting to be claimed, with the
// prompt text. Kind is "message" for a message and "" for answers.
type Prompt struct {
	ID   string
	Text string
	Kind string
}

// answers are the answers and the messages no session has picked up.
type answers struct {
	// Last is the number of the last prompt id given.
	Last int
	// Waiting are the prompts, oldest first.
	Waiting []prompt
	// MessagesChanged holds the seq of the last line of the current log file that
	// added, claimed or dropped a message of each session.
	MessagesChanged map[string]int
}

// prompt is what a claim gives out. Kind and Change, the change id it was sent
// with, are set for a message only.
type prompt struct {
	ID, Session, Text string
	Kind, Change      string
}

// NextID returns the id the next prompt gets.
func (a *answers) NextID() string {
	return fmt.Sprintf("b%d", a.Last+1)
}

// Next returns the session's oldest unclaimed prompt, of answers or a
// message, also for a session the board does not hold.
func (a *answers) Next(id string) (Prompt, bool) {
	for _, p := range a.Waiting {
		if p.Session == id {
			return Prompt{ID: p.ID, Text: p.Text, Kind: p.Kind}, true
		}
	}
	return Prompt{}, false
}

func (a *answers) planLogStarted(l log.Line) (func(), error) {
	last, err := logline.LastGiven(l, "b", func(d log.Started) string { return d.Prompt })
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
		p.Waiting = append(p.Waiting, prompt{ID: d.Prompt, Session: d.Session, Text: p.textOf(d.Answers)})
		p.Last++
	}, nil
}

// planMergeFinished takes a merge.finished line, which holds the id and text of
// a prompt for its session.
func (a *answers) planMergeFinished(l log.Line) (func(), error) {
	var d logline.MergeFinished
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return a.planTold(l.Session, d.Batch, d.Text), nil
}

// planMergeReturned takes a merge.returned line, which does so too.
func (a *answers) planMergeReturned(l log.Line) (func(), error) {
	var d logline.MergeReturned
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return a.planTold(l.Session, d.Batch, d.Text), nil
}

// planTold queues the prompt of id and text that docket tells the session.
func (a *answers) planTold(session, id, text string) func() {
	return func() {
		a.Waiting = append(a.Waiting, prompt{ID: id, Session: session, Text: text})
		a.Last++
	}
}

func (a *answers) planClaimed(l log.Line) (func(), error) {
	var d logline.Claimed
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(a.Waiting, func(p prompt) bool { return p.ID == d.Prompt })
	if i < 0 {
		return nil, log.Refuse(log.NotFound, "unknown batch %s", d.Prompt)
	}
	return func() {
		if claimed := a.Waiting[i]; claimed.Kind == logline.MessageKind {
			a.MessagesChanged[claimed.Session] = l.Seq
		}
		a.Waiting = slices.Delete(a.Waiting, i, i+1)
	}, nil
}
