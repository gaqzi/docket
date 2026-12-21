package richtext

import (
	"bytes"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var parser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

const (
	// maxSource is the longest text, in bytes, that is parsed.
	maxSource = 20000
	// MaxTableCells is the most TableCells a text may cost to be parsed as
	// markdown; a caller sharing the cost over several texts spends Cost
	// from it.
	MaxTableCells = 4096
	// maxDepth is the deepest nesting of quotes and lists, and of emphasis,
	// strike and links; deeper content is plain text.
	maxDepth = 16
	// maxHighlight is the longest code, in bytes, that is highlighted.
	maxHighlight = 8192
	// maxInfoWord is the longest info word, in bytes, that is looked up.
	maxInfoWord = 64
)

// highlighted lists the info words, exact and lower case, that name a lexer.
// Code with any other first info word is plain. A word is on the list only if
// its lexer takes under 100 ms on the worst of these inputs of 8 KiB: only
// colons, only newlines, only braces, only quotes, "{{x}}" repeated, lines of
// colons, braces, quotes and "{{x}}", and repeated "(", "[", "<" and "/*". Some
// lexers (yaml, c, cpp, java, makefile, markdown, hcl, apache, powershell) take
// seconds and stay off. A lexer is found by its exact name or alias, never by a
// file pattern.
var highlighted = lexerNames(
	"go", "json", "bash", "sh", "python", "javascript", "typescript", "html",
	"css", "rust", "diff", "toml", "elm", "nix", "ini", "dockerfile", "php",
	"xml", "jsx", "tsx", "haskell", "ocaml", "scala", "r", "dart", "cmake",
	"lisp", "awk",
)

// lexerNames resolves each name to its lexer, by exact name or alias.
func lexerNames(names ...string) map[string]chroma.Lexer {
	out := make(map[string]chroma.Lexer, len(names))
	for _, name := range names {
		if lexer := exactLexer(name); lexer != nil {
			out[name] = lexer
		}
	}

	return out
}

// exactLexer returns the registry's lexer for name only when name is the
// lexer's own name or one of its aliases, case-folded. The registry also
// matches file patterns, such as "main.go"; those give nil here.
func exactLexer(name string) chroma.Lexer {
	lexer := lexers.GlobalLexerRegistry.Get(name)
	if lexer == nil {
		return nil
	}
	config := lexer.Config()
	if strings.EqualFold(name, config.Name) || slices.ContainsFunc(config.Aliases, func(alias string) bool {
		return strings.EqualFold(name, alias)
	}) {
		return lexer
	}

	return nil
}

// Markdown parses GitHub-flavoured markdown into blocks. Raw HTML becomes
// plain text, an image becomes its alt text, and a line break inside a
// paragraph stays a break. It returns an empty, non-nil slice for empty text.
//
// Text that could make parsing or drawing costly is returned as one paragraph
// of plain text instead (see PlainText): text over 20000 bytes, and text whose
// TableCells are over 4096. Quotes and lists nest at most 16 deep, and so do
// emphasis, strike and links; what lies deeper is plain text. Code is
// highlighted only for the languages in highlighted.
func Markdown(src string) []Block {
	if src == "" {
		return []Block{}
	}
	if len(src) > maxSource || TableCells(src) > MaxTableCells {
		return PlainText(src)
	}
	source := []byte(src)
	doc := parser.Parse(text.NewReader(source))

	return blocks(doc, source, 0)
}

// PlainText shows src as one paragraph of text, its lines apart by breaks,
// with no markup read. It returns an empty, non-nil slice for empty text.
func PlainText(src string) []Block {
	if src == "" {
		return []Block{}
	}
	out := []Inline{}
	for i, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
		if i > 0 {
			out = append(out, lineBreak{Kind: "break"})
		}
		out = append(out, textRun{Kind: "text", Text: line})
	}

	return []Block{paragraph{Kind: "paragraph", Inlines: out}}
}

// Cost is the table cells src spends from a budget of MaxTableCells: 0 for text
// over 20000 bytes, which Markdown shows plain without parsing, else its
// TableCells. It is the one rule a caller sharing MaxTableCells over several
// texts spends by.
func Cost(src string) int {
	if len(src) > maxSource {
		return 0
	}

	return TableCells(src)
}

// TableCells is the cost of src in table cells. A run is lines in a row that
// goldmark does not read as blank (blank is only spaces, tabs and carriage
// returns, judged on the whole line); a run costs one more than the most pipes
// on any one of its lines, times its lines. The cost is the sum over the runs.
// It reads src once, so it is fast on any length.
func TableCells(src string) int {
	total, pipes, lines := 0, 0, 0
	for rest := src; ; {
		line, after, more := strings.Cut(rest, "\n")
		if strings.Trim(line, " \t\r") == "" {
			total += (pipes + 1) * lines
			pipes, lines = 0, 0
		} else {
			lines++
			pipes = max(pipes, strings.Count(line, "|"))
		}
		if !more {
			break
		}
		rest = after
	}

	return total + (pipes+1)*lines
}

// blocks converts the children of parent. depth counts the quotes and lists
// around parent.
func blocks(parent ast.Node, source []byte, depth int) []Block {
	out := []Block{}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		// A link reference definition only feeds links; it shows nothing.
		if _, ok := n.(*ast.LinkReferenceDefinition); ok {
			continue
		}
		out = append(out, block(n, source, depth))
	}

	return out
}

func block(n ast.Node, source []byte, depth int) Block {
	switch n := n.(type) {
	case *ast.Heading:
		return heading{Kind: "heading", Level: n.Level, Inlines: inlines(n, source, 0)}
	case *ast.List:
		if depth >= maxDepth {
			return plainBlock(n, source)
		}
		return listBlock(n, source, depth+1)
	case *ast.Blockquote:
		if depth >= maxDepth {
			return plainBlock(n, source)
		}
		return quote{Kind: "quote", Blocks: blocks(n, source, depth+1)}
	case *ast.FencedCodeBlock:
		info := ""
		if n.Info != nil {
			info = string(n.Info.Value(source))
		}
		return codeBlock(info, n.Lines(), source)
	case *ast.CodeBlock:
		return codeBlock("", n.Lines(), source)
	case *ast.ThematicBreak:
		return rule{Kind: "rule"}
	case *east.Table:
		return tableBlock(n, source)
	case *ast.HTMLBlock:
		return paragraph{Kind: "paragraph", Inlines: htmlLines(n, source)}
	default: // paragraph, or the text block of a tight list item
		return paragraph{Kind: "paragraph", Inlines: inlines(n, source, 0)}
	}
}

// plainBlock shows the text under n, which nests too deep, as one paragraph.
func plainBlock(n ast.Node, source []byte) Block {
	return paragraph{Kind: "paragraph", Inlines: []Inline{textRun{Kind: "text", Text: plainText(n, source)}}}
}

func listBlock(n *ast.List, source []byte, depth int) Block {
	items := []Item{}
	for li := n.FirstChild(); li != nil; li = li.NextSibling() {
		items = append(items, Item{Task: taskOf(li), Blocks: blocks(li, source, depth)})
	}

	return list{Kind: "list", Ordered: n.IsOrdered(), Start: n.Start, Items: items}
}

// taskOf reports the state of a task item's checkbox, or nil if it has none.
func taskOf(item ast.Node) *bool {
	first := item.FirstChild()
	if first == nil {
		return nil
	}
	box, ok := first.FirstChild().(*east.TaskCheckBox)
	if !ok {
		return nil
	}

	return &box.IsChecked
}

func tableBlock(n *east.Table, source []byte) Block {
	align := []string{}
	for _, a := range n.Alignments {
		switch a {
		case east.AlignLeft:
			align = append(align, "left")
		case east.AlignCenter:
			align = append(align, "center")
		case east.AlignRight:
			align = append(align, "right")
		default:
			align = append(align, "none")
		}
	}

	t := table{Kind: "table", Align: align, Head: [][]Inline{}, Rows: [][][]Inline{}}
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		cells := [][]Inline{}
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, inlines(cell, source, 0))
		}
		if _, isHead := row.(*east.TableHeader); isHead {
			t.Head = cells
		} else {
			t.Rows = append(t.Rows, cells)
		}
	}

	return t
}

// htmlLines gives the source of a raw HTML block as text lines apart by breaks.
func htmlLines(n *ast.HTMLBlock, source []byte) []Inline {
	var lines []string
	for i := 0; i < n.Lines().Len(); i++ {
		seg := n.Lines().At(i)
		lines = append(lines, strings.TrimRight(string(seg.Value(source)), "\r\n"))
	}
	if n.HasClosure() {
		lines = append(lines, strings.TrimRight(string(n.ClosureLine.Value(source)), "\r\n"))
	}

	out := []Inline{}
	for i, line := range lines {
		if i > 0 {
			out = append(out, lineBreak{Kind: "break"})
		}
		out = append(out, textRun{Kind: "text", Text: line})
	}

	return out
}

func codeBlock(info string, lines *text.Segments, source []byte) Block {
	var buf bytes.Buffer
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		buf.Write(seg.Value(source))
	}
	body := strings.TrimSuffix(buf.String(), "\n")

	return code{Kind: "code", Language: info, Tokens: highlight(strings.Fields(info), body)}
}

// highlight splits code into coloured tokens by the lexer the first word of
// the info string names, if highlighted lists it. The code is one plain token
// when no listed lexer is named, when it is over maxHighlight bytes, or when
// the lexer misbehaves.
func highlight(info []string, body string) []Token {
	whole := []Token{{Text: body}}
	if len(info) == 0 || len(info[0]) > maxInfoWord || len(body) > maxHighlight {
		return whole
	}
	lexer := highlighted[info[0]]
	if lexer == nil {
		return whole
	}
	tokens, ok := lex(lexer, body)
	if !ok {
		return whole
	}

	return tokens
}

// lex tokenises body one token at a time. It reports false, leaving the
// caller to show the code plain, when the lexer panics or fails, gives more
// tokens or more text than the code can hold, or changes the code's text.
func lex(lexer chroma.Lexer, body string) (tokens []Token, ok bool) {
	defer func() {
		if recover() != nil {
			tokens, ok = nil, false
		}
	}()

	// Lexers end their input with a newline the code did not have; the slack
	// is for that newline and a little more.
	limit := len(body) + 1 + 8
	seq, err := lexer.Tokenise(body)
	if err != nil {
		return nil, false
	}
	size := 0
	for tok := range seq {
		size += len(tok.Value)
		if len(tokens) >= limit || size > limit {
			return nil, false
		}
		tokens = append(tokens, Token{Class: chroma.StandardTypes[tok.Type], Text: tok.Value})
	}
	if last := len(tokens) - 1; last >= 0 && !strings.HasSuffix(body, "\n") {
		tokens[last].Text = strings.TrimSuffix(tokens[last].Text, "\n")
		if tokens[last].Text == "" {
			tokens = tokens[:last]
		}
	}
	var joined strings.Builder
	for _, tok := range tokens {
		joined.WriteString(tok.Text)
	}
	if joined.String() != body {
		return nil, false
	}

	return tokens, true
}

// inlines converts the children of n, merging adjacent text. depth counts the
// styled inlines and links around n.
func inlines(n ast.Node, source []byte, depth int) []Inline {
	out := []Inline{}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		for _, in := range inline(c, source, depth) {
			out = appendInline(out, in)
		}
	}

	return out
}

func appendInline(out []Inline, in Inline) []Inline {
	if t, ok := in.(textRun); ok && len(out) > 0 {
		if prev, ok := out[len(out)-1].(textRun); ok {
			out[len(out)-1] = textRun{Kind: "text", Text: prev.Text + t.Text}
			return out
		}
	}

	return append(out, in)
}

func inline(n ast.Node, source []byte, depth int) []Inline {
	switch n.(type) {
	case *ast.Emphasis, *east.Strikethrough, *ast.Link:
		if depth >= maxDepth {
			return []Inline{textRun{Kind: "text", Text: plainText(n, source)}}
		}
	}

	switch n := n.(type) {
	case *ast.Text:
		t := textRun{Kind: "text", Text: decode(n.Segment.Value(source))}
		if n.SoftLineBreak() || n.HardLineBreak() {
			return []Inline{t, lineBreak{Kind: "break"}}
		}
		return []Inline{t}
	case *ast.String:
		return []Inline{textRun{Kind: "text", Text: string(n.Value)}}
	case *ast.CodeSpan:
		return []Inline{inlineCode{Kind: "code", Text: plainText(n, source)}}
	case *ast.Emphasis:
		kind := "emphasis"
		if n.Level == 2 {
			kind = "strong"
		}
		return []Inline{styled{Kind: kind, Inlines: inlines(n, source, depth+1)}}
	case *east.Strikethrough:
		return []Inline{styled{Kind: "strike", Inlines: inlines(n, source, depth+1)}}
	case *ast.Link:
		return []Inline{linkOf(decode(n.Destination), inlines(n, source, depth+1))}
	case *ast.AutoLink:
		label := []Inline{textRun{Kind: "text", Text: string(n.Label(source))}}
		if n.AutoLinkType == ast.AutoLinkEmail {
			return []Inline{link{Kind: "link", Link: "other", Target: string(n.URL(source)), Inlines: label}}
		}
		return []Inline{linkOf(string(n.URL(source)), label)}
	case *ast.Image:
		return []Inline{textRun{Kind: "text", Text: plainText(n, source)}}
	case *ast.RawHTML:
		var raw strings.Builder
		for i := 0; i < n.Segments.Len(); i++ {
			seg := n.Segments.At(i)
			raw.Write(seg.Value(source))
		}
		return []Inline{textRun{Kind: "text", Text: raw.String()}}
	default: // an inline the tree does not know keeps its children
		return inlines(n, source, depth)
	}
}

// decode resolves backslash escapes and character references in one pass, so
// an escaped ampersand stays literal and starts no entity.
func decode(b []byte) string {
	var out []byte
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '\\' && i+1 < len(b) && util.IsPunct(b[i+1]):
			i++
			out = append(out, b[i])
		case b[i] == '&':
			ref := entityAt(b[i:])
			resolved := util.ResolveEntityNames(util.ResolveNumericReferences(ref))
			out = append(out, resolved...)
			i += len(ref) - 1
		default:
			out = append(out, b[i])
		}
	}

	return string(out)
}

// entityAt returns the reference that starts with the ampersand at b[0], up to
// its semicolon, or just the ampersand if no semicolon follows closely.
func entityAt(b []byte) []byte {
	for j := 1; j < len(b) && j <= 32; j++ {
		if b[j] == ';' {
			return b[:j+1]
		}
		if b[j] == '&' || b[j] == ' ' || b[j] == '\\' {
			break
		}
	}

	return b[:1]
}

func linkOf(target string, label []Inline) Inline {
	return link{Kind: "link", Link: linkKind(target), Target: target, Inlines: label}
}

// linkKind sorts a target into "web" (http or https), "path" (no scheme, not
// an anchor or protocol-relative) or "other". Only the scheme decides.
func linkKind(target string) string {
	if strings.HasPrefix(target, "#") || strings.HasPrefix(target, "//") {
		return "other"
	}
	scheme, ok := schemeOf(target)
	switch {
	case !ok:
		return "path"
	case strings.EqualFold(scheme, "http"), strings.EqualFold(scheme, "https"):
		return "web"
	default:
		return "other"
	}
}

// schemeOf returns the scheme a target starts with: a letter, then letters,
// digits, plus, minus or dot, then a colon.
func schemeOf(target string) (string, bool) {
	for i := 0; i < len(target); i++ {
		c := target[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		case i > 0 && c == ':':
			return target[:i], true
		default:
			return "", false
		}
	}

	return "", false
}

// plainText joins the text under n, with no markup.
func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			b.Write(c.Segment.Value(source))
		case *ast.String:
			b.Write(c.Value)
		}
		return ast.WalkContinue, nil
	})

	return b.String()
}
