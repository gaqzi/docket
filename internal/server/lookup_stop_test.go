// Black-box budget: this is not a new scenario. It proves that the line a prefix
// lookup writes to stderr is still written once docket has been told it is
// stopping, which silences a request's lines, and which only a running server
// shows.

package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_Stopping_still_prints_a_lookup_whose_bd_fails_without_a_word(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b := startBeadWithLimit(t, "", stderr, heldBdLimit)
	bare := b.project("bare", "")
	b.write(bare, ".prefixfail", "")
	b.write(bare, ".holdprefix", "")
	b.ask("s1", bare)
	// The board's load starts the lookup.
	b.prefixes()
	awaitCount(t, 1, "prefix lookups", func() (int, error) {
		calls, err := b.tryCalls()
		return len(callsOfKind(calls, lookupCall)), err
	})
	b.stopping()

	require.NoError(t, os.Remove(filepath.Join(bare, ".holdprefix")), "setup: let the lookup's bd run on")

	// Awaited before Close, which ends a lookup still running without a line.
	awaitCount(t, 1, "lines on stderr", func() (int, error) { return strings.Count(stderr.String(), "\n"), nil })
	require.Equal(t, "bd config get issue_prefix in "+bare+": exit status 1\n", stderr.String(), "expected the failed lookup on stderr")
}
