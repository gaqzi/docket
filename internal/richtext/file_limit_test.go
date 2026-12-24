package richtext

import (
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
)

// fakeLexer is a lexer whose Tokenise is the test's own.
type fakeLexer struct {
	chroma.Lexer
	tokenise func(string) (iter.Seq[chroma.Token], error)
}

func (f fakeLexer) Tokenise(body string, _ ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	return f.tokenise(body)
}

// blockingLexer does all its work in Tokenise, as the eager lexers do, and
// ends only when release is closed.
func blockingLexer(release <-chan struct{}) fakeLexer {
	return fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
		return func(func(chroma.Token) bool) {}, nil
	}}
}

// requireIdle waits for every colouring slot to be given back.
func requireIdle(t *testing.T, c *Colourer) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for len(c.slots) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("expected every colouring slot to be free, %d are still held", len(c.slots))
		}
		time.Sleep(time.Millisecond)
	}
}

// lexed is what one call of lexWithin gave and how long it took.
type lexed struct {
	tokens  []Token
	ok      bool
	elapsed time.Duration
}

// lexTimed runs lexWithin and fails the test if it hangs.
func lexTimed(t *testing.T, c *Colourer, lexer chroma.Lexer, body string, limit time.Duration) lexed {
	t.Helper()

	done := make(chan lexed, 1)
	start := time.Now()
	go func() {
		tokens, ok := c.lexWithin(lexer, body, limit)
		done <- lexed{tokens, ok, time.Since(start)}
	}()
	select {
	case got := <-done:
		return got
	case <-time.After(15 * time.Second):
		t.Fatal("expected lexWithin to return, it did not within 15s")
	}

	return lexed{}
}

func TestLexWithin_GivesTheTokensOfALexerThatEndsInTime(t *testing.T) {
	c := NewColourer()
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		return func(yield func(chroma.Token) bool) {
			yield(chroma.Token{Type: chroma.Keyword, Value: "func"})
		}, nil
	}}

	got := lexTimed(t, c, lexer, "func", 10*time.Second)

	if !got.ok || len(got.tokens) != 1 || got.tokens[0] != (Token{Class: "k", Text: "func"}) {
		t.Fatalf("expected the one keyword token, got %v %v", got.tokens, got.ok)
	}
	requireIdle(t, c)
}

func TestLexWithin_APanickingLexerGivesNothingAndItsSlotBack(t *testing.T) {
	c := NewColourer()
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		panic("boom")
	}}

	got := lexTimed(t, c, lexer, "a", 10*time.Second)

	if got.ok {
		t.Fatalf("expected no tokens from a panicking lexer, got %v", got.tokens)
	}
	requireIdle(t, c)
}

func TestLexWithin_ABlockedTokeniseIsLeftAtTheLimitAndHoldsItsSlotUntilItEnds(t *testing.T) {
	c := NewColourer()
	release := make(chan struct{})

	got := lexTimed(t, c, blockingLexer(release), "a", 20*time.Millisecond)
	held := len(c.slots)
	close(release)

	if got.ok || got.elapsed > 2*time.Second {
		t.Fatalf("expected false at about 20ms, got %v after %v", got.ok, got.elapsed)
	}
	if held != 1 {
		t.Fatalf("expected the running work to hold one slot, %d are held", held)
	}
	requireIdle(t, c)
}

func TestLexWithin_ASlowIteratorIsStoppedAtItsNextTokenAfterTheLimit(t *testing.T) {
	c := NewColourer()
	stopped := make(chan struct{})
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		return func(yield func(chroma.Token) bool) {
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
				if !yield(chroma.Token{Value: "a"}) {
					close(stopped)
					return
				}
			}
		}, nil
	}}

	got := lexTimed(t, c, lexer, strings.Repeat("a", 1<<20), 20*time.Millisecond)

	if got.ok || got.elapsed > 2*time.Second {
		t.Fatalf("expected false at about 20ms, got %v after %v", got.ok, got.elapsed)
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("expected the iterator to be told to stop after the limit")
	}
	requireIdle(t, c)
}

// holdEverySlot takes all of c's slots.
func holdEverySlot(c *Colourer) {
	for range maxColouring {
		c.slots <- struct{}{}
	}
}

func TestLexWithin_WithNoSlotFreeWithinTheLimitGivesNothingAndRunsNoLexer(t *testing.T) {
	c := NewColourer()
	holdEverySlot(c)
	ran := make(chan struct{}, 1)
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		ran <- struct{}{}
		return func(func(chroma.Token) bool) {}, nil
	}}

	got := lexTimed(t, c, lexer, "", 100*time.Millisecond)

	if got.ok || got.elapsed < 100*time.Millisecond || got.elapsed > 2*time.Second || len(ran) != 0 {
		t.Fatalf("expected false at about 100ms with no lexer run, got %v after %v, lexer runs %d", got.ok, got.elapsed, len(ran))
	}
}

func TestLexWithin_ASlotFreedWithinTheLimitIsWaitedForAndGivesTheTokens(t *testing.T) {
	c := NewColourer()
	holdEverySlot(c)
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		return func(yield func(chroma.Token) bool) {
			yield(chroma.Token{Type: chroma.Keyword, Value: "func"})
		}, nil
	}}
	time.AfterFunc(50*time.Millisecond, func() { <-c.slots })

	got := lexTimed(t, c, lexer, "func", 10*time.Second)

	if !got.ok || len(got.tokens) != 1 || got.tokens[0] != (Token{Class: "k", Text: "func"}) {
		t.Fatalf("expected the one keyword token once a slot was free, got %v %v", got.tokens, got.ok)
	}
}

// A limit for the wait and another for the lexing would give up at about 1.7s.
func TestLexWithin_OneLimitCoversTheWaitForASlotAndTheLexing(t *testing.T) {
	c := NewColourer()
	holdEverySlot(c)
	release := make(chan struct{})
	time.AfterFunc(700*time.Millisecond, func() { <-c.slots })

	got := lexTimed(t, c, blockingLexer(release), "a", time.Second)
	close(release)

	if got.ok || got.elapsed < time.Second || got.elapsed > 1500*time.Millisecond {
		t.Fatalf("expected false at about 1s, got %v after %v", got.ok, got.elapsed)
	}
}

// worstSize is the largest file that is coloured.
const worstSize = 256 << 10

// worstInputs are the inputs the comment on highlighted names, at worstSize.
func worstInputs() []struct{ name, body string } {
	fill := func(s string) string { return strings.Repeat(s, worstSize/len(s)+1)[:worstSize] }

	return []struct{ name, body string }{
		{"only colons", fill(":")},
		{"only newlines", fill("\n")},
		{"only opening braces", fill("{")},
		{"only closing braces", fill("}")},
		{"only double quotes", fill("\"")},
		{"only single quotes", fill("'")},
		{"template braces", fill("{{x}}")},
		{"lines of colons", fill(":\n")},
		{"lines of braces", fill("{\n")},
		{"lines of quotes", fill("\"\n")},
		{"lines of template braces", fill("{{x}}\n")},
		{"opening parentheses", fill("(")},
		{"opening brackets", fill("[")},
		{"less than signs", fill("<")},
		{"comment openers", fill("/*")},
	}
}

func TestLexWithin_TheSlowestListedLexerIsLeftAtTheLimitOnTheWorstInputs(t *testing.T) {
	for _, tt := range worstInputs() {
		t.Run(tt.name, func(t *testing.T) {
			c := NewColourer()

			got := lexTimed(t, c, highlighted["python"], tt.body, 10*time.Millisecond)

			if got.ok || got.elapsed > time.Second {
				t.Fatalf("expected false at about 10ms, got %v after %v", got.ok, got.elapsed)
			}
			requireIdle(t, c)
		})
	}
}

func TestFileTokens_ALexerBlockedPastASecondIsLeftAndGivesNothing(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	c := NewColourer()
	c.lexers = map[string]chroma.Lexer{"python": blockingLexer(release)}

	start := time.Now()
	got := c.FileTokens("a.py", "a")
	elapsed := time.Since(start)

	if got != nil || elapsed < time.Second || elapsed > 2*time.Second {
		t.Fatalf("expected FileTokens to give nil at about 1s, got %v after %v", got, elapsed)
	}
}
