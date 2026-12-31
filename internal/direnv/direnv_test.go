// What the stand-in direnv alone can show: an .envrc that prints or hangs as a
// test needs.

package direnv_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/direnv"
	"docket/internal/testsetup"
)

// allowedStandIn is the stand-in direnv and a folder whose .envrc, holding
// text, it allows.
func allowedStandIn(t *testing.T, text string) (program direnv.Program, dir string) {
	t.Helper()
	dir = folder(t, text)
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc.allowed"), text)
	return direnv.Program{Path: testsetup.LinkStandInDirenv(t, t.TempDir())}, dir
}

func TestProgram_keeps_the_end_of_what_a_failed_load_printed_without_colours(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, envrc, want string }{
		{"20 lines", "seq -f 'line %g' 1 20 >&2\nexit 1\n",
			"line 1\nline 2\nline 3\nline 4\nline 5\nline 6\nline 7\nline 8\nline 9\nline 10\nline 11\nline 12\nline 13\nline 14\nline 15\nline 16\nline 17\nline 18\nline 19\nline 20"},
		{"21 lines", "seq -f 'line %g' 1 21 >&2\nexit 1\n",
			"line 2\nline 3\nline 4\nline 5\nline 6\nline 7\nline 8\nline 9\nline 10\nline 11\nline 12\nline 13\nline 14\nline 15\nline 16\nline 17\nline 18\nline 19\nline 20\nline 21"},
		{"colour codes", "printf '\\033[1;31mred\\033[0m plain\\n\\033[Knext\\n' >&2\nexit 1\n", "red plain\nnext"},
		{"lines on stdout and stderr", "echo out\necho err >&2\nexit 1\n", "out\nerr"},
		{"nothing printed, which leaves how direnv ended", "exit 3\n", "exit status 3"},
		{"direnv killed", "kill -9 $$\n", "signal: killed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			program, dir := allowedStandIn(t, c.envrc)

			_, err := program.Within(t.Context(), dir, printing)

			failed, ok := errors.AsType[*direnv.LoadError](err)
			require.True(t, ok, "expected a LoadError, got %v", err)
			require.Equal(t, c.want, failed.Printed, "expected the end of what was printed")
		})
	}
}

func TestProgram_says_that_it_could_not_check_when_its_context_ends_during_the_load(t *testing.T) {
	t.Parallel()
	program, dir := allowedStandIn(t, "touch began\nsleep 60\n")
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	tooSlow := errors.New("too slow")
	var watcher sync.WaitGroup
	defer watcher.Wait()
	watcher.Go(func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(filepath.Join(dir, "began")); err == nil {
				cancel(tooSlow)
			}
			<-time.After(10 * time.Millisecond)
		}
	})

	_, err := program.Within(ctx, dir, printing)

	require.ErrorIs(t, err, tooSlow, "expected why the context ended")
	_, didNotLoad := errors.AsType[*direnv.LoadError](err)
	require.False(t, didNotLoad, "expected no LoadError")
}
