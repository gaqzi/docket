// What a request leaves behind once the server has been told that it is
// stopping and its connections are cut: no log line and nothing on stderr. A
// request whose reader broke it off before the stop is logged and printed as
// ever.

package server_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// watchedFiles is a server with the stand-in git that tells when a file request
// or a report upload has been served to its end, however it ends.
type watchedFiles struct {
	*fileEnv

	served <-chan struct{}
}

func startWatchedFiles(t *testing.T) *watchedFiles {
	t.Helper()
	// One place for the one such request of a test.
	served := make(chan struct{}, 1)
	f := startFilesWrapped(t, 5*time.Second, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/files" || r.URL.Path == "/api/reports" {
				// Deferred, so that a dropped connection is told too.
				defer func() { served <- struct{}{} }()
			}
			h.ServeHTTP(w, r)
		})
	})
	return &watchedFiles{fileEnv: f, served: served}
}

// readHeldByGit starts a read of web/cart.go whose git run is held, and returns
// the project and what breaks the read off from the reader's side.
func (f *watchedFiles) readHeldByGit() (string, context.CancelFunc) {
	f.t.Helper()
	project := f.project("shop")
	f.put(project, "web/cart.go", cartText)
	f.put(project, ".gitblock", "")
	f.ask("s1", project)
	ctx, cancel := context.WithCancel(f.t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.srv.URL+filesURL("s1", "web/cart.go"), nil)
	require.NoError(f.t, err, "expected the request to be made")
	req.Header.Set("Docket-Page", "p1")
	f.doLater(req)
	f.awaitGitCalls(1)
	return project, cancel
}

// doLater sends req off the test's goroutine, for a request that is cut off:
// what it gets is of no interest.
func (f *fileEnv) doLater(req *http.Request) {
	f.reads.Go(func() {
		res, err := f.srv.Client().Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
	})
}

// uploadHeld starts a report upload that stops in the middle of its attachment,
// once the server has stored part of it, and returns what breaks the upload off
// from the reader's side.
func (f *watchedFiles) uploadHeld() context.CancelFunc {
	f.t.Helper()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	require.NoError(f.t, w.WriteField("text", "look"), "expected the text to be written")
	attachment, err := w.CreateFormFile("files", "card.png")
	require.NoError(f.t, err, "expected the attachment to be made")
	_, err = attachment.Write(bytes.Repeat([]byte("x"), 64<<10))
	require.NoError(f.t, err, "expected the attachment to be written")
	// The form is left unfinished: after what is written the body only waits.
	held, holder := io.Pipe()
	ctx, cancel := context.WithCancel(f.t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.srv.URL+"/api/reports", io.MultiReader(&form, held))
	require.NoError(f.t, err, "expected the upload to be made")
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Docket-Page", "p1")
	f.doLater(req)
	// Runs before the wait for the request, which ends only with its body.
	f.t.Cleanup(func() { _ = holder.Close() })
	require.Eventually(f.t, func() bool {
		stored, err := filepath.Glob(filepath.Join(f.root, "reports", ".staging-*", "card.png"))
		if err != nil || len(stored) != 1 {
			return false
		}
		info, err := os.Stat(stored[0])
		return err == nil && info.Size() > 0
	}, 5*time.Second, 10*time.Millisecond, "expected the server to have stored part of the attachment")
	return cancel
}

// cutOff does to the server's connections what a stop does.
func (f *watchedFiles) cutOff() {
	f.stopping()
	f.srv.CloseClientConnections()
}

func TestServer_Stopping_leaves_no_line_for_a_file_request_cut_off_while_it_waits_on_git(t *testing.T) {
	t.Parallel()
	f := startWatchedFiles(t)
	f.readHeldByGit()

	f.cutOff()

	requireClosed(t, f.served, "expected the file request to end")
	require.Empty(t, f.opened(), "expected no file.opened line")
	require.Empty(t, f.stderr.String(), "expected nothing on stderr")
}

func TestServer_a_file_request_its_reader_broke_off_is_logged(t *testing.T) {
	t.Parallel()
	f := startWatchedFiles(t)
	project, breakOff := f.readHeldByGit()

	breakOff()

	requireClosed(t, f.served, "expected the file request to end")
	want := []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: project, Path: "web/cart.go", Status: 502}}}
	require.Equal(t, want, f.opened(), "expected one file.opened line of the page")
}

func TestServer_Stopping_prints_and_files_nothing_for_an_upload_cut_off_in_an_attachment(t *testing.T) {
	t.Parallel()
	f := startWatchedFiles(t)
	f.uploadHeld()

	f.cutOff()

	requireClosed(t, f.served, "expected the upload to end")
	require.Empty(t, f.stderr.String(), "expected nothing on stderr")
	require.Empty(t, f.logged(), "expected nothing logged")
	require.Empty(t, f.reportFolderNames(), "expected no folder of the upload left")
}

func TestServer_an_upload_its_reader_broke_off_in_an_attachment_is_printed(t *testing.T) {
	t.Parallel()
	f := startWatchedFiles(t)
	breakOff := f.uploadHeld()

	breakOff()

	requireClosed(t, f.served, "expected the upload to end")
	require.True(t, strings.HasPrefix(f.stderr.String(), "cannot store attachment card.png"), "expected the failed store on stderr, got %q", f.stderr)
	require.Empty(t, f.reportFolderNames(), "expected no folder of the upload left")
}

// loggedActions is the action of each line of the log.
func (e *env) loggedActions() []string {
	e.t.Helper()
	var actions []string
	for _, line := range e.logged() {
		actions = append(actions, line.Action)
	}
	return actions
}

func TestServer_Stopping_leaves_no_line_for_a_change(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change request
	}{
		{"a call of asks", jsonRequest("POST", "/api/asks", "", string(mustJSON(okCall(okAsk("Which log?")))))},
		{"an answer", answerRequest("c2", "9090")},
		{"a send", sendRequest("s1")},
		{"a report", reportRequest(t, "look")},
		{"a state", jsonRequest("POST", "/api/sessions/s1/state", "", prompted)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
			e.post("s1", "story-1", "Which port?")
			e.post("s1", "story-1", "Which host?")
			e.requireJSON(`{}`, e.answer("c1", "8080"), 200)
			before := e.loggedActions()
			e.stopping()

			got, err := e.tryExec(tt.change)

			require.Error(t, err, "expected the connection dropped with no answer, got %d %q", got.status, got.body)
			require.Equal(t, before, e.loggedActions(), "expected no line for the change")
			require.Empty(t, e.reportFolderNames(), "expected no report folder")
			require.Empty(t, stderr.String(), "expected nothing on stderr")
		})
	}
}

func TestServer_Stopping_leaves_no_status_line_for_a_board_request(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	cwd := t.TempDir()
	liveSession(t, f.sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"),
		unitRecord("dk-9", "/p/docket", "standing: working\n"))
	f.stopping()

	// The connection may be dropped, so no answer is required.
	got, err := f.tryBoard()

	t.Logf("answered %d %q, error %v", got.status, got.body, err)
	require.Empty(t, f.logged(), "expected no status line")
	require.Empty(t, f.stderr.String(), "expected nothing on stderr")
}

func TestServer_Stopping_leaves_a_leftover_folder_as_it_is_for_a_report(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
	writeFile(t, filepath.Join(e.reports, "r1", "card.png"), "EARLIER")
	e.stopping()

	got, err := e.tryExec(reportRequest(t, "look"))

	require.Error(t, err, "expected the connection dropped with no answer, got %d %q", got.status, got.body)
	require.Equal(t, []string{"r1"}, e.reportFolderNames(), "expected only the leftover r1: no orphan, no new report folder and no staging folder")
	require.Equal(t, []string{"card.png"}, e.folderEntries("r1"), "expected nothing added to or taken from r1")
	require.Equal(t, "EARLIER", e.readFile(filepath.Join(e.reports, "r1", "card.png")), "expected the leftover file unchanged")
	require.Empty(t, e.logged(), "expected nothing logged")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}
