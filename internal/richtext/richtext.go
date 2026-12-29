// Package richtext turns text into a tree of blocks and coloured tokens, and a
// file's text into coloured tokens, that a page can draw without parsing
// anything itself. It also says which paths of a text the page links to files.
//
// The tree marshals to JSON: every node has a "kind", and a field that does
// not belong to a kind is left out.
package richtext

// Block is one block of a document: a paragraph, heading, list, quote, code
// block, table or rule. It marshals as a JSON object with a "kind".
type Block interface {
	block()
}

// Inline is one run inside a block: text, inline code, emphasis, strong,
// strike, a link or a line break. It marshals as a JSON object with a "kind".
type Inline interface {
	inline()
}

// Token is a piece of code text with the short CSS class of its colour. The
// class is empty for text that has none.
type Token struct {
	Class string `json:"class"`
	Text  string `json:"text"`
}

// Item is one item of a list. Task is nil for a plain item, and otherwise
// reports whether the task is done.
type Item struct {
	Task   *bool   `json:"task"`
	Blocks []Block `json:"blocks"`
}

type paragraph struct {
	Kind    string   `json:"kind"`
	Inlines []Inline `json:"inlines"`
}

type heading struct {
	Kind    string   `json:"kind"`
	Level   int      `json:"level"`
	Inlines []Inline `json:"inlines"`
}

type list struct {
	Kind    string `json:"kind"`
	Ordered bool   `json:"ordered"`
	Start   int    `json:"start"`
	Items   []Item `json:"items"`
}

type quote struct {
	Kind   string  `json:"kind"`
	Blocks []Block `json:"blocks"`
}

type code struct {
	Kind     string  `json:"kind"`
	Language string  `json:"language"`
	Tokens   []Token `json:"tokens"`
}

type table struct {
	Kind  string       `json:"kind"`
	Align []string     `json:"align"`
	Head  [][]Inline   `json:"head"`
	Rows  [][][]Inline `json:"rows"`
}

type rule struct {
	Kind string `json:"kind"`
}

func (paragraph) block() {}
func (heading) block()   {}
func (list) block()      {}
func (quote) block()     {}
func (code) block()      {}
func (table) block()     {}
func (rule) block()      {}

type textRun struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type inlineCode struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type styled struct {
	Kind    string   `json:"kind"`
	Inlines []Inline `json:"inlines"`
}

type link struct {
	Kind    string   `json:"kind"`
	Link    string   `json:"link"`
	Target  string   `json:"target"`
	Inlines []Inline `json:"inlines"`
}

type lineBreak struct {
	Kind string `json:"kind"`
}

func (textRun) inline()    {}
func (inlineCode) inline() {}
func (styled) inline()     {}
func (link) inline()       {}
func (lineBreak) inline()  {}
