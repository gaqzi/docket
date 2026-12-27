package richtext

import (
	"time"

	"docket/internal/richtext/internal/filecolour"
	"docket/internal/richtext/internal/highlight"
)

// Colourer colours files, a few at once. It is safe for concurrent use.
type Colourer struct {
	files *filecolour.Colourer
}

// NewColourer is a Colourer of the highlighter's languages that waits at most
// limit for a file's colours.
func NewColourer(limit time.Duration) *Colourer {
	return &Colourer{files: filecolour.New(highlight.Listed, limit)}
}

// FileTokens splits the text of the file at filePath into coloured tokens, by
// the language its name gives, with adjacent tokens of one class joined. The
// tokens' text joins to body.
//
// It returns nil, for the file to be shown plain, when the name gives no
// language, when body is empty or over 256 KiB, when the lexer fails or would
// change the text, or when it takes over the Colourer's limit, the wait included
// while four files are already being lexed, or when the Colourer is closed.
func (c *Colourer) FileTokens(filePath, body string) []Token {
	return tokensOf(c.files.Tokens(filePath, body))
}

// Close ends the colouring still running or waited for, and returns once its
// lexing has ended. Every file asked for afterwards is shown plain. It may be
// called more than once.
func (c *Colourer) Close() { c.files.Close() }
