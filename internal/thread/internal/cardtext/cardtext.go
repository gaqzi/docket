// Package cardtext renders the texts of a posted line's cards, within the
// line's budget of table cells.
package cardtext

import "docket/internal/richtext"

// Line identifies a posted line: lines that are equal carry the same texts.
type Line struct {
	Session, Action, Data string
}

// Texts holds the texts of one posted line.
type Texts struct {
	Briefing string
	Asks     []AskTexts
}

// AskTexts holds the longer texts of one ask.
type AskTexts struct {
	Why     string
	Details []string
}

// Docs holds the trees rendered from a line's Texts, in the same order.
type Docs struct {
	Briefing []richtext.Block
	Asks     []AskDocs
}

// AskDocs holds the trees rendered from the texts of one ask.
type AskDocs struct {
	Why     []richtext.Block
	Details [][]richtext.Block
}

// Renderer renders the texts of posted lines and keeps the trees of the last
// line rendered. It is not safe for concurrent use.
type Renderer struct {
	markdown func(string) []richtext.Block
	line     Line
	docs     Docs
	kept     bool
}

// New returns a Renderer that renders each text within the budget by markdown.
func New(markdown func(string) []richtext.Block) *Renderer {
	return &Renderer{markdown: markdown}
}

// Render returns the trees of the line's texts: those kept from the last call
// if it was for an equal line, else freshly rendered and kept in their place.
func (r *Renderer) Render(line Line, texts Texts) Docs {
	if r.kept && r.line == line {
		return r.docs
	}
	r.line, r.docs, r.kept = line, r.render(texts), true
	return r.docs
}

// Forget drops the kept trees.
func (r *Renderer) Forget() {
	r.line, r.docs, r.kept = Line{}, Docs{}, false
}

// render renders the briefing once for the line and the longer texts of each
// ask. One budget of richtext.MaxTableCells table cells is spent in order on
// the briefing, then each ask's why and details; a text that would take the
// total past it is shown as plain text, which costs nothing, as does a text
// too long for richtext.Markdown to parse (see richtext.Cost).
func (r *Renderer) render(texts Texts) Docs {
	spent := 0
	render := func(text string) []richtext.Block {
		cost := richtext.Cost(text)
		if spent+cost > richtext.MaxTableCells {
			return richtext.PlainText(text)
		}
		spent += cost
		return r.markdown(text)
	}
	docs := Docs{Briefing: render(texts.Briefing)}
	for _, a := range texts.Asks {
		ad := AskDocs{Why: render(a.Why)}
		for _, body := range a.Details {
			ad.Details = append(ad.Details, render(body))
		}
		docs.Asks = append(docs.Asks, ad)
	}
	return docs
}
