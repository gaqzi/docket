// Package highlight splits code into coloured tokens by the lexer its info
// string names.
package highlight

import (
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

const (
	// maxCode is the longest code, in bytes, that is highlighted.
	maxCode = 8192
	// maxInfoWord is the longest info word, in bytes, that is looked up.
	maxInfoWord = 64
)

// Token is a piece of code text with the short CSS class of its colour. The
// class is empty for text that has none.
type Token struct {
	Class string
	Text  string
}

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
		if lexer := ExactLexer(name); lexer != nil {
			out[name] = lexer
		}
	}

	return out
}

// Listed returns the lexer the list holds for word, exact and lower case, or
// nil if word is not on the list.
func Listed(word string) chroma.Lexer {
	return highlighted[word]
}

// ExactLexer returns the registry's lexer for name only when name is the
// lexer's own name or one of its aliases, case-folded. The registry also
// matches file patterns, such as "main.go"; those give nil here.
func ExactLexer(name string) chroma.Lexer {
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

// Code splits body into coloured tokens by the lexer the first word of the
// info string names, if the list holds it. The code is one plain token when no
// listed lexer is named, when it is over maxCode bytes, or when the lexer
// misbehaves.
func Code(info []string, body string) []Token {
	whole := []Token{{Text: body}}
	if len(info) == 0 || len(info[0]) > maxInfoWord || len(body) > maxCode {
		return whole
	}
	lexer := Listed(info[0])
	if lexer == nil {
		return whole
	}
	tokens, ok := Lex(lexer, body)
	if !ok {
		return whole
	}

	return tokens
}

// Lex tokenises body one token at a time. It reports false, leaving the
// caller to show the code plain, when the lexer panics or fails, gives more
// tokens or more text than the code can hold, or changes the code's text.
func Lex(lexer chroma.Lexer, body string) (tokens []Token, ok bool) {
	defer func() {
		if recover() != nil { //nolint:panicshape // one bad code block must not take the board down (agreed lexer-panic-shows-plain)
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
