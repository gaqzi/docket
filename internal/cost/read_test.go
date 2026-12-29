// A transcript or meta file that is not a regular file: it is refused by name,
// and nothing waits for it.

package cost_test

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

// makePipe puts a named pipe at path, in place of the file there.
func makePipe(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.Remove(path), "setup: remove the file")
	require.NoError(t, syscall.Mkfifo(path, 0o600), "setup: make the named pipe")
}

// endsDespite runs read off the test's goroutine and fails the test when it has
// not returned within a few seconds, as when it waits for a writer of the pipe.
func endsDespite(t *testing.T, pipe string, read func()) {
	t.Helper()
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		defer close(done)
		read()
	})
	t.Cleanup(func() {
		// A writer that comes and goes ends a read still waiting. It cannot be
		// opened when nothing waits.
		if writer, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			require.NoError(t, writer.Close(), "cleanup: close the pipe")
		}
		group.Wait()
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "expected the read to end, it waits on the named pipe "+pipe)
	}
}

func TestLine_names_the_transcript_that_is_a_named_pipe(t *testing.T) {
	dir := write(t, session(worktree+"al-1-cost", "s1"))
	pipe := filepath.Join(dir, worktree+"al-1-cost/s1.jsonl")
	makePipe(t, pipe)
	found, err := cost.Find(dir, root, []cost.Bead{bead("al-1")})
	require.NoError(t, err, "expected Find to read no transcript")

	var got error
	endsDespite(t, pipe, func() { _, _, _, got = found.Line("al-1", time.Time{}) })

	require.ErrorContains(t, got, pipe, "expected Line to name the file")
}

func TestLine_fails_only_for_the_bead_of_a_meta_file_that_is_a_named_pipe(t *testing.T) {
	broken := worktree + "al-1-cost/s1"
	dir := write(t, files(
		agent(broken, "a1", "Build al-1", ""),
		session(worktree+"al-2-cost", "s2"),
	))
	pipe := filepath.Join(dir, broken, "subagents", "agent-a1.meta.json")
	makePipe(t, pipe)

	var findErr, brokenErr, otherErr error
	endsDespite(t, pipe, func() {
		var found *cost.Transcripts
		found, findErr = cost.Find(dir, root, []cost.Bead{bead("al-1"), bead("al-2")})
		if findErr != nil {
			return
		}
		_, _, _, brokenErr = found.Line("al-1", time.Time{})
		_, _, _, otherErr = found.Line("al-2", time.Time{})
	})

	require.NoError(t, findErr, "expected Find to go on past the meta file")
	require.ErrorContains(t, brokenErr, pipe, "expected the line of al-1 to fail, naming the file")
	require.NoError(t, otherErr, "expected the line of al-2 as it was")
}
