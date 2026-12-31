package main

// These tests are in package main for the helpers that the tests running docket
// through run share with it. The test here runs the built binary, which gets
// its own PATH with a stand-in bd and git first, so it can run in parallel.

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/clock"
	"docket/internal/testsetup"
)

// A show of bd and every run of git outlast any limit the test accepts.
const (
	slowBd = `#!/bin/sh
if [ "$1" = config ]; then echo sh; exit 0; fi
exec sleep 30
`
	slowGit = `#!/bin/sh
exec sleep 30
`
)

type httpAnswer struct {
	status int
	body   string
}

// doAnswer sends req; a request that fails is answered with status 0 and the
// failure.
func doAnswer(req *http.Request) httpAnswer {
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return httpAnswer{0, err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return httpAnswer{0, err.Error()}
	}
	return httpAnswer{res.StatusCode, strings.TrimSpace(string(body))}
}

// getAnswer is doAnswer of a GET of url.
func getAnswer(ctx context.Context, url string) httpAnswer {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return httpAnswer{0, err.Error()}
	}
	return doAnswer(req)
}

// timedAnswer is an answer and how long its request took.
type timedAnswer struct {
	httpAnswer

	took time.Duration
}

// timeAnswer runs ask and measures it.
func timeAnswer(ask func() httpAnswer) timedAnswer {
	start := clock.System{}.Start()
	got := ask()
	return timedAnswer{got, clock.System{}.Since(start)}
}

// postAsk puts a session of the project on the board of docket at base.
func postAsk(t *testing.T, base, session, project string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"session": session, "project": project, "source": "story-1", "kind": "story", "briefing": "b",
		"asks": []map[string]any{{"question": "Q?", "options": []string{"a", "b"}, "recommendation": "a", "why": "w"}}})
	require.NoError(t, err, "expected the ask to marshal")
	res, err := http.Post(base+"/api/asks", "application/json", strings.NewReader(string(body)))
	require.NoError(t, err, "expected the ask to be answered")
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode, "expected the ask of session %s to be posted", session)
}

// awaitPrefix waits until the board of docket at base lists the prefix. An
// answer that is not a 200 with JSON ends the wait at once.
func awaitPrefix(t *testing.T, base, prefix string) {
	t.Helper()
	var last testsetup.LastSeen
	var failed error
	require.Eventually(t, func() bool {
		var board struct {
			Prefixes []string `json:"prefixes"`
		}
		got := getAnswer(t.Context(), base+"/api/snapshot")
		last.Set("%d %s", got.status, got.body)
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		if got.status != http.StatusOK {
			failed = fmt.Errorf("expected status 200, got %d %.200q", got.status, got.body)
			return true
		}
		if err := json.Unmarshal([]byte(got.body), &board); err != nil {
			failed = fmt.Errorf("expected a JSON board, got %.200q: %w", got.body, err)
			return true
		}
		return slices.Contains(board.Prefixes, prefix)
	}, 5*time.Second, 20*time.Millisecond, "expected the board to list the prefix %s, last got %v", prefix, &last)
	require.NoError(t, failed, "expected the board to be read for the prefix %s", prefix)
}

func TestDocket_ends_a_bd_run_and_a_git_run_after_5_seconds(t *testing.T) {
	t.Parallel()
	bin, project, sessions, workspace := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	testsetup.WriteScript(t, filepath.Join(bin, "bd"), slowBd)
	testsetup.WriteScript(t, filepath.Join(bin, "git"), slowGit)
	require.NoError(t, os.WriteFile(filepath.Join(project, "notes.txt"), []byte("notes"), 0o644), "expected to write the file")
	session, err := json.Marshal(map[string]string{"sessionId": "s1", "cwd": project})
	require.NoError(t, err, "expected the session file to marshal")
	require.NoError(t, os.WriteFile(filepath.Join(sessions, "1.json"), session, 0o644), "expected to write the session file")
	var requests sync.WaitGroup
	// Registered before docket starts, so it runs after docket has stopped.
	t.Cleanup(requests.Wait)
	stderr := &syncBuffer{}
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	args := testsetup.DocketArgs(t, "-listen", "127.0.0.1", "-port", "0", "-sessions", sessions, "-workspace", workspace, "-log", logFile)
	r := launch(t, stderr, func(ctx context.Context) error {
		cmd := exec.CommandContext(ctx, os.Getenv("DOCKET_TEST_BINARY"), args...)
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		cmd.Stderr = stderr
		// As a Ctrl-C, so docket ends what it runs before it exits.
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
		return cmd.Run()
	})
	base := "http://127.0.0.1:" + r.waitForPort(t)
	postAsk(t, base, "s1", project)
	awaitPrefix(t, base, "sh")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	// One place for the one send of each, so neither send blocks.
	bead, file := make(chan timedAnswer, 1), make(chan timedAnswer, 1)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/files?session=s1&path=notes.txt", nil)
	require.NoError(t, err, "expected a request for the file")
	req.Header.Set("Docket-Page", "p1")

	requests.Go(func() {
		bead <- timeAnswer(func() httpAnswer { return getAnswer(ctx, base+"/api/beads/sh-12?project="+url.QueryEscape(project)) })
	})
	requests.Go(func() { file <- timeAnswer(func() httpAnswer { return doAnswer(req) }) })
	// ctx ends a request that docket never answers.
	requests.Wait()

	gotBead, gotFile := <-bead, <-file
	require.Equal(t, httpAnswer{http.StatusBadGateway, `{"error":"bd did not answer in time"}`}, gotBead.httpAnswer, "expected this answer for the bead")
	require.Equal(t, httpAnswer{http.StatusBadGateway, `{"error":"git did not answer in time"}`}, gotFile.httpAnswer, "expected this answer for the file")
	require.GreaterOrEqual(t, gotBead.took, 5*time.Second, "expected the bd run not to be ended before 5s")
	require.Less(t, gotBead.took, 6*time.Second, "expected the bd run to be ended within 6s")
	require.GreaterOrEqual(t, gotFile.took, 5*time.Second, "expected the git run not to be ended before 5s")
	require.Less(t, gotFile.took, 6*time.Second, "expected the git run to be ended within 6s")
}
