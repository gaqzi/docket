// A write docket cannot complete, to stderr or to a response, is ignored and
// docket goes on: a case for each write that has work after it, and for each
// way of writing a response. That start-up lines are written the same way is
// tested in cmd/docket.

package server_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

// closedStderr fails every write and counts them.
type closedStderr struct{ writes atomic.Int64 }

func (c *closedStderr) Write([]byte) (int, error) {
	c.writes.Add(1)
	return 0, errors.New("stderr is closed")
}

// startDeaf starts a server over an empty log whose stderr lines go to stderr.
func startDeaf(t *testing.T, stderr *closedStderr, sessions string, git server.Git) *env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(fl, &testClock{}, docketURL, reports, pathBd, git, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), server.WithSessionsDir(sessions), server.WithStderr(stderr))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	return &env{t: t, path: path, reports: reports, log: fl, srv: srv}
}

// recordOfDk9 is a sessions folder with a live session whose working record of
// unit dk-9 ends with the extra lines.
func recordOfDk9(t *testing.T, extra string) string {
	t.Helper()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-9"),
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/docket\ntitle: Style guide\n"+liveRecord+extra)
	return sessions
}

// readOnly takes the write permission of the folder until the test ends.
func readOnly(t *testing.T, folder string) {
	t.Helper()
	require.NoError(t, os.Chmod(folder, 0o500), "expected %s to be made read-only", folder)
	writableAtEnd(t, folder)
}

// readOnlyHook is readOnly as a hook of the log, which runs on docket's handler
// goroutine.
func readOnlyHook(t *testing.T, folder string) func() {
	t.Helper()
	return func() {
		t.Helper()
		if err := os.Chmod(folder, 0o500); err != nil {
			t.Errorf("expected %s to be made read-only: %v", folder, err)
			return
		}
		writableAtEnd(t, folder)
	}
}

// writableAtEnd gives the folder its write permission back when the test ends.
func writableAtEnd(t *testing.T, folder string) {
	t.Helper()
	t.Cleanup(func() {
		require.NoError(t, os.Chmod(folder, 0o700), "expected %s to be writable again", folder)
	})
}

// deadlineRefused is a recorder of a connection that takes no write deadline
// and says so with an error other than http.ErrNotSupported.
type deadlineRefused struct{ *httptest.ResponseRecorder }

func (deadlineRefused) SetWriteDeadline(time.Time) error { return errors.New("connection is gone") }

// openFileOfAStoppedSession asks docket, over a connection that takes no write
// deadline, for a file of a session that is not running.
func openFileOfAStoppedSession(t *testing.T, stderr *closedStderr) reply {
	t.Helper()
	e := startDeaf(t, stderr, "", pathGit)
	e.post("s1", "story-1", "Which port?")
	req := httptest.NewRequestWithContext(t.Context(), "GET", "http://"+ownAddress(e.srv)+filesURL("s1", "cart.go"), nil)
	req.Header.Set("Docket-Page", "p1")
	got := httptest.NewRecorder()
	e.srv.Config.Handler.ServeHTTP(deadlineRefused{got}, req)
	return reply{status: got.Code, body: got.Body.String()}
}

// openFileWithNoGit reads a file of a running session where git cannot be run.
func openFileWithNoGit(t *testing.T, stderr *closedStderr) reply {
	t.Helper()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeFile(t, filepath.Join(cwd, "cart.go"), "package cart\n")
	e := startDeaf(t, stderr, sessions, server.Git{Path: filepath.Join(cwd, "no-git"), Limit: 5 * time.Second})
	got := e.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project = "s-live", cwd }))
	require.Equal(t, 200, got.status, "expected the ask to be posted, got %s", got.body)
	return e.do("GET", filesURL("s-live", "cart.go"), "p1", "")
}

func TestServer_answers_as_it_would_have_when_a_write_to_stderr_fails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		act    func(t *testing.T, stderr *closedStderr) reply
		status int
		body   string
	}{
		{"a record line with no colon", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			return startDeaf(t, stderr, recordOfDk9(t, "no colon here\n"), pathGit).board()
		}, 200, `"unit":"dk-9"`},
		{"a unit's status that cannot be logged", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			e := startDeaf(t, stderr, recordOfDk9(t, ""), pathGit)
			e.log.fail = true
			return e.board()
		}, 200, `"unit":"dk-9"`},
		{"a failure whose cause is only for stderr", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			e := startDeaf(t, stderr, "", pathGit)
			writeFile(t, e.reports, "a file where the folder belongs")
			return e.fileReport(text("look"), page(pageJSON))
		}, 500, `{"error":"cannot create the reports folder"}`},
		{"a report folder that already exists", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			e := startDeaf(t, stderr, "", pathGit)
			require.NoError(t, os.MkdirAll(filepath.Join(e.reports, "r1"), 0o700), "expected the earlier folder to be made")
			return e.fileReport(text("look"), page(pageJSON))
		}, 200, `{"id":"r1"}`},
		{"a report's seq that cannot be written", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			e := startDeaf(t, stderr, "", pathGit)
			e.log.onAppend = readOnlyHook(t, filepath.Join(e.reports, "r1"))
			return e.fileReport(text("look"), page(pageJSON))
		}, 200, `{"id":"r1"}`},
		{"a folder of an unrecorded report that cannot be removed", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			e := startDeaf(t, stderr, "", pathGit)
			e.log.fail = true
			e.log.onFail = readOnlyHook(t, e.reports)
			return e.fileReport(text("look"), page(pageJSON))
		}, 500, `{"error":"cannot write the log: disk full"}`},
		{"a write deadline that cannot be set", openFileOfAStoppedSession, 403, `{"error":"s1 is not running in /work/shop"}`},
		{"a git that cannot be run", openFileWithNoGit, 502, `{"error":"git could not list the files in `},
		{"a bd that fails with nothing to say", func(t *testing.T, stderr *closedStderr) reply {
			t.Helper()
			b := startBeadWithStderr(t, "", stderr)
			shop := b.project("shop", "sh")
			b.write(shop, ".fail", "")
			b.ask("s1", shop)
			b.awaitPrefixes("sh")
			return b.show("sh-12", shop)
		}, 502, `{"error":"bd show --json -- sh-12 failed: exit status 1"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &closedStderr{}

			got := tt.act(t, stderr)

			require.Equal(t, tt.status, got.status, "expected the status of a request whose stderr line is lost, got body %s", got.body)
			require.Contains(t, got.body, tt.body, "expected the answer of a request whose stderr line is lost")
			require.Positive(t, stderr.writes.Load(), "expected a write to stderr to have been tried")
		})
	}
}

func TestServer_goes_on_sending_to_a_device_when_a_failed_send_cannot_be_written_to_stderr(t *testing.T) {
	t.Parallel()
	stderr := &closedStderr{}
	e, p := notifying(t, withStderr(stderr))
	phone := p.device(t, "phone")
	p.answer(phone, http.StatusInternalServerError)
	e.turnOn("p1:1", phone)
	e.ask("s1", "story-1", "Which port?")
	p.await(t)
	require.Eventually(t, func() bool { return stderr.writes.Load() > 0 }, 5*time.Second, 10*time.Millisecond, "expected the failed send to be written to stderr")

	e.ask("s1", "story-1", "Which host?")

	require.Equal(t, phone.path, p.await(t).path, "expected the next ask to be sent to the device")
}

// hungUp is the response of a client that has gone: every write fails.
type hungUp struct {
	header   http.Header
	statuses []int
	writes   int
}

func (h *hungUp) Header() http.Header { return h.header }

func (h *hungUp) WriteHeader(status int) { h.statuses = append(h.statuses, status) }

func (h *hungUp) Write([]byte) (int, error) {
	h.writes++
	return 0, errors.New("connection reset")
}

func TestServer_ignores_a_failed_write_of_a_response(t *testing.T) {
	t.Parallel()
	asks := string(mustJSON(okCall(okAsk("Which host?"))))
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		statuses []int
	}{
		{"the board's shell", "GET", "/", "", nil},
		{"the style guide's shell", "GET", "/_internal/style-guide/", "", nil},
		{"the app", "GET", "/app.js", "", nil},
		{"the stylesheet", "GET", "/style.css", "", nil},
		{"the manifest", "GET", "/manifest.webmanifest", "", nil},
		{"the service worker", "GET", "/sw.js", "", nil},
		{"an icon", "GET", "/icon-180.png", "", nil},
		{"the board", "GET", "/api/snapshot", "", []int{200}},
		{"the metrics", "GET", "/metrics", "", nil},
		{"a file's text", "GET", filesURL("s1", "web/cart.go"), "", []int{200}},
		{"a change's reply", "POST", "/api/asks", asks, []int{200}},
		{"an error", "GET", "/api/reports/r9", "", []int{404}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.go", cartText)
			f.ask("s1", shop)
			req := httptest.NewRequestWithContext(t.Context(), tt.method, "http://"+ownAddress(f.srv)+tt.path, strings.NewReader(tt.body))
			req.Header.Set("Docket-Page", "p1")
			req.Header.Set("Content-Type", "application/json")
			got := &hungUp{header: http.Header{}}

			f.srv.Config.Handler.ServeHTTP(got, req)

			require.Equal(t, 1, got.writes, "expected one write of the response, not tried again")
			require.Equal(t, tt.statuses, got.statuses, "expected the status the client would have got, and no other after it")
			require.Empty(t, f.stderr.String(), "expected nothing on stderr for a client that has gone")
		})
	}
}
