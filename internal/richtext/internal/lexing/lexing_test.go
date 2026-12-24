package lexing_test

import (
	"iter"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
	"github.com/stretchr/testify/require"

	"docket/internal/richtext/internal/highlight"
	"docket/internal/richtext/internal/lexing"
)

// atOnce is the most texts a pool lexes at once.
const atOnce = 4

// fakeLexer is a lexer whose Tokenise is the test's own.
type fakeLexer struct {
	chroma.Lexer

	tokenise func(string) (iter.Seq[chroma.Token], error)
}

func (f fakeLexer) Tokenise(body string, _ ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	return f.tokenise(body)
}

// blockingLexer does all its work in Tokenise, as the eager lexers do: it says
// on entered that it is in there, and ends only when release is closed.
func blockingLexer(entered chan<- struct{}, release <-chan struct{}) fakeLexer {
	return fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
		return func(func(chroma.Token) bool) {}, nil
	}}
}

// keywordLexer gives the one keyword func.
func keywordLexer() fakeLexer {
	return fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		return func(yield func(chroma.Token) bool) {
			yield(chroma.Token{Type: chroma.Keyword, Value: "func"})
		}, nil
	}}
}

// lexed is what one call of Lex gave and how long it took.
type lexed struct {
	tokens  []highlight.Token
	ok      bool
	elapsed time.Duration
}

// lexTimed runs Lex and fails the test if it hangs.
func lexTimed(t *testing.T, pool *lexing.Pool, lexer chroma.Lexer, body string, limit time.Duration) lexed {
	t.Helper()

	done := make(chan lexed, 1)
	var lexes sync.WaitGroup
	start := time.Now()
	lexes.Go(func() {
		tokens, ok := pool.Lex(lexer, body, limit)
		done <- lexed{tokens, ok, time.Since(start)}
	})
	select {
	case got := <-done:
		lexes.Wait()
		return got
	case <-time.After(15 * time.Second):
		require.FailNow(t, "expected Lex to return, it did not within 15s")
	}

	return lexed{}
}

// requireReceived waits for n values on ch.
func requireReceived(t *testing.T, ch <-chan struct{}, n int, what string) {
	t.Helper()

	for i := range n {
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			require.FailNowf(t, "waited too long", "expected %d %s, got %d within 10s", n, what, i)
		}
	}
}

// requireEntered waits for n more blocking lexers to be in Tokenise.
func requireEntered(t *testing.T, entered <-chan struct{}, n int) {
	t.Helper()

	requireReceived(t, entered, n, "more lexers to enter Tokenise")
}

// startBlocking asks the pool to lex n blocking lexers at once. entered holds
// one value for each that got a slot. release ends them all and waits for their
// calls, at the latest when the test ends.
func startBlocking(t *testing.T, pool *lexing.Pool, n int) (entered <-chan struct{}, release func()) {
	t.Helper()

	// Room for each of the n lexers, so that none waits to say it has entered.
	in := make(chan struct{}, n)
	gate := make(chan struct{})
	var lexes sync.WaitGroup
	for range n {
		lexes.Go(func() { pool.Lex(blockingLexer(in, gate), "a", 10*time.Second) })
	}
	release = sync.OnceFunc(func() {
		close(gate)
		lexes.Wait()
	})
	t.Cleanup(release)

	return in, release
}

// requireEverySlotFree waits until the pool lexes four texts at once again.
func requireEverySlotFree(t *testing.T, pool *lexing.Pool) {
	t.Helper()

	entered, release := startBlocking(t, pool, atOnce)
	requireEntered(t, entered, atOnce)
	release()
}

// giveUpOnBlocked has the pool give up on a lexer still in Tokenise, which
// stays there until release is called, at the latest when the test ends.
func giveUpOnBlocked(t *testing.T, pool *lexing.Pool) (got lexed, release func()) {
	t.Helper()

	entered := make(chan struct{}, 1)
	gate := make(chan struct{})
	release = sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)

	got = lexTimed(t, pool, blockingLexer(entered, gate), "a", 50*time.Millisecond)
	requireEntered(t, entered, 1)

	return got, release
}

// holdEverySlot takes all of the pool's slots with lexers given up on, and
// gives what frees each. When the test ends it frees them all and waits for the
// slots.
func holdEverySlot(t *testing.T, pool *lexing.Pool) []func() {
	t.Helper()

	t.Cleanup(func() { requireEverySlotFree(t, pool) })
	var releases []func()
	for range atOnce {
		_, release := giveUpOnBlocked(t, pool)
		releases = append(releases, release)
	}

	return releases
}

func TestPool_Lex_gives_the_tokens_of_a_lexer_that_ends_in_time(t *testing.T) {
	pool := lexing.NewPool()

	got := lexTimed(t, pool, keywordLexer(), "func", 10*time.Second)

	require.True(t, got.ok, "expected the lexing to succeed")
	require.Equal(t, []highlight.Token{{Class: "k", Text: "func"}}, got.tokens, "expected the one keyword token")
	requireEverySlotFree(t, pool)
}

func TestPool_Lex_a_panicking_lexer_gives_nothing_and_its_slot_back(t *testing.T) {
	pool := lexing.NewPool()
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		panic("invariant: this lexer always panics")
	}}

	got := lexTimed(t, pool, lexer, "a", 10*time.Second)

	require.False(t, got.ok, "expected no tokens from a panicking lexer, got %v", got.tokens)
	requireEverySlotFree(t, pool)
}

func TestPool_Lex_a_blocked_tokenise_is_left_at_the_limit_and_holds_its_slot_until_it_ends(t *testing.T) {
	pool := lexing.NewPool()

	got, release := giveUpOnBlocked(t, pool)
	entered, releaseOthers := startBlocking(t, pool, atOnce)

	require.False(t, got.ok, "expected the lexing to be given up on at about 50ms")
	require.LessOrEqual(t, got.elapsed, 2*time.Second, "expected Lex to return at about 50ms")
	requireEntered(t, entered, atOnce-1)
	require.Never(t, func() bool { return len(entered) > 0 }, 200*time.Millisecond, 5*time.Millisecond,
		"expected the running work to hold one slot, so that only three more run")
	release()
	requireEntered(t, entered, 1)
	releaseOthers()
}

func TestPool_Lex_a_slow_iterator_is_stopped_at_its_next_token_after_the_limit(t *testing.T) {
	pool := lexing.NewPool()
	passed, stopped := make(chan struct{}), make(chan struct{})
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		return func(yield func(chroma.Token) bool) {
			more := yield(chroma.Token{Value: "a"})
			select {
			case <-passed:
			case <-time.After(10 * time.Second):
			}
			if !more || !yield(chroma.Token{Value: "a"}) {
				close(stopped)
			}
		}, nil
	}}

	got := lexTimed(t, pool, lexer, "aa", 20*time.Millisecond)
	close(passed)

	require.False(t, got.ok, "expected the lexing to be given up on at about 20ms")
	require.LessOrEqual(t, got.elapsed, 2*time.Second, "expected Lex to return at about 20ms")
	requireReceived(t, stopped, 1, "iterators told to stop at the next token after the limit")
	requireEverySlotFree(t, pool)
}

func TestPool_Lex_with_no_slot_free_within_the_limit_gives_nothing_and_runs_no_lexer(t *testing.T) {
	pool := lexing.NewPool()
	holdEverySlot(t, pool)
	ran := make(chan struct{}, 1)
	lexer := fakeLexer{tokenise: func(string) (iter.Seq[chroma.Token], error) {
		ran <- struct{}{}
		return func(func(chroma.Token) bool) {}, nil
	}}

	got := lexTimed(t, pool, lexer, "", 100*time.Millisecond)

	require.False(t, got.ok, "expected nothing with no slot free")
	require.GreaterOrEqual(t, got.elapsed, 100*time.Millisecond, "expected the whole limit to be waited")
	require.LessOrEqual(t, got.elapsed, 2*time.Second, "expected Lex to return at about 100ms")
	require.Empty(t, ran, "expected no lexer to run")
}

func TestPool_Lex_a_slot_freed_within_the_limit_is_waited_for_and_gives_the_tokens(t *testing.T) {
	pool := lexing.NewPool()
	releases := holdEverySlot(t, pool)
	time.AfterFunc(50*time.Millisecond, releases[0])

	got := lexTimed(t, pool, keywordLexer(), "func", 10*time.Second)

	require.True(t, got.ok, "expected the lexing to succeed once a slot was free")
	require.Equal(t, []highlight.Token{{Class: "k", Text: "func"}}, got.tokens, "expected the one keyword token")
}

// A limit for the wait and another for the lexing would give up at about 1.7s.
func TestPool_Lex_one_limit_covers_the_wait_for_a_slot_and_the_lexing(t *testing.T) {
	pool := lexing.NewPool()
	releases := holdEverySlot(t, pool)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	time.AfterFunc(700*time.Millisecond, releases[0])

	got := lexTimed(t, pool, blockingLexer(make(chan struct{}, 1), release), "a", time.Second)

	require.False(t, got.ok, "expected the lexing to be given up on at about 1s")
	require.GreaterOrEqual(t, got.elapsed, time.Second, "expected the whole limit to be waited")
	require.LessOrEqual(t, got.elapsed, 1500*time.Millisecond, "expected one limit for the wait and the lexing")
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

func TestPool_Lex_the_slowest_listed_lexer_is_left_at_the_limit_on_the_worst_inputs(t *testing.T) {
	for _, tt := range worstInputs() {
		t.Run(tt.name, func(t *testing.T) {
			pool := lexing.NewPool()

			got := lexTimed(t, pool, highlight.Listed("python"), tt.body, 10*time.Millisecond)

			require.False(t, got.ok, "expected the lexing to be given up on at about 10ms")
			require.LessOrEqual(t, got.elapsed, time.Second, "expected Lex to return at about 10ms")
			requireEverySlotFree(t, pool)
		})
	}
}
