package richtext

import (
	"docket/internal/richtext/internal/filecolour"
	"docket/internal/richtext/internal/highlight"
)

// Colourer colours files, a few at once. It is safe for concurrent use.
type Colourer struct {
	files *filecolour.Colourer
}

// NewColourer is a Colourer of the highlighter's languages.
func NewColourer() *Colourer {
	return &Colourer{files: filecolour.New(highlight.Listed)}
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
	return tokensOf(c.files.Tokens(filePath, body))
}
