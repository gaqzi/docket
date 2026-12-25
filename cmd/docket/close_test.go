package main

// This test is in package main to run docket through run, in process, where a
// stand-in bd and git can be put first on PATH.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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
	script := "#!/bin/sh\necho $$ >> '" + runs + "'\nexec sleep 30\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o755), "expected to write the stand-in bd")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-sessions", t.TempDir())
	base := "http://127.0.0.1:" + r.waitForPort(t)
	postAsk(t, base, "s1", project)
	require.Equal(t, http.StatusOK, getAnswer(t.Context(), base+"/api/board").status, "expected the board to be served")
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

func TestRun_on_cancel_leaves_no_line_for_a_file_request_still_waiting_on_git(t *testing.T) {
	bin, project, sessions := t.TempDir(), t.TempDir(), t.TempDir()
	bds, children, gits := filepath.Join(bin, "bds"), filepath.Join(bin, "children"), filepath.Join(bin, "gits")
	// bd leaves a child holding its output, so the stop takes long enough for
	// the file request's handler to end within it. Job control gives the child a
	// process group of its own, which ending bd does not reach.
	bd := "#!/bin/sh\nbash -c 'set -m; sleep 30 & echo $! >> \"$0\"; echo \"$1\" >> \"$2\"; wait' '" + children + "' $$ '" + bds + "' &\nexec sleep 30\n"
	git := "#!/bin/sh\necho $$ >> '" + gits + "'\nexec sleep 30\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "bd"), []byte(bd), 0o755), "expected to write the stand-in bd")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "git"), []byte(git), 0o755), "expected to write the stand-in git")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	require.NoError(t, os.WriteFile(filepath.Join(project, "notes.txt"), []byte("notes"), 0o644), "expected to write the file")
	session, err := json.Marshal(map[string]string{"sessionId": "s1", "cwd": project})
	require.NoError(t, err, "expected the session file to marshal")
	require.NoError(t, os.WriteFile(filepath.Join(sessions, "1.json"), session, 0o644), "expected to write the session file")
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	var requests sync.WaitGroup
	// Registered before docket starts, so these run after docket has stopped.
	t.Cleanup(requests.Wait)
	t.Cleanup(func() { killPids(t, bds, children, gits) })
	stderr := &syncBuffer{}
	r := launch(t, stderr, func(ctx context.Context) error {
		return run(ctx, []string{"-listen", "127.0.0.1", "-port", "0", "-sessions", sessions, "-log", logFile}, loopbackOnly, noNames, stderr)
	})
	base := "http://127.0.0.1:" + r.waitForPort(t)
	postAsk(t, base, "s1", project)
	require.Equal(t, http.StatusOK, getAnswer(t.Context(), base+"/api/board").status, "expected the board to be served")
	awaitText(t, bds, "expected the board request to start bd")
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/files?session=s1&path=notes.txt", nil)
	require.NoError(t, err, "expected a request for the file")
	req.Header.Set("Docket-Page", "p1")
	requests.Go(func() { t.Log("the file request got", doAnswer(req)) })
	awaitText(t, gits, "expected the file request to start git")
	before := readLog(t, logFile)

	stopErr := r.stop(t)

	// The stop cut the file request off, so it ends.
	requests.Wait()
	require.NoError(t, stopErr, "expected run to return nil on cancel")
	require.Equal(t, before, readLog(t, logFile), "expected no line logged by the stop")
	require.Len(t, stderr.lines(), 1, "expected only the start-up line on stderr, got %q", stderr)
}

// readLog is the log as written.
func readLog(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err, "expected to read the log")
	return string(raw)
}
