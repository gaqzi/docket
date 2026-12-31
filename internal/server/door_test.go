// What the server makes of a line its door cannot write, for the callers no
// request waits on, and what it keeps of the board when a line has ended a log
// file.

package server_test

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

func TestServer_a_gone_device_that_cannot_be_forgotten_is_told_of_and_kept(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, p := notifying(t, withStderr(stderr))
	phone := p.device(t, "phone")
	p.answer(phone, http.StatusGone)
	e.turnOn("p1:1", phone)
	// The write after the ask's own is that of the device being gone.
	e.log.onAppend = func() { e.log.fail, e.log.onAppend = true, nil }

	e.ask("s1", "story-1", "Which port?")
	p.messages(t, phone)
	told := awaitText(t, stderr)
	e.log.fail = false
	p.answer(phone, http.StatusCreated)
	e.ask("s2", "story-2", "Which host?")

	require.Equal(t, fmt.Sprintf("cannot notify a device of the asks of session s1: %q\n",
		"cannot forget the device "+phone.endpoint+": cannot write the log: disk full"), told, "expected the failure to forget on stderr")
	p.messages(t, phone)
	e.requireDevices(phone)
}

func TestServer_New_fails_when_the_signing_key_cannot_be_logged(t *testing.T) {
	t.Parallel()
	l, err := log.Open(filepath.Join(t.TempDir(), "log.jsonl"), logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")

	h, err := server.New(&failingLog{Log: l, fail: true}, &testClock{}, docketURL, t.TempDir(), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithAddresses([]string{notifyHost + ":4747"}), server.WithHosts([]string{notifyHost}))

	require.ErrorContains(t, err, "cannot log the signing key: cannot write the log: disk full", "expected New to fail")
	var failed *log.WriteError
	require.ErrorAs(t, err, &failed, "expected a failed write")
	require.Nil(t, h, "expected no server")
}

// backlogSeqNow is the Docket-Seq of the backlog.
func (e *env) backlogSeqNow() string {
	e.t.Helper()
	req, err := http.NewRequestWithContext(e.t.Context(), http.MethodGet, e.srv.URL+"/api/backlog", nil)
	require.NoError(e.t, err, "expected the backlog request to be made")
	res, err := e.srv.Client().Do(req)
	require.NoError(e.t, err, "expected GET /api/backlog to be answered")
	require.NoError(e.t, res.Body.Close(), "expected the backlog's body to be closed")
	require.Equal(e.t, 200, res.StatusCode, "expected a backlog")
	return res.Header.Get("Docket-Seq")
}

// lastSeqInFile is the seq of the last line of FILE.
func (e *env) lastSeqInFile() int {
	e.t.Helper()
	lines := e.logged()
	require.NotEmpty(e.t, lines, "expected FILE to hold lines")
	return lines[len(lines)-1].Seq
}

func TestServer_the_backlog_carries_the_seq_of_a_new_log_file_at_once(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)

	e.startNewFile()
	got := e.backlogSeqNow()

	require.Equal(t, []string{"log.opened"}, e.fileActions(), "setup: expected nothing taken out")
	require.Equal(t, strconv.Itoa(e.lastSeqInFile()), got, "expected the Docket-Seq of log.opened")
	require.Equal(t, e.lastSeqInFile(), e.shape(e.getBoard("", "")).Seq, "expected the board's seq to be that too")
}

// startLeaving starts a daily server holding a session, s1, that its sessions
// folder tells is not running, so that s1 leaves with the next new log file.
func startLeaving(t *testing.T, opts ...server.Option) *env {
	t.Helper()
	sessions := t.TempDir()
	onlyRunning(t, sessions, "s9", nil)
	e := freshDaily(t, append(opts, server.WithSessionsDir(sessions))...)
	e.requireOK(e.state("s1", idle))
	return e
}

// wholeSince is the "whole" of the board a page at seq with no tag is sent.
func (e *env) wholeSince(seq int) any {
	e.t.Helper()
	return e.shape(e.getBoard("?since="+strconv.Itoa(seq), "")).Whole
}

func TestServer_a_new_file_goes_on_when_what_is_over_cannot_be_logged_nor_the_file_flushed(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startLeaving(t, server.WithStderr(stderr))
	e.log.onStart = func() {
		e.log.fail, e.log.mendFails = true, errors.New("cannot sync the folder")
	}
	e.clock.advance(aDayOn)

	e.trigger()
	told := stderr.String()
	e.log.fail, e.log.mendFails, e.log.onStart = false, nil, nil
	opened := e.lastSeqInFile()
	actions := e.fileActions()
	whole := e.wholeSince(opened)

	require.Equal(t, []string{"log.opened"}, actions, "setup: expected nothing logged in the new file")
	require.Equal(t, "docket could not log what is over: cannot write the log: disk full\n"+
		"docket could not flush the new log file: cannot sync the folder\n", told, "expected both failures on stderr, in order")
	require.Equal(t, true, whole, "expected the whole board for a page that has seen none of the new file")
}

func TestServer_a_page_at_the_last_line_of_what_a_new_file_takes_out_gets_the_whole_board(t *testing.T) {
	t.Parallel()
	e := startLeaving(t)

	e.startNewFile()
	actions := e.fileActions()
	whole := e.wholeSince(e.lastSeqInFile())

	require.Equal(t, []string{"log.opened", "session.left"}, actions, "setup: expected s1 taken out")
	require.Equal(t, true, whole, "expected the whole board")
}

// A start that fails leaves the folder of the log as it found it.
func TestServer_New_that_cannot_log_the_signing_key_has_written_no_state_file(t *testing.T) {
	t.Parallel()
	path := datedLog(t, otherRows(1)...)
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")

	_, err = server.New(&failingLog{Log: l, fail: true}, &testClock{}, docketURL, t.TempDir(), pathBd, pathGit, noRex, http.DefaultClient,
		server.WithAddresses([]string{notifyHost + ":4747"}), server.WithHosts([]string{notifyHost}), daily(path))

	require.ErrorContains(t, err, "cannot log the signing key: cannot write the log: disk full", "expected New to fail")
	require.NoDirExists(t, filepath.Join(filepath.Dir(path), "projection"), "expected no state file written")
}
