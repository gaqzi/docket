package highlight_test

import (
	"errors"
	"iter"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v3"
	"github.com/stretchr/testify/require"

	"docket/internal/richtext/internal/highlight"
)

// nameOf is the name of lexer, or empty when there is none.
func nameOf(lexer chroma.Lexer) string {
	if lexer == nil {
		return ""
	}

	return lexer.Config().Name
}

func TestExactLexer(t *testing.T) {
	tests := []struct {
		name     string
		word     string
		wantName string
	}{
		{name: "a name that is an alias is accepted", word: "go", wantName: "Go"},
		{name: "the case of the word is folded", word: "GO", wantName: "Go"},
		{name: "a lexer's own name is accepted", word: "Python", wantName: "Python"},
		{name: "a file name that matches only by file pattern is refused", word: "main.go", wantName: ""},
		{name: "a python file name is refused", word: "x.py", wantName: ""},
		{name: "an unknown word is refused", word: "nosuchlanguage", wantName: ""},
		{name: "an empty word is refused", word: "", wantName: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := highlight.ExactLexer(tt.word)

			require.Equal(t, tt.wantName, nameOf(got), "expected the lexer of this name for %q", tt.word)
		})
	}
}

// namesIt reports whether word is lexer's name or one of its aliases, case-folded.
func namesIt(word string, name string, aliases []string) bool {
	if strings.EqualFold(word, name) {
		return true
	}
	for _, alias := range aliases {
		if strings.EqualFold(word, alias) {
			return true
		}
	}

	return false
}

func TestHighlighted_NamesAreExact(t *testing.T) {
	words := []string{
		"go", "json", "bash", "sh", "python", "javascript", "typescript", "html",
		"css", "rust", "diff", "toml", "elm", "nix", "ini", "dockerfile", "php",
		"xml", "jsx", "tsx", "haskell", "ocaml", "scala", "r", "dart", "cmake",
		"lisp", "awk",
	}
	for _, word := range words {
		t.Run(word, func(t *testing.T) {
			lexer := highlight.Listed(word)
			require.NotNil(t, lexer, "expected the list to hold a lexer for %q", word)

			config := lexer.Config()

			require.True(t, namesIt(word, config.Name, config.Aliases),
				"expected %q to be the name or an alias of its lexer %q %v", word, config.Name, config.Aliases)
		})
	}
}

// lexerDouble is a chroma.Lexer that expects to be asked to tokenise wantText
// and answers with tokenise. Lex calls no other method.
type lexerDouble struct {
	chroma.Lexer

	t        *testing.T
	wantText string
	tokenise func() (iter.Seq[chroma.Token], error)
}

func (d lexerDouble) Tokenise(text string, _ ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	d.t.Helper()
	if text != d.wantText {
		d.t.Errorf("expected Tokenise of %q, got %q", d.wantText, text)
	}

	return d.tokenise()
}

func TestLex(t *testing.T) {
	tests := []struct {
		name     string
		tokenise func() (iter.Seq[chroma.Token], error)
	}{
		{
			name: "a lexer that panics when asked to tokenise is refused",
			tokenise: func() (iter.Seq[chroma.Token], error) {
				panic("invariant: the double panics at Tokenise")
			},
		},
		{
			name: "a lexer that panics while its tokens are read is refused",
			tokenise: func() (iter.Seq[chroma.Token], error) {
				return func(yield func(chroma.Token) bool) {
					yield(chroma.Token{Type: chroma.Text, Value: "x := "})
					panic("invariant: the double panics mid-stream")
				}, nil
			},
		},
		{
			name: "a lexer that fails is refused",
			tokenise: func() (iter.Seq[chroma.Token], error) {
				return nil, errors.New("cannot tokenise")
			},
		},
		{
			name: "a lexer that changes the code's text is refused",
			tokenise: func() (iter.Seq[chroma.Token], error) {
				return chroma.Literator(chroma.Token{Type: chroma.Text, Value: "x := 2"}), nil
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lexer := lexerDouble{t: t, wantText: "x := 1", tokenise: tt.tokenise}

			_, ok := highlight.Lex(lexer, "x := 1")

			require.False(t, ok, "expected Lex to report false, so the code is shown plain")
		})
	}
}

// countedTokens answers Tokenise with first and then next over and over,
// counting into read the tokens asked for. It ends after 1000 tokens, so a
// reader that never stops fails its test instead of hanging it.
func countedTokens(read *int, first, next chroma.Token) func() (iter.Seq[chroma.Token], error) {
	return func() (iter.Seq[chroma.Token], error) {
		return func(yield func(chroma.Token) bool) {
			tok := first
			for range 1000 {
				*read++
				if !yield(tok) {
					return
				}
				tok = next
			}
		}, nil
	}
}

// The code of 6 bytes can hold 15 tokens and 15 bytes of text.
func TestLex_Limits(t *testing.T) {
	tests := []struct {
		name     string
		first    chroma.Token
		next     chroma.Token
		wantRead int
	}{
		{
			name:     "reading stops at the first token over the most the code can hold",
			first:    chroma.Token{Type: chroma.Text, Value: ""},
			next:     chroma.Token{Type: chroma.Text, Value: ""},
			wantRead: 16,
		},
		{
			name:     "reading stops at the first byte of text over the most the code can hold",
			first:    chroma.Token{Type: chroma.Text, Value: "123456789012345"},
			next:     chroma.Token{Type: chroma.Text, Value: "6"},
			wantRead: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			read := 0
			lexer := lexerDouble{t: t, wantText: "x := 1", tokenise: countedTokens(&read, tt.first, tt.next)}

			_, ok := highlight.Lex(lexer, "x := 1")

			require.False(t, ok, "expected Lex to report false, so the code is shown plain")
			require.Equal(t, tt.wantRead, read, "expected Lex to stop reading tokens at the limit")
		})
	}
}

func TestCode_RefusedByTheLexer(t *testing.T) {
	// The Go lexer changes the line ending, so Lex refuses this code.
	got := highlight.Code([]string{"go"}, "a\r\nb")

	require.Equal(t, []highlight.Token{{Text: "a\r\nb"}}, got, "expected the whole code as one plain token")
}
