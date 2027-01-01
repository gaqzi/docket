package main

// This test is in package main to run docket through run, in process, where a
// stand-in bd can be put first on PATH.

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/clock"
	"docket/internal/testsetup"
)

func TestRun_on_cancel_ends_a_bd_lookup_that_never_answers_before_it_returns(t *testing.T) {
	bin, project := t.TempDir(), t.TempDir()
	runs := filepath.Join(bin, "runs")
	// Only the prefix lookup is held and recorded: the cost look at start asks bd
	// for the project's beads too, when it comes after the ask.
	script := "#!/bin/sh\nif [ \"$1\" != config ]; then echo '[]'; exit 0; fi\necho $$ >> '" + runs + "'\nexec sleep 30\n"
	testsetup.WriteScript(t, filepath.Join(bin, "bd"), script)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-sessions", t.TempDir())
	base := "http://127.0.0.1:" + r.waitForPort(t)
	postAsk(t, base, "s1", project)
	require.Equal(t, http.StatusOK, getAnswer(t.Context(), base+"/api/snapshot").status, "expected the board to be served")
	t.Cleanup(func() { killPids(t, runs) })
	awaitText(t, runs, "expected the board request to start bd")
	raw, err := os.ReadFile(runs)
	require.NoError(t, err, "expected to read the process id of bd")
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err, "expected the process id of bd, got %q", raw)

	stopping := clock.System{}.Start()
	err = r.stop(t)
	took := clock.System{}.Since(stopping)

	require.NoError(t, err, "expected run to return nil on cancel")
	require.Less(t, took, 2*time.Second, "expected run to return within 2s of the cancel")
	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected the bd process to have ended when run returned")
	require.Len(t, r.stderr.lines(), 1, "expected only the start-up line on stderr, got %q", r.stderr)
}

// killPids kills what is left of the processes whose ids the files hold.
func killPids(t *testing.T, paths ...string) {
	t.Helper()
	var errs []error
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("read the process ids in %s: %w", path, err))
		}
		for field := range strings.FieldsSeq(string(raw)) {
			pid, err := strconv.Atoi(field)
			if err != nil {
				errs = append(errs, fmt.Errorf("a process id in %s: %w", path, err))
				continue
			}
			_ = syscall.Kill(pid, syscall.SIGKILL) //nolint:errcheck // the process may have ended already (agreed cleanup-failure-dropped)
		}
	}
	require.NoError(t, errors.Join(errs...), "cleanup: expected to read every process id")
}

// awaitText waits until the file holds something. A file that is there and
// cannot be read ends the wait at once.
func awaitText(t *testing.T, path, message string) {
	t.Helper()
	var last testsetup.LastSeen
	var failed error
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			last.Set("%v", err)
			return false
		}
		last.Set("%q", raw)
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		failed = err
		return err != nil || len(raw) > 0
	}, 3*time.Second, 10*time.Millisecond, "%s, last read %v", message, &last)
	require.NoError(t, failed, message)
}
