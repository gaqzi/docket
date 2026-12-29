// Package thread is what a session asks you, and what you answer: an ask, its id and
// whether it is complete; answering, parking, undoing and withdrawing, and which
// change an undo takes back; what a follow-up quotes; what a thread shows as seen;
// which files a call's texts name; and the text made of the answers. Giving that
// text to the session is not of it, nor is the phone note.
package thread

import (
	"docket/internal/logline"
	"docket/internal/richtext"
	"docket/internal/thread/internal/cardtext"
)

// View is one ask as the page shows it. Status is "open", "answered", "later",
// "sent" or "withdrawn"; Answer is empty unless the thread is answered or sent.
// Kind is empty for a thread from a line written before asks had a kind. Follows
// is nil for a thread that follows none. Topic is empty for a thread of no topic.
type View struct {
	ID             string           `json:"id"`
	Source         string           `json:"source"`
	Topic          string           `json:"topic,omitempty"`
	Briefing       string           `json:"briefing"`
	BriefingDoc    []richtext.Block `json:"briefingDoc"`
	Kind           string           `json:"kind"`
	Question       string           `json:"question"`
	Options        []string         `json:"options"`
	Recommendation string           `json:"recommendation"`
	Why            string           `json:"why"`
	WhyDoc         []richtext.Block `json:"whyDoc"`
	Details        []Detail         `json:"details"`
	Status         string           `json:"status"`
	Answer         string           `json:"answer"`
	Follows        *Quote           `json:"follows,omitempty"`
}

// Detail is a logline.Detail as the page shows it: its body also parsed as
// markdown. The parsed body is kept in memory and never written to the log.
type Detail struct {
	Title   string           `json:"title"`
	Body    string           `json:"body"`
	BodyDoc []richtext.Block `json:"bodyDoc"`
	Option  string           `json:"option,omitempty"`
}

// Quote is a logline.Quote as a thread carries it: with the id of the thread it quotes.
type Quote struct {
	logline.Quote

	Thread string `json:"card"`
}

// newRenderer returns a Renderer of markdown.
func newRenderer() *cardtext.Renderer {
	return cardtext.New(richtext.Markdown)
}

// postedTexts returns the texts of the call that are shown as trees.
func postedTexts(d logline.Posted) cardtext.Texts {
	texts := cardtext.Texts{Briefing: postedBriefing(d)}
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

// postedView is the thread of an ask of the call, with its trees rendered and no
// status or answer.
func postedView(d logline.Posted, a logline.Ask, briefing []richtext.Block, docs cardtext.AskDocs) View {
	details := []Detail{}
	for i, det := range a.Details {
		details = append(details, Detail{Title: det.Title, Body: det.Body, BodyDoc: docs.Details[i], Option: det.Option})
	}
	return View{ID: a.ID, Source: d.Source, Topic: d.Topic, Briefing: postedBriefing(d), BriefingDoc: briefing,
		Kind: d.Kind, Question: a.Question, Options: a.Options, Recommendation: a.Recommendation, Why: a.Why, WhyDoc: docs.Why,
		Details: details, Follows: loggedQuote(a)}
}

// loggedQuote is the quote the ask's line holds, nil when it holds none.
func loggedQuote(a logline.Ask) *Quote {
	if a.Quoted == nil {
		return nil
	}
	return &Quote{Thread: a.Follows, Quote: *a.Quoted}
}
