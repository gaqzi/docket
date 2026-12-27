// Package filecolour splits a file's text into coloured tokens by the language
// its name gives.
package filecolour

import (
	"path"
	"strings"
	"time"

	"github.com/alecthomas/chroma/v3"

	"docket/internal/richtext/internal/highlight"
	"docket/internal/richtext/internal/lexing"
)

// maxFile is the longest file, in bytes, that is coloured.
const maxFile = 256 << 10

// extensionLanguages gives the language, one the highlighter lists, of a lower
// case file name extension.
var extensionLanguages = map[string]string{
	".go": "go", ".json": "json", ".sh": "bash", ".bash": "bash", ".py": "python",
	".js": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".ts": "typescript", ".html": "html", ".htm": "html", ".css": "css",
	".rs": "rust", ".diff": "diff", ".patch": "diff", ".toml": "toml",
	".elm": "elm", ".nix": "nix", ".ini": "ini", ".dockerfile": "dockerfile",
	".php": "php", ".xml": "xml", ".jsx": "jsx", ".tsx": "tsx", ".hs": "haskell",
	".ml": "ocaml", ".mli": "ocaml", ".scala": "scala", ".r": "r",
	".dart": "dart", ".cmake": "cmake", ".lisp": "lisp", ".awk": "awk",
}

// Colourer colours files, a few at once. It is safe for concurrent use.
type Colourer struct {
	pool     *lexing.Pool
	lexerFor func(language string) chroma.Lexer
	limit    time.Duration
}

// New is a Colourer that lexes a language with the lexer lexerFor gives for it,
// and waits at most limit for a file's colours.
func New(lexerFor func(language string) chroma.Lexer, limit time.Duration) *Colourer {
	return &Colourer{pool: lexing.NewPool(), lexerFor: lexerFor, limit: limit}
}

// Close ends the colouring still running or waited for, and returns once its
// lexing has ended. Every file asked for afterwards is shown plain. It may be
// called more than once.
func (c *Colourer) Close() { c.pool.Close() }

// Tokens splits the text of the file at filePath into coloured tokens, by the
// language its name gives, with adjacent tokens of one class joined. The
// tokens' text joins to body.
//
// It returns nil, for the file to be shown plain, when the name gives no
// language, when body is empty or over 256 KiB, when the lexer fails or would
// change the text, or when it takes over the Colourer's limit, the wait included
// while four files are already being lexed, or when the Colourer is closed.
func (c *Colourer) Tokens(filePath, body string) []highlight.Token {
	language := fileLanguage(filePath)
	if language == "" || len(body) > maxFile {
		return nil
	}
	tokens, ok := c.pool.Lex(c.lexerFor(language), body, c.limit)
	if !ok {
		return nil
	}

	return mergeByClass(tokens)
}

// fileLanguage is the language of the file's name, or empty if it has none.
func fileLanguage(filePath string) string {
	name := path.Base(filePath)
	switch name {
	case "Dockerfile":
		return "dockerfile"
	case "CMakeLists.txt":
		return "cmake"
	}

	return extensionLanguages[strings.ToLower(path.Ext(name))]
}

// mergeByClass joins each run of adjacent tokens of one class into one token.
func mergeByClass(tokens []highlight.Token) []highlight.Token {
	var out []highlight.Token
	var run strings.Builder
	for i, tok := range tokens {
		run.WriteString(tok.Text)
		if i+1 == len(tokens) || tokens[i+1].Class != tok.Class {
			out = append(out, highlight.Token{Class: tok.Class, Text: run.String()})
			run.Reset()
		}
	}

	return out
}
