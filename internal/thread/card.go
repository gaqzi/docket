// Package thread is what a session asks you, and what you answer: an ask and
// whether it is complete; answering, parking, undoing and withdrawing; what a
// follow-up quotes; and the text made of the answers. Giving that text to the
// session is not of it, nor is the phone note.
package thread

import (
	"docket/internal/logline"
	"docket/internal/richtext"
	"docket/internal/thread/internal/cardtext"
)

// Card is one ask as the page shows it. Status is "open", "answered", "later",
// "sent" or "withdrawn"; Answer is empty unless the card is answered or sent.
// Kind is empty for a card from a line written before asks had a kind. Follows
// is nil for a card that follows none.
type Card struct {
	ID             string           `json:"id"`
	Source         string           `json:"source"`
	Briefing       string           `json:"briefing"`
	BriefingDoc    []richtext.Block `json:"briefingDoc"`
	Kind           string           `json:"kind"`
	Question       string           `json:"question"`
	Options        []string         `json:"options"`
	Recommendation string           `json:"recommendation"`
	Why            string           `json:"why"`
	WhyDoc         []richtext.Block `json:"whyDoc"`
	Details        []CardDetail     `json:"details"`
	Status         string           `json:"status"`
	Answer         string           `json:"answer"`
	Follows        *CardQuote       `json:"follows,omitempty"`
}

// CardDetail is a logline.Detail as the page shows it: its body also parsed as
// markdown. The parsed body is kept in memory and never written to the log.
type CardDetail struct {
	Title   string           `json:"title"`
	Body    string           `json:"body"`
	BodyDoc []richtext.Block `json:"bodyDoc"`
	Option  string           `json:"option,omitempty"`
}

// CardQuote is a logline.Quote as a card carries it: with the id of the card it quotes.
type CardQuote struct {
	logline.Quote

	Card string `json:"card"`
}

// The texts of a posted line's cards and the trees rendered from them.
type (
	// Renderer renders the texts of posted lines and keeps the trees of the last
	// line rendered. It is not safe for concurrent use.
	Renderer = cardtext.Renderer
	// Line identifies a posted line.
	Line = cardtext.Line
	// Texts holds the texts of one posted line.
	Texts = cardtext.Texts
	// Docs holds the trees rendered from a line's Texts.
	Docs = cardtext.Docs
	// AskDocs holds the trees rendered from the texts of one ask.
	AskDocs = cardtext.AskDocs
)

// NewRenderer returns a Renderer of markdown.
func NewRenderer() *Renderer {
	return cardtext.New(richtext.Markdown)
}

// PostedTexts returns the texts of the call that are shown as trees.
func PostedTexts(d logline.Posted) Texts {
	texts := Texts{Briefing: postedBriefing(d)}
	for _, a := range d.Asks {
		at := cardtext.AskTexts{Why: a.Why}
		for _, det := range a.Details {
			at.Details = append(at.Details, det.Body)
		}
		texts.Asks = append(texts.Asks, at)
	}
	return texts
}

// postedBriefing returns the briefing of the call, from the older field when
// the line was written before the rename.
func postedBriefing(d logline.Posted) string {
	if d.Briefing == "" {
		return d.Blocks
	}
	return d.Briefing
}

// PostedCard is the card of an ask of the call, with its trees rendered and no
// status or answer.
func PostedCard(d logline.Posted, a logline.Ask, briefing []richtext.Block, docs AskDocs) Card {
	details := []CardDetail{}
	for i, det := range a.Details {
		details = append(details, CardDetail{Title: det.Title, Body: det.Body, BodyDoc: docs.Details[i], Option: det.Option})
	}
	return Card{ID: a.ID, Source: d.Source, Briefing: postedBriefing(d), BriefingDoc: briefing,
		Kind: d.Kind, Question: a.Question, Options: a.Options, Recommendation: a.Recommendation, Why: a.Why, WhyDoc: docs.Why,
		Details: details, Follows: loggedQuote(a)}
}

// loggedQuote is the quote the ask's line holds, nil when it holds none.
func loggedQuote(a logline.Ask) *CardQuote {
	if a.Quoted == nil {
		return nil
	}
	return &CardQuote{Card: a.Follows, Quote: *a.Quoted}
}
