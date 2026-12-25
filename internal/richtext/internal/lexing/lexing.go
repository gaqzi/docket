// Package lexing lexes a few texts at once, apart from the caller, who stops
// waiting for one at its limit or when the lexing is closed.
package lexing

import (
	"iter"
	"sync"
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
	// running counts the goroutines lexing.
	running sync.WaitGroup
	// closing is closed by the first Close.
	closing chan struct{}

	// mu guards closed, so that nothing is added to running once Close waits.
	mu     sync.Mutex
	closed bool
}

// NewPool is a Pool with its slots free. It starts no goroutine; Close it when
// its lexing is to end.
func NewPool() *Pool {
	// One place for each text that may be lexed at once. With none free a call
	// of Lex waits, and gives no tokens when its limit passes or the pool is
	// closed first.
	return &Pool{slots: make(chan struct{}, maxLexing), closing: make(chan struct{})}
}

// Close ends the pool: calls of Lex waiting for a slot or for tokens return at
// once with none, iterating lexers stop at their next token, and later calls
// run no lexer. It returns once every lexing has ended, which for a lexer that
// does all its work in Tokenise is when Tokenise returns. It may be called
// more than once.
func (p *Pool) Close() {
	p.refuseWork()
	// Waited for without the lock, which a call of Lex takes to start work.
	p.running.Wait()
}

// refuseWork keeps more work from starting and tells what runs to end.
func (p *Pool) refuseWork() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	close(p.closing)
}

// start runs work on a goroutine that Close waits for. After Close it does
// nothing and reports false.
func (p *Pool) start(work func()) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.running.Go(work)

	return true
}

// lexed is what lexing a text gave.
type lexed struct {
	tokens []highlight.Token
	ok     bool
}

// Lex is highlight.Lex, given up on after limit, that keeps the text's CRLF
// line endings. While maxLexing calls are already lexing it waits for a slot,
// and limit covers that wait and the lexing together. It reports false, with no
// tokens, when the lexer panics, fails or changes the text, when limit passes,
// and when the pool is closed before or during the call. Work given up on keeps
// its slot until it ends: an iterating lexer stops at its next token, and one
// that does all its work in Tokenise runs to its end.
func (p *Pool) Lex(lexer chroma.Lexer, body string, limit time.Duration) ([]highlight.Token, bool) {
	expired := time.After(limit)
	select {
	case p.slots <- struct{}{}:
	case <-expired:
		return nil, false
	case <-p.closing:
		return nil, false
	}

	stop := make(chan struct{})
	// Buffered, so that work given up on can still end.
	done := make(chan lexed, 1)
	started := p.start(func() {
		tokens, ok := highlight.Lex(stoppableLexer{Lexer: lexer, stop: stop}, body)
		<-p.slots
		done <- lexed{tokens, ok}
	})
	if !started {
		<-p.slots
		return nil, false
	}

	select {
	case result := <-done:
		return result.tokens, result.ok
	case <-expired:
		close(stop)
		return nil, false
	case <-p.closing:
		close(stop)
		return nil, false
	}
}

// stoppableLexer gives no more tokens once stop is closed, and keeps the text's
// CRLF line endings, which a file's tokens must join back to.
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
