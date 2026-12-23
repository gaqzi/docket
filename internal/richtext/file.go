package richtext

import (
	"iter"
	"path"
	"strings"
	"time"

	"github.com/alecthomas/chroma/v3"

	"docket/internal/richtext/internal/highlight"
)

const (
	// maxFileHighlight is the longest file, in bytes, that is highlighted.
	maxFileHighlight = 256 << 10
	// fileHighlightTime limits how long a caller waits for a file's colours.
	fileHighlightTime = time.Second
	// maxColouring is the most files lexed at once, those given up on included.
	maxColouring = 4
)

// Colourer colours files, lexing at most maxColouring of them at once.
type Colourer struct {
	// slots holds a slot for each file being lexed.
	slots chan struct{}
	// lexers gives the lexer of each language a file's name can give.
	lexers map[string]chroma.Lexer
}

// NewColourer is a Colourer of the highlighter's languages, its slots free.
func NewColourer() *Colourer {
	lexers := map[string]chroma.Lexer{}
	for _, language := range extensionLanguages {
		lexers[language] = highlight.Listed(language)
	}

	return &Colourer{slots: make(chan struct{}, maxColouring), lexers: lexers}
}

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

// FileTokens splits the text of the file at filePath into coloured tokens, by
// the language its name gives, with adjacent tokens of one class joined. The
// tokens' text joins to body.
//
// It returns nil, for the file to be shown plain, when the name gives no
// language, when body is empty or over 256 KiB, when the lexer fails or would
// change the text, or when it takes over a second, the wait included while four
// files are already being lexed.
func (c *Colourer) FileTokens(filePath, body string) []Token {
	language := fileLanguage(filePath)
	if language == "" || len(body) > maxFileHighlight {
		return nil
	}
	tokens, ok := c.lexWithin(c.lexers[language], body, fileHighlightTime)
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

// lexWithin is highlight.Lex, given up on after limit. While maxColouring calls are
// already lexing it waits for a slot, and limit covers that wait and the
// lexing together. Work given up on keeps its slot until it ends: an iterating
// lexer stops at its next token, and one that does all its work in Tokenise
// runs to its end.
func (c *Colourer) lexWithin(lexer chroma.Lexer, body string, limit time.Duration) ([]Token, bool) {
	expired := time.After(limit)
	select {
	case c.slots <- struct{}{}:
	case <-expired:
		return nil, false
	}

	type lexed struct {
		tokens []Token
		ok     bool
	}
	stop := make(chan struct{})
	// Buffered, so that work given up on can still end.
	done := make(chan lexed, 1)
	go func() {
		tokens, ok := highlight.Lex(stoppableLexer{Lexer: lexer, stop: stop}, body)
		<-c.slots
		done <- lexed{tokensOf(tokens), ok}
	}()

	select {
	case result := <-done:
		return result.tokens, result.ok
	case <-expired:
		close(stop)
		return nil, false
	}
}

// stoppableLexer gives no more tokens once stop is closed, and keeps the
// text's CRLF line endings, which a file's tokens must join back to.
type stoppableLexer struct {
	chroma.Lexer
	stop <-chan struct{}
}

func (l stoppableLexer) Tokenise(body string, options ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	seq, err := l.Lexer.Tokenise(body, append(options, chroma.WithEnsureLF(false))...)
	if err != nil {
		return nil, err
	}

	return func(yield func(chroma.Token) bool) {
		for tok := range seq {
			select {
			case <-l.stop:
				return
			default:
			}
			if !yield(tok) {
				return
			}
		}
	}, nil
}

// mergeByClass joins each run of adjacent tokens of one class into one token.
func mergeByClass(tokens []Token) []Token {
	var out []Token
	var run strings.Builder
	for i, tok := range tokens {
		run.WriteString(tok.Text)
		if i+1 == len(tokens) || tokens[i+1].Class != tok.Class {
			out = append(out, Token{Class: tok.Class, Text: run.String()})
			run.Reset()
		}
	}

	return out
}
