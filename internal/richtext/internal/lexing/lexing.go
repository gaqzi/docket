// Package lexing lexes a few texts at once, apart from the caller, who stops
// waiting for one at its limit.
package lexing

import (
	"iter"
	"time"

	"github.com/alecthomas/chroma/v3"

	"docket/internal/richtext/internal/highlight"
)

// maxLexing is the most texts lexed at once, those given up on included.
const maxLexing = 4

// Pool lexes at most maxLexing texts at once. It is safe for concurrent use.
type Pool struct {
	// slots holds a slot for each text being lexed.
	slots chan struct{}
}

// NewPool is a Pool with its slots free.
func NewPool() *Pool {
	// One place for each text that may be lexed at once.
	return &Pool{slots: make(chan struct{}, maxLexing)}
}

// lexed is what lexing a text gave.
type lexed struct {
	tokens []highlight.Token
	ok     bool
}

// Lex is highlight.Lex, given up on after limit, that keeps the text's CRLF
// line endings. While maxLexing calls are already lexing it waits for a slot,
// and limit covers that wait and the lexing together. Work given up on keeps
// its slot until it ends: an iterating lexer stops at its next token, and one
// that does all its work in Tokenise runs to its end.
func (p *Pool) Lex(lexer chroma.Lexer, body string, limit time.Duration) ([]highlight.Token, bool) {
	expired := time.After(limit)
	select {
	case p.slots <- struct{}{}:
	case <-expired:
		return nil, false
	}

	stop := make(chan struct{})
	// Buffered, so that work given up on can still end.
	done := make(chan lexed, 1)
	go func() {
		tokens, ok := highlight.Lex(stoppableLexer{Lexer: lexer, stop: stop}, body)
		<-p.slots
		done <- lexed{tokens, ok}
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
