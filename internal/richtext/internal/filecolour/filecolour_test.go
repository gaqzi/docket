package filecolour_test

import (
	"iter"
	"sync"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
	"github.com/stretchr/testify/require"

	"docket/internal/richtext/internal/filecolour"
	"docket/internal/richtext/internal/highlight"
	"docket/internal/testsetup"
)

// blockingLexer does all its work in Tokenise, as the eager lexers do. It says
// on entered that it is in there, ends only when release is closed, and says on
// ended that its tokens have been read.
type blockingLexer struct {
	chroma.Lexer

	entered chan struct{}
	release chan struct{}
	ended   chan struct{}
}

func (b blockingLexer) Tokenise(string, ...chroma.TokeniseOption) (iter.Seq[chroma.Token], error) {
	b.entered <- struct{}{}
	select {
	case <-b.release:
	case <-time.After(10 * time.Second):
	}

	return func(func(chroma.Token) bool) { b.ended <- struct{}{} }, nil
}

// newBlocked is a Colourer whose python lexer blocks until the test ends, when
// each of the given number of runs of it is waited for. It waits at most limit
// for a file's colours.
func newBlocked(t *testing.T, runs int, limit time.Duration) (*filecolour.Colourer, blockingLexer) {
	t.Helper()

	room := runs + 1
	// Room for each run and one that should not happen: none waits to be seen.
	entered := make(chan struct{}, room)
	// Room for the same runs, so that none waits to say it has ended.
	ended := make(chan struct{}, room)
	lexer := blockingLexer{entered: entered, release: make(chan struct{}), ended: ended}
	t.Cleanup(func() {
		close(lexer.release)
		testsetup.RequireReceived(t, lexer.ended, runs, "blocked lexers to end")
	})
	c := filecolour.New(func(language string) chroma.Lexer {
		if language != "python" {
			t.Errorf("expected the lexer of python to be asked for, got %q", language)
		}
		return lexer
	}, limit)

	return c, lexer
}

// giveUpOnFiles asks for the tokens of n python files at once, waits until each
// is being lexed, and then until each call has given up.
func giveUpOnFiles(t *testing.T, c *filecolour.Colourer, lexer blockingLexer, n int) {
	t.Helper()

	var calls sync.WaitGroup
	for range n {
		calls.Go(func() { c.Tokens("a.py", "a") })
	}
	testsetup.RequireReceived(t, lexer.entered, n, "files to be lexed at once")
	calls.Wait()
}

func TestColourer_Tokens_a_lexer_blocked_past_the_limit_is_left_and_gives_nothing(t *testing.T) {
	// Past docket's 1 second, so that a Colourer keeping to that gives up too
	// soon.
	const limit = 1500 * time.Millisecond
	c, _ := newBlocked(t, 1, limit)

	start := time.Now()
	got := c.Tokens("a.py", "a")
	elapsed := time.Since(start)

	require.Nil(t, got, "expected no tokens from a blocked lexer")
	require.GreaterOrEqual(t, elapsed, limit, "expected Tokens to wait out its limit of %v", limit)
	require.LessOrEqual(t, elapsed, limit+time.Second, "expected Tokens to give up at about %v", limit)
}

func TestColourer_Tokens_files_given_up_on_still_count_among_the_four_lexed_at_once(t *testing.T) {
	c, lexer := newBlocked(t, 4, time.Second)
	giveUpOnFiles(t, c, lexer, 4)

	got := c.Tokens("a.py", "a")

	require.Equal(t, []highlight.Token(nil), got, "expected no tokens with four files still being lexed")
	require.Empty(t, lexer.entered, "expected the fifth file not to be lexed")
}

func TestColourer_Close_leaves_a_file_asked_for_afterwards_plain(t *testing.T) {
	c := filecolour.New(highlight.Listed, time.Minute)

	c.Close()

	require.Equal(t, []highlight.Token(nil), c.Tokens("a.go", "func main() {}"), "expected no tokens after Close")
}
