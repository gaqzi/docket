// The line on stderr for a folder the server cannot read. Which failures to list
// a folder are handed back is a rule of internal/work and, for the sessions
// folder, of internal/sessionfile; these tests hold that each read the server
// makes writes the line, once in each run.

package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

// lockFolder makes the folder, when it is not there, and leaves it with mode 000
// until the test ends.
func lockFolder(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755), "setup: make %s", dir)
	require.NoError(t, os.Chmod(dir, 0o000), "setup: lock %s", dir)
	t.Cleanup(func() { require.NoError(t, os.Chmod(dir, 0o755), "cleanup: unlock %s", dir) })
}

// lockHook leaves the folder with mode 000 from the hook's first call until the
// test ends.
func lockHook(t *testing.T, dir string) func() {
	t.Helper()
	t.Cleanup(func() { require.NoError(t, os.Chmod(dir, 0o755), "cleanup: unlock %s", dir) })
	return func() {
		t.Helper()
		if err := os.Chmod(dir, 0o000); err != nil {
			t.Errorf("expected %s to be locked: %v", dir, err)
		}
	}
}

// Each row also loads the board again after the next scan.
func TestServer_names_a_folder_the_board_cannot_read_once_however_often_it_scans(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// sessions and locked are folders under the test's root; shown is
		// locked as the line writes it.
		sessions string
		locked   string
		shown    string
	}{
		{"the sessions folder", "sessions", "sessions", "sessions"},
		{"a project's worktrees folder", "sessions", "shop/.claude/worktrees", "shop/.claude/worktrees"},
		{"a folder with control characters in its path", "sessions\n\x1b[31m", "sessions\n\x1b[31m", `sessions\n\x1b[31m`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			sessions, cwd := filepath.Join(root, tt.sessions), filepath.Join(root, "shop")
			require.NoError(t, os.Mkdir(sessions, 0o755), "setup: make the sessions folder")
			liveSession(t, sessions, cwd)
			lockFolder(t, filepath.Join(root, tt.locked))
			stderr, clk := &syncBuffer{}, &testClock{}
			srv, _ := startClocked(t, clk, sessions, stderr)

			boardUnits(t, srv)
			clk.advance(pastScanAge)
			boardUnits(t, srv)

			want := "cannot read folder " + root + "/" + tt.shown + ": permission denied\n"
			require.Equal(t, want, stderr.String(), "expected the folder named once")
		})
	}
}

func TestServer_names_no_folder_a_project_does_not_have(t *testing.T) {
	t.Parallel()
	sessions, stderr := t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, t.TempDir())
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	require.Empty(t, stderr.String(), "expected no folder named")
}

// The sessions folder can be read when the board scans it, and no longer when
// the server then looks for sessions that are gone.
func TestServer_names_a_sessions_folder_locked_between_the_scan_and_the_gone_session_check(t *testing.T) {
	t.Parallel()
	sessions, cwd, stderr := t.TempDir(), t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-9"), unitRecord("dk-9", cwd, "standing: working\n"))
	srv, fl := startWithSessionsAndStderr(t, sessions, stderr)
	// The scan logs the unit's status, after it has read the folders.
	fl.onAppend = lockHook(t, sessions)

	boardUnits(t, srv)

	require.Equal(t, "cannot read folder "+sessions+": permission denied\n", stderr.String(), "expected the folder named")
}

func TestServer_names_an_unreadable_folder_again_after_a_restart(t *testing.T) {
	t.Parallel()
	sessions := filepath.Join(t.TempDir(), "sessions")
	lockFolder(t, sessions)
	stderr := &syncBuffer{}
	first, _ := startWithSessionsAndStderr(t, sessions, stderr)
	boardUnits(t, first)
	first.Close()
	second, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, second)

	line := "cannot read folder " + sessions + ": permission denied\n"
	require.Equal(t, line+line, stderr.String(), "expected the folder named once in each run")
}

func TestServer_names_a_folder_it_cannot_read_when_it_starts(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-9"), unitRecord("dk-9", cwd, "standing: working\n"))
	path := filepath.Join(t.TempDir(), "log.jsonl")
	before, _ := startOnLog(t, path, sessions)
	boardUnits(t, before)
	before.Close()
	lockFolder(t, filepath.Join(cwd, ".dispatch"))
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	stderr := &syncBuffer{}

	h, err := server.New(l, &testClock{}, docketURL, filepath.Join(t.TempDir(), "reports"), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithSessionsDir(sessions), server.WithStderr(stderr))

	require.NoError(t, err, "expected the server to start")
	t.Cleanup(h.Close)
	require.Equal(t, "cannot read folder "+cwd+"/.dispatch: permission denied\n", stderr.String(), "expected the folder named at start")
}

func TestServer_names_a_folder_first_found_when_a_file_is_opened_and_not_again_at_the_board(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	f.askWithoutFile("s1", f.plainProject("shop"))
	lockFolder(t, f.sessions)

	got := f.open("s1", "README.md")
	atOpen := f.stderr.String()
	f.visible()

	want := "cannot read folder " + f.sessions + ": permission denied\n"
	require.Equal(t, 403, got.status, "expected the file refused as before, got %s", got.body)
	require.Equal(t, want, atOpen, "expected the folder named when the file was asked")
	require.Equal(t, want, f.stderr.String(), "expected the board not to name it again")
}

// openAndLoadAtOnce asks n times for s1's README.md and n times for the board,
// all at once, and returns the statuses, the files' first.
func openAndLoadAtOnce(f *fileEnv, n int) []int {
	f.t.Helper()
	opens := f.openSeveral(n, "s1", "README.md")
	loads := make([]int, n)
	var wg sync.WaitGroup
	for i := range loads {
		wg.Go(func() {
			got, err := f.tryExec(request{method: "GET", path: "/api/snapshot"})
			if err != nil {
				got.status = -1
			}
			loads[i] = got.status
		})
	}
	var statuses []int
	for _, status := range opens {
		statuses = append(statuses, <-status)
	}
	wg.Wait()
	return append(statuses, loads...)
}

func TestServer_names_an_unreadable_folder_once_for_requests_at_the_same_time(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	f.askWithoutFile("s1", f.plainProject("shop"))
	lockFolder(t, f.sessions)

	got := openAndLoadAtOnce(f, 4)

	require.Equal(t, []int{403, 403, 403, 403, 200, 200, 200, 200}, got, "expected every request answered")
	require.Equal(t, "cannot read folder "+f.sessions+": permission denied\n", f.stderr.String(), "expected the folder named once")
}

func TestServer_names_a_sessions_folder_it_cannot_read_when_a_session_posts_its_state(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// before is posted while the folder can still be read.
		before func(e *env)
	}{
		{"a new state", func(*env) {}},
		{"the state the session already has", func(e *env) {
			e.t.Helper()
			e.requireOK(e.state("s1", askedRed))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions, stderr := t.TempDir(), &syncBuffer{}
			e := freshDaily(t, server.WithSessionsDir(sessions), server.WithStderr(stderr))
			tt.before(e)
			lockFolder(t, sessions)

			e.requireOK(e.state("s1", askedRed))

			require.Equal(t, "cannot read folder "+sessions+": permission denied\n", stderr.String(), "expected the folder named")
		})
	}
}

func TestServer_names_a_folder_it_cannot_read_as_a_new_log_file_starts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// before runs while every folder can still be read.
		before func(e *env)
		locked string
	}{
		{"the sessions, read again after the board has scanned", func(e *env) {
			e.t.Helper()
			e.visible()
		}, "sessions"},
		{"a project, scanned before any board is loaded", func(*env) {}, "shop/.dispatch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			sessions := filepath.Join(root, "sessions")
			require.NoError(t, os.Mkdir(sessions, 0o755), "setup: make the sessions folder")
			liveSession(t, sessions, filepath.Join(root, "shop"))
			stderr := &syncBuffer{}
			e := freshDaily(t, server.WithSessionsDir(sessions), server.WithStderr(stderr))
			e.trigger()
			tt.before(e)
			lockFolder(t, filepath.Join(root, tt.locked))

			e.startNewFile()

			require.Equal(t, "cannot read folder "+root+"/"+tt.locked+": permission denied\n", stderr.String(), "expected the folder named")
		})
	}
}

// stuckWriter is a stderr that takes nothing until release is closed, telling
// entered when it is first written to.
type stuckWriter struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *stuckWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.entered) })
	<-w.release
	return len(p), nil
}

// requireWriting waits until the writer is written to.
func requireWriting(t *testing.T, w *stuckWriter) {
	t.Helper()
	select {
	case <-w.entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "expected the board request to write to stderr")
	}
}

// turnOff posts that docket is off in s9, which needs the server's lock and
// reads no folder.
func turnOff(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/sessions/s9/off", strings.NewReader(`{}`))
	require.NoError(t, err, "expected the request to be made")
	req.Header.Set("Content-Type", "application/json")
	res, err := srv.Client().Do(req)
	require.NoError(t, err, "expected the request answered while stderr is stuck")
	defer func() { _ = res.Body.Close() }()
	return res.StatusCode
}

// The scan reads the sessions folder more than once.
func TestBoard_answers_other_requests_while_its_line_for_an_unreadable_folder_is_stuck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sessions := filepath.Join(root, "sessions")
	require.NoError(t, os.Mkdir(sessions, 0o755), "setup: make the sessions folder")
	liveSession(t, sessions, filepath.Join(root, "shop"))
	lockFolder(t, sessions)
	stderr := &stuckWriter{entered: make(chan struct{}), release: make(chan struct{})}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)
	// Registered after the server's cleanups, so it runs before them.
	release := sync.OnceFunc(func() { close(stderr.release) })
	t.Cleanup(release)
	loaded := make(chan error, 1)
	var group sync.WaitGroup
	group.Go(func() {
		res, err := srv.Client().Get(srv.URL + "/api/snapshot")
		if err == nil {
			err = res.Body.Close()
		}
		loaded <- err
	})
	requireWriting(t, stderr)

	got := turnOff(t, srv)
	release()
	group.Wait()

	require.Equal(t, 200, got, "expected the other request answered")
	require.NoError(t, <-loaded, "expected the board answered once stderr takes the line")
}
