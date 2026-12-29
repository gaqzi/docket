// The complaints about records: each made once, written without the server's
// lock, and ahead of what is said of gone sessions.

package server_test

import (
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// complainedRecord writes, under cwd, a record whose fifth line has no colon,
// and returns its path and the complaint about it.
func complainedRecord(t *testing.T, cwd string) (record, complaint string) {
	t.Helper()
	record = filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, record, unitRecord("dk-9", cwd, "standing: working\nhigh tide\n"))
	return record, "work-status record " + record + ` line 5 has no colon: "high tide"` + "\n"
}

func TestServer_makes_a_record_complaint_once_across_a_new_log_file(t *testing.T) {
	t.Parallel()
	sessions, cwd, stderr := t.TempDir(), t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, cwd)
	_, complaint := complainedRecord(t, cwd)
	e := freshDaily(t, server.WithSessionsDir(sessions), server.WithStderr(stderr))
	e.board()
	e.startNewFile()
	e.clock.advance(pastScanAge)

	e.board()

	require.Equal(t, complaint, stderr.String(), "expected the complaint made once")
}

// The new log file looks for units itself, as no board has been loaded.
func TestServer_makes_a_record_complaint_at_the_first_board_after_a_new_log_file_looked_first(t *testing.T) {
	t.Parallel()
	sessions, cwd, stderr := t.TempDir(), t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, cwd)
	_, complaint := complainedRecord(t, cwd)
	e := freshDaily(t, server.WithSessionsDir(sessions), server.WithStderr(stderr))
	e.trigger()
	e.startNewFile()

	e.board()

	require.Equal(t, complaint, stderr.String(), "expected the complaint left for the board to make")
}

func TestBoard_answers_other_requests_while_its_record_complaint_is_stuck(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	complainedRecord(t, cwd)
	stderr := &stuckWriter{entered: make(chan struct{}), release: make(chan struct{})}
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)
	// Registered after the server's cleanups, so it runs before them.
	release := sync.OnceFunc(func() { close(stderr.release) })
	t.Cleanup(release)
	loaded := make(chan error, 1)
	var group sync.WaitGroup
	group.Go(func() {
		req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+"/api/snapshot", nil)
		if err != nil {
			loaded <- err
			return
		}
		res, err := srv.Client().Do(req)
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

// The sessions folder is locked once the scan has read it, so only the look for
// gone sessions finds it unreadable.
func TestServer_writes_a_record_complaint_before_what_the_look_for_gone_sessions_says(t *testing.T) {
	t.Parallel()
	sessions, cwd, stderr := t.TempDir(), t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, cwd)
	_, complaint := complainedRecord(t, cwd)
	srv, fl := startWithSessionsAndStderr(t, sessions, stderr)
	fl.onAppend = lockHook(t, sessions)

	boardUnits(t, srv)

	want := complaint + "cannot read folder " + sessions + ": permission denied\n"
	require.Equal(t, want, stderr.String(), "expected the complaint before the folder")
}
