package richtext

import (
	"strings"
	"testing"
)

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
			got := exactLexer(tt.word)

			gotName := ""
			if got != nil {
				gotName = got.Config().Name
			}
			if gotName != tt.wantName {
				t.Fatalf("expected the lexer named %q for %q, got %q", tt.wantName, tt.word, gotName)
			}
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
			lexer := highlighted[word]
			if lexer == nil {
				t.Fatalf("expected highlighted to hold a lexer for %q, it holds none", word)
			}

			config := lexer.Config()

			if !namesIt(word, config.Name, config.Aliases) {
				t.Fatalf("expected %q to be the name or an alias of its lexer %q %v", word, config.Name, config.Aliases)
			}
		})
	}
}
