// Package board is the docket's state: the cards each session has asked, built
// by applying log lines in order. It does no I/O.
package board

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"docket/internal/log"
)

// The actions a log line can carry.
const (
	ActionPosted   = "asks.posted"
	ActionAnswered = "card.answered"
	ActionSent     = "session.sent"
	ActionClaimed  = "batch.claimed"
)

// Posted is the data of an asks.posted line.
type Posted struct {
	Project string `json:"project"`
	Source  string `json:"source"`
	Asks    []Ask  `json:"asks"`
}

// Ask is one question with its options, under the card id it was given.
type Ask struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

// Answered is the data of a card.answered line.
type Answered struct {
	Card   string `json:"card"`
	Answer string `json:"answer"`
}

// Sent is the data of a session.sent line.
type Sent struct {
	Session string `json:"session"`
	Batch   string `json:"batch"`
}

// Claimed is the data of a batch.claimed line.
type Claimed struct {
	Batch string `json:"batch"`
}

// Kind says why a line was refused.
type Kind int

// The reasons a line is refused; the server maps them to 404, 409 and 400.
const (
	Invalid Kind = iota + 1
	NotFound
	Conflict
)

// Refusal is the error for a line that does not fit the state. Its text is
// the one shown to the caller.
type Refusal struct {
	Kind Kind
	Text string
}

func (r *Refusal) Error() string { return r.Text }

func refuse(kind Kind, format string, args ...any) error {
	return &Refusal{Kind: kind, Text: fmt.Sprintf(format, args...)}
}

// Card is one ask as the page shows it. Status is "open", "answered" or "sent";
// Answer is empty until answered.
type Card struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Status   string   `json:"status"`
	Answer   string   `json:"answer"`
}

// SessionView is one session's cards.
type SessionView struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Cards   []Card `json:"cards"`
}

// View is the whole board; Seq is the last log seq applied.
type View struct {
	Seq      int           `json:"seq"`
	Sessions []SessionView `json:"sessions"`
}

// Batch is a sent set of answers waiting to be claimed, with the prompt text.
type Batch struct {
	ID   string
	Text string
}

type entry struct {
	card    Card
	session *session
}

type batch struct {
	id      string
	cards   []*entry
	claimed bool
}

type session struct {
	id      string
	project string
	cards   []*entry
	batches []*batch
}

// State is the board built from log lines. It is not safe for concurrent use.
type State struct {
	seq      int
	sessions []*session
	cards    map[string]*entry
	batches  map[string]*batch
}

// New returns an empty state.
func New() *State {
	return &State{cards: map[string]*entry{}, batches: map[string]*batch{}}
}

// NextCardIDs returns the ids the next n cards get.
func (s *State) NextCardIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d", len(s.cards)+i+1)
	}
	return ids
}

// NextBatchID returns the id the next batch gets.
func (s *State) NextBatchID() string {
	return fmt.Sprintf("b%d", len(s.batches)+1)
}

// Knows reports whether the session has posted any ask.
func (s *State) Knows(id string) bool {
	return s.session(id) != nil
}

// CheckOption refuses an answer that is not one of the card's options. A card
// that is unknown or already sent is left for Apply to refuse.
func (s *State) CheckOption(card, answer string) error {
	e, ok := s.cards[card]
	if !ok || e.card.Status == "sent" || slices.Contains(e.card.Options, answer) {
		return nil
	}
	return refuse(Invalid, "answer %q is not one of the options of card %s: %s", answer, card, strings.Join(e.card.Options, ", "))
}

// Check reports the Refusal Apply would give the line, changing nothing.
func (s *State) Check(l log.Line) error {
	_, err := s.plan(l)
	return err
}

// Apply changes the state by the line, or returns an error and changes
// nothing. A refusal is a *Refusal.
func (s *State) Apply(l log.Line) error {
	change, err := s.plan(l)
	if err != nil {
		return err
	}
	change()
	s.seq = l.Seq
	return nil
}

// View returns the board as the page shows it.
func (s *State) View() View {
	v := View{Seq: s.seq}
	for _, sess := range s.sessions {
		sv := SessionView{Session: sess.id, Project: sess.project, Cards: []Card{}}
		for _, e := range sess.cards {
			c := e.card
			c.Options = slices.Clone(c.Options)
			sv.Cards = append(sv.Cards, c)
		}
		v.Sessions = append(v.Sessions, sv)
	}
	return v
}

// NextBatch returns the session's oldest unclaimed batch.
func (s *State) NextBatch(id string) (Batch, bool) {
	sess := s.session(id)
	if sess == nil {
		return Batch{}, false
	}
	for _, b := range sess.batches {
		if !b.claimed {
			return Batch{ID: b.id, Text: batchText(b.cards)}, true
		}
	}
	return Batch{}, false
}

func (s *State) session(id string) *session {
	for _, sess := range s.sessions {
		if sess.id == id {
			return sess
		}
	}
	return nil
}

// plan checks the line against the state and returns the change it makes.
func (s *State) plan(l log.Line) (func(), error) {
	switch l.Action {
	case ActionPosted:
		var d Posted
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		return func() { s.post(l.Session, d) }, nil
	case ActionAnswered:
		var d Answered
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		e, ok := s.cards[d.Card]
		switch {
		case !ok:
			return nil, refuse(NotFound, "unknown card %s", d.Card)
		case e.card.Status == "sent":
			return nil, refuse(Conflict, "card %s already sent", d.Card)
		}
		return func() { e.card.Status, e.card.Answer = "answered", d.Answer }, nil
	case ActionSent:
		var d Sent
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		sess := s.session(d.Session)
		if sess == nil {
			return nil, refuse(NotFound, "unknown session %s", d.Session)
		}
		var answered []*entry
		for _, e := range sess.cards {
			if e.card.Status == "answered" {
				answered = append(answered, e)
			}
		}
		if len(answered) == 0 {
			return nil, refuse(Conflict, "nothing to send")
		}
		return func() { s.send(sess, d.Batch, answered) }, nil
	case ActionClaimed:
		var d Claimed
		if err := decode(l, &d); err != nil {
			return nil, err
		}
		b, ok := s.batches[d.Batch]
		if !ok {
			return nil, refuse(NotFound, "unknown batch %s", d.Batch)
		}
		return func() { b.claimed = true }, nil
	}
	return nil, refuse(Invalid, "unknown action %q", l.Action)
}

func decode(l log.Line, into any) error {
	if err := json.Unmarshal(l.Data, into); err != nil {
		return refuse(Invalid, "data of %s is not valid: %v", l.Action, err)
	}
	return nil
}

func (s *State) post(sessionID string, d Posted) {
	sess := s.session(sessionID)
	if sess == nil {
		sess = &session{id: sessionID, project: d.Project}
		s.sessions = append(s.sessions, sess)
	}
	for _, a := range d.Asks {
		e := &entry{session: sess, card: Card{ID: a.ID, Source: d.Source, Question: a.Question, Options: a.Options, Status: "open"}}
		sess.cards = append(sess.cards, e)
		s.cards[a.ID] = e
	}
}

func (s *State) send(sess *session, id string, cards []*entry) {
	b := &batch{id: id, cards: cards}
	sess.batches = append(sess.batches, b)
	s.batches[id] = b
	for _, e := range cards {
		e.card.Status = "sent"
	}
}

// batchText is the prompt for a batch: one "From <source>:" group per source,
// in order of first card, one line per card.
func batchText(cards []*entry) string {
	var sources []string
	groups := map[string]*strings.Builder{}
	for _, e := range cards {
		g, ok := groups[e.card.Source]
		if !ok {
			g = &strings.Builder{}
			groups[e.card.Source] = g
			sources = append(sources, e.card.Source)
		}
		fmt.Fprintf(g, "- %s (%s): %s\n", e.card.ID, e.card.Question, e.card.Answer)
	}
	var text strings.Builder
	text.WriteString("My answers to your asks, by card id:\n")
	for _, src := range sources {
		fmt.Fprintf(&text, "\nFrom %s:\n%s", src, groups[src])
	}
	return text.String()
}
