// A staging folder of a report upload that cannot be removed is left, and the
// request is answered as it would have been: once for an upload refused while
// it is read, once for one refused after.

package server_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

// fileReportInHalves files page p1's report of an attachment and then the
// parts, and runs between once the attachment is being stored, before docket
// has been sent the parts.
func (e *env) fileReportInHalves(between func(), parts ...part) reply {
	e.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	attached, err := w.CreateFormFile("files", "a.png")
	require.NoError(e.t, err, "expected the attachment to be made")
	_, err = io.WriteString(attached, "PNG-1")
	require.NoError(e.t, err, "expected the attachment to be written")
	half := body.Len()
	for _, p := range parts {
		var dst io.Writer
		if p.filename != "" {
			dst, err = w.CreateFormFile(p.name, p.filename)
		} else {
			dst, err = w.CreateFormField(p.name)
		}
		require.NoError(e.t, err, "expected the part %s to be made", p.name)
		_, err = io.WriteString(dst, p.content)
		require.NoError(e.t, err, "expected the part %s to be written", p.name)
	}
	require.NoError(e.t, w.Close(), "expected the form to be finished")
	sent := body.String()
	read, upload := io.Pipe()
	e.t.Cleanup(func() { _ = upload.Close() })
	req := e.newRequest(request{method: "POST", path: "/api/reports", headers: map[string]string{"Content-Type": w.FormDataContentType(), "Docket-Page": "p1"}}, read)
	replies := make(chan sentReply, 1)
	var group sync.WaitGroup
	group.Go(func() { replies <- e.roundTrip(req) })
	e.write(upload, sent[:half])
	e.awaitAttachment("a.png")

	between()
	e.write(upload, sent[half:])
	require.NoError(e.t, upload.Close(), "expected the upload to close")
	got := e.received(replies)
	group.Wait()
	return got
}

// awaitAttachment waits until a staging folder holds the file with something in
// it. A failure to look for it ends the wait at once.
func (e *env) awaitAttachment(name string) {
	e.t.Helper()
	var seen testsetup.LastSeen
	var failed error
	require.Eventually(e.t, func() bool {
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		var found []string
		found, failed = filepath.Glob(filepath.Join(e.reports, ".staging-*", name))
		seen.Set("the files %v", found)
		if failed != nil || len(found) != 1 {
			return failed != nil
		}
		info, err := os.Stat(found[0])
		// The folder may be gone since it was listed.
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if err != nil {
			failed = err
			return true
		}
		seen.Set("the files %v, of %d bytes", found, info.Size())
		return info.Size() > 0
	}, 10*time.Second, time.Millisecond, "expected %s with something in it in a staging folder within 10 seconds, last saw %v", name, &seen)
	require.NoError(e.t, failed, "expected to look for %s in a staging folder", name)
}

func TestServer_a_staging_folder_that_cannot_be_removed_is_left_and_the_report_answered_as_refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		parts  func(t *testing.T, tag string) []part
		status int
		reply  string
	}{
		{"an attachment refused while the upload is read",
			func(t *testing.T, _ string) []part {
				t.Helper()
				return []part{file("log.jsonl", "mine"), page(pageJSON)}
			},
			400, `{"error":"attachment names must differ and none may be log.jsonl, page.json or seq"}`},
		{"a card reference refused after the upload is read",
			func(t *testing.T, tag string) []part {
				t.Helper()
				return []part{page(modelPage(t, tag, boardOf(1, `{"cardRef":"c9","status":"sent"}`), ""))}
			},
			409, `{"error":"page names thread c9 that docket does not have"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
			e.post("s1", "story-1", "Which port?")
			parts := tt.parts(t, e.getBoard("", "").etag)

			got := e.fileReportInHalves(func() { readOnly(t, e.reports) }, parts...)

			e.requireJSON(tt.reply, got, tt.status)
			left := e.reportFolderNames()
			require.Len(t, left, 1, "expected the staging folder left, got %v", left)
			require.True(t, strings.HasPrefix(left[0], ".staging-"), "expected the folder left to be the staging folder, got %v", left)
			require.Empty(t, stderr.String(), "expected nothing on stderr for the folder left")
			require.Len(t, e.logged(), 1, "expected only the ask in the log")
		})
	}
}
