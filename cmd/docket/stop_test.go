// A Ctrl-C signals every process of the terminal's process group, as does a
// closed terminal with SIGHUP. Most tests here start the binary in a group of its
// own with stand-ins on PATH and signal it: what a request still in flight gets
// within the 5 seconds docket waits for it, what is cut after them, and a SIGHUP
// to a docket started ignoring it. How serve waits is in serve_test.go, and how
// the server ends each kind of bd run is in internal/server/close_test.go, and
// for bd update in internal/server/priority_test.go. A Ctrl-C while
// the stand-in rex is in a step is to leave the step to finish.

package main_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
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

// The binary's cost look at start asks bd and git about each project docket
// knows by then, which after a slow start includes the one a test has just
// posted an ask of. So a stand-in that records its process id records only the
// call its test is about, and answers the others at once.
const (
	// hungUpdateBd also starts a child in its own process group.
	hungUpdateBd = `#!/bin/sh
if [ "$1" = config ]; then echo al; exit 0; fi
if [ "$1" != update ]; then echo '[]'; exit 0; fi
sleep 30 &
echo $! >> 'CHILDREN'
echo $$ >> 'RUNS'
exec sleep 30
`
	hungLookupBd = `#!/bin/sh
if [ "$1" != config ]; then echo '[]'; exit 0; fi
echo $$ >> 'RUNS'
exec sleep 30
`
	// slowUpdateBd sets the priority after a second.
	slowUpdateBd = `#!/bin/sh
if [ "$1" = config ]; then echo al; exit 0; fi
if [ "$1" != update ]; then echo '[]'; exit 0; fi
echo $$ >> 'RUNS'
exec sleep 1
`
	// heldOutput leaves a child in a process group of its own holding its output,
	// so a run of it returns a second after it was ended.
	heldOutput = `bash -c 'set -m; sleep 30 & echo $! >> "$0"; wait' 'CHILDREN' &
echo $$ >> 'RUNS'
exec sleep 30
`
	// heldOutputBd is heldOutput at the prefix lookup.
	heldOutputBd = `#!/bin/sh
if [ "$1" != config ]; then echo '[]'; exit 0; fi
` + heldOutput
	// heldOutputGit is heldOutput at every run but the cost look's, whose folder
	// it calls no repository.
	heldOutputGit = `#!/bin/sh
case "$*" in *--git-common-dir) echo 'fatal: not a git repository' >&2; exit 128 ;; esac
` + heldOutput
)

// groupDocket is the binary, leading a process group of its own.
type groupDocket struct {
	base string
	cmd  *exec.Cmd
	// ended is closed once stderr has been read to its end.
	ended  chan struct{}
	stderr strings.Builder
	// log is the path of the session log, sessions that of the sessions folder.
	log, sessions string
	// runs and children hold the process ids the stand-in bd recorded.
	runs, children string
}

// startGroupDocket starts the binary in a process group of its own, with script
// as the bd on its PATH and SIGHUP at its default, whatever the test run
// inherited.
func startGroupDocket(t *testing.T, script string) *groupDocket {
	t.Helper()
	return startGroupDocketWithHangup(t, "--default-signal=HUP", script)
}

// startGroupDocketWithHangup is startGroupDocket with hangup, an option of env,
// saying how the binary finds SIGHUP when it starts.
func startGroupDocketWithHangup(t *testing.T, hangup, script string) *groupDocket {
	t.Helper()
	return startGroupDocketOn(t, filepath.Join(t.TempDir(), "log.jsonl"), hangup, script)
}

// startGroupDocketOn is startGroupDocketWithHangup on the session log given,
// with flags added to the binary's.
func startGroupDocketOn(t *testing.T, log, hangup, script string, flags ...string) *groupDocket {
	t.Helper()
	return startGroupDocketWithEnv(t, nil, log, hangup, script, flags...)
}

// startGroupDocketWithEnv is startGroupDocketOn with env, each NAME=value,
// added to the binary's environment. -sessions is d.sessions, and -workspace and
// -rex are those of testsetup.DocketArgs; a -workspace or -rex in flags wins.
func startGroupDocketWithEnv(t *testing.T, env []string, log, hangup, script string, flags ...string) *groupDocket {
	t.Helper()
	bin := t.TempDir()
	d := &groupDocket{
		ended: make(chan struct{}), log: log, sessions: t.TempDir(),
		runs: filepath.Join(bin, "runs"), children: filepath.Join(bin, "children"),
	}
	script = strings.NewReplacer("RUNS", d.runs, "CHILDREN", d.children).Replace(script)
	testsetup.WriteScript(t, filepath.Join(bin, "bd"), script)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	// env execs the binary, which keeps the process id and the group.
	args := append([]string{hangup, docketBinary}, testsetup.DocketArgs(t, "-listen", "127.0.0.1", "-port", "0", "-log", d.log, "-sessions", d.sessions)...)
	d.cmd = exec.CommandContext(ctx, "env", append(args, flags...)...)
	d.cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	d.cmd.Env = append(d.cmd.Env, env...)
	d.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pipe, err := d.cmd.StderrPipe()
	require.NoError(t, err, "expected a pipe for the binary's stderr")
	require.NoError(t, d.cmd.Start(), "expected the binary to start")
	// One place for the one send, so it does not block when nobody receives.
	first := make(chan string, 1)
	var reading sync.WaitGroup
	reading.Go(func() {
		defer close(d.ended)
		out := bufio.NewReader(pipe)
		line, err := out.ReadString('\n')
		if strings.HasPrefix(line, "docket built its state files again") {
			d.stderr.WriteString(line)
			line, err = out.ReadString('\n')
		}
		if err != nil && !errors.Is(err, io.EOF) {
			t.Errorf("expected to read the binary's first line: %v", err)
		}
		d.stderr.WriteString(line)
		first <- line
		if _, err := io.Copy(&d.stderr, out); err != nil {
			t.Errorf("expected to read the rest of the binary's stderr: %v", err)
		}
	})
	t.Cleanup(func() {
		kill(d.cmd)
		reading.Wait()
		// A test that stopped the binary has waited for it already.
		if d.cmd.ProcessState == nil {
			wait(d.cmd)
		}
	})
	// Registered last, so it runs first, while the ids are still those of bd.
	t.Cleanup(func() { killRecorded(t, d.runs, d.children) })
	select {
	case line := <-first:
		m := startUpLine.FindStringSubmatch(line)
		require.NotNil(t, m, "expected a start-up line first, the binary printed %q", line)
		d.base = m[1]
	case <-time.After(30 * time.Second):
		require.FailNow(t, "expected a start-up line within 30s")
	}
	return d
}

// recorded reads the process ids in the file; a file not there yet holds none.
func recorded(path string) ([]int, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pids []int
	for field := range strings.FieldsSeq(string(raw)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			return nil, err
		}
		pids = append(pids, pid)
	}
	return pids, nil
}

// killRecorded kills what is left of the processes whose ids the files hold.
func killRecorded(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		pids, err := recorded(path)
		require.NoError(t, err, "cleanup: expected to read the process ids in %s", path)
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL) //nolint:errcheck // the process has ended already unless the test failed (agreed cleanup-failure-dropped)
		}
	}
}

// awaitRecorded waits until the file holds one process id and returns it.
func awaitRecorded(t *testing.T, path, message string) int {
	t.Helper()
	var last testsetup.LastSeen
	var pid int
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(path)
		last.Set("%q (%v)", raw, err)
		// The id is whole once its newline is there.
		line, whole := strings.CutSuffix(string(raw), "\n")
		if !whole {
			return false
		}
		pid, err = strconv.Atoi(line)
		return err == nil
	}, 5*time.Second, 10*time.Millisecond, "%s, last read %v", message, &last)
	return pid
}

// postProjectAsk puts a session of a new project on the board and asks for the
// board, which starts the project's prefix lookup. It returns the project.
func (d *groupDocket) postProjectAsk(t *testing.T) string {
	t.Helper()
	project := t.TempDir()
	postAsk(t, d.base, project)
	board, err := http.Get(d.base + "/api/snapshot")
	require.NoError(t, err, "expected the board to be served")
	require.NoError(t, board.Body.Close(), "expected the board to close")
	return project
}

// awaitPrefixAl waits until the board lists the prefix al.
func (d *groupDocket) awaitPrefixAl(t *testing.T) {
	t.Helper()
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		res, err := http.Get(d.base + "/api/snapshot")
		if err != nil {
			last.Set("%v", err)
			return false
		}
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		last.Set("%s (%v)", body, err)
		return strings.Contains(string(body), `"prefixes":["al"]`)
	}, 5*time.Second, 20*time.Millisecond, "expected the board to list the prefix al, last got %v", &last)
}

// requireOwnGroup requires the process to lead a process group of its own.
func requireOwnGroup(t *testing.T, pid int) {
	t.Helper()
	group, err := syscall.Getpgid(pid)
	require.NoError(t, err, "expected the process group of bd")
	require.Equal(t, pid, group, "expected bd in a process group of its own, not in that of docket")
}

// signalGroup sends sig to the binary's whole process group, as a terminal does.
func (d *groupDocket) signalGroup(t *testing.T, sig syscall.Signal) {
	t.Helper()
	require.NoError(t, syscall.Kill(-d.cmd.Process.Pid, sig), "expected to signal the group of docket with %v", sig)
}

// awaitEnd waits until the binary has ended, requires that it ended cleanly and
// returns all it wrote to stderr.
func (d *groupDocket) awaitEnd(t *testing.T, within time.Duration) string {
	t.Helper()
	select {
	case <-d.ended:
	case <-time.After(within):
		require.FailNow(t, "expected docket to end", "not within %v", within)
	}
	require.NoError(t, d.cmd.Wait(), "expected docket to exit 0")
	return d.stderr.String()
}

func (d *groupDocket) hasEnded() bool {
	select {
	case <-d.ended:
		return true
	default:
		return false
	}
}

// requireEventuallyGone requires the process to be gone, or to go: one that
// docket is not the parent of is reaped by another, in its own time.
func requireEventuallyGone(t *testing.T, pid int, what string) {
	t.Helper()
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
		5*time.Second, 10*time.Millisecond, "expected %s, process %d, to have ended", what, pid)
}

// requireRefused waits until docket refuses a new connection.
func (d *groupDocket) requireRefused(t *testing.T) {
	t.Helper()
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", strings.TrimPrefix(d.base, "http://"))
		if err == nil {
			err = conn.Close()
			last.Set("connected (%v)", err)
			return false
		}
		last.Set("%v", err)
		return errors.Is(err, syscall.ECONNREFUSED)
	}, 2*time.Second, 10*time.Millisecond, "expected a new connection to be refused, last got %v", &last)
}

// heldRequest is a POST docket has the header of and waits for the end of: its
// body is one that the test has yet to send.
type heldRequest struct {
	conn net.Conn
	in   *bufio.Reader
	body string
}

// hold sends the header of a POST whose body is body, with the header lines
// given, and keeps the body back.
func (d *groupDocket) hold(t *testing.T, path, body string, header ...string) *heldRequest {
	t.Helper()
	host := strings.TrimPrefix(d.base, "http://")
	conn, err := net.Dial("tcp", host)
	require.NoError(t, err, "expected to connect to docket")
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(20*time.Second)), "expected to set a deadline")
	lines := append([]string{"POST " + path + " HTTP/1.1", "Host: " + host, "Content-Length: " + strconv.Itoa(len(body))}, header...)
	_, err = io.WriteString(conn, strings.Join(lines, "\r\n")+"\r\n\r\n")
	require.NoError(t, err, "expected to send the header of the request")
	return &heldRequest{conn: conn, in: bufio.NewReader(conn), body: body}
}

// holdChange holds a priority change of al-1 of the project. It returns once the
// handler waits for the body, which docket tells with 100 Continue.
func (d *groupDocket) holdChange(t *testing.T, project string) *heldRequest {
	t.Helper()
	h := d.hold(t, "/api/beads/al-1/priority?project="+url.QueryEscape(project), `{"priority":1}`,
		"Content-Type: application/json", "Docket-Page: p1", "Expect: 100-continue")
	res, err := http.ReadResponse(h.in, nil)
	require.NoError(t, err, "expected docket to ask for the body")
	require.NoError(t, res.Body.Close(), "expected the answer to close")
	require.Equal(t, http.StatusContinue, res.StatusCode, "expected docket to ask for the body")
	return h
}

func (h *heldRequest) sendBody(t *testing.T) {
	t.Helper()
	_, err := io.WriteString(h.conn, h.body)
	require.NoError(t, err, "expected to send the body of the request")
}

// answer reads docket's answer to the request.
func (h *heldRequest) answer() (httpAnswer, error) {
	res, err := http.ReadResponse(h.in, nil)
	if err != nil {
		return httpAnswer{}, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return httpAnswer{res.StatusCode, strings.TrimSpace(string(body))}, err
}

type httpAnswer struct {
	status int
	body   string
}

func TestDocket_at_SIGTERM_answers_the_claim_it_has_not_answered_yet_and_exits(t *testing.T) {
	t.Parallel()
	d := startGroupDocket(t, hungLookupBd)
	postAsk(t, d.base, t.TempDir())
	postFromPage(t, d.base+"/api/threads/c1/answer", `{"answer":"b"}`)
	postFromPage(t, d.base+"/api/sessions/s1/send", "")
	sent := len(readLogLines(t, d.log))
	// The claim waits for its body, which docket tells with 100 Continue.
	claim := d.hold(t, "/api/sessions/s1/claim", `{"on":true}`, "Expect: 100-continue")
	asked, err := http.ReadResponse(claim.in, nil)
	require.NoError(t, err, "expected docket to ask for the body")
	require.NoError(t, asked.Body.Close(), "expected the answer to close")
	require.Equal(t, http.StatusContinue, asked.StatusCode, "expected docket to ask for the body before it answers the claim")
	require.Len(t, readLogLines(t, d.log), sent, "expected nothing claimed before the body is there")

	d.signalGroup(t, syscall.SIGTERM)
	d.requireRefused(t)
	claim.sendBody(t)
	got, err := claim.answer()

	require.NoError(t, err, "expected the claim to be answered")
	require.Equal(t, http.StatusOK, got.status, "expected the claim answered 200, got %q", got.body)
	require.JSONEq(t, `{"batch":"b1","text":"c1: b\n"}`, got.body, "expected the claim to get the session's answers")
	d.awaitEnd(t, 5*time.Second)
}

func TestDocket_at_SIGTERM_finishes_a_priority_change_whose_bd_update_ends_in_time(t *testing.T) {
	t.Parallel()
	d := startGroupDocket(t, slowUpdateBd)
	project := d.postProjectAsk(t)
	d.awaitPrefixAl(t)
	change := d.holdChange(t, project)
	before := len(readLogLines(t, d.log))

	d.signalGroup(t, syscall.SIGTERM)
	d.requireRefused(t)
	change.sendBody(t)
	got, err := change.answer()

	require.NoError(t, err, "expected the change to be answered")
	require.Equal(t, http.StatusOK, got.status, "expected the change to be answered 200, got %q", got.body)
	d.awaitEnd(t, 5*time.Second)
	lines := readLogLines(t, d.log)
	require.Len(t, lines, before+1, "expected one line logged for the change")
	require.Contains(t, lines[before], `"action":"bead.prioritized"`, "expected the change to be logged")
	require.ErrorIs(t, syscall.Kill(awaitRecorded(t, d.runs, "expected the change to have run bd update"), 0), syscall.ESRCH,
		"expected bd to have ended when docket had")
}

// The request never ends by itself: its bd update, started two seconds after the
// signal, outlasts the 5 seconds docket waits, so the stop is what ends it.
func TestDocket_at_a_stop_signal_cuts_a_request_still_in_flight_after_5_seconds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		sig, another syscall.Signal
	}{
		{name: "SIGTERM, then a Ctrl-C", sig: syscall.SIGTERM, another: syscall.SIGINT},
		{name: "a Ctrl-C, then a hangup", sig: syscall.SIGINT, another: syscall.SIGHUP},
		{name: "a hangup, then SIGTERM", sig: syscall.SIGHUP, another: syscall.SIGTERM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := startGroupDocket(t, hungUpdateBd)
			project := d.postProjectAsk(t)
			d.awaitPrefixAl(t)
			change := d.holdChange(t, project)
			before := readLogLines(t, d.log)

			signalled := clock.System{}.Start()
			d.signalGroup(t, tt.sig)
			d.requireRefused(t)
			d.signalGroup(t, tt.another)
			<-time.After(2 * time.Second)
			require.False(t, d.hasEnded(), "expected docket to wait for the request still 2s after the signal")
			change.sendBody(t)
			bd := awaitRecorded(t, d.runs, "expected the change to start bd update")
			child := awaitRecorded(t, d.children, "expected bd to start its child")
			requireOwnGroup(t, bd)
			stderr := d.awaitEnd(t, 8*time.Second)
			took := clock.System{}.Since(signalled)
			_, answerErr := change.answer()

			require.GreaterOrEqual(t, took, 5*time.Second, "expected docket to wait 5s for the request")
			require.Less(t, took, 7*time.Second, "expected docket to exit within 7s of the signal")
			require.ErrorIs(t, syscall.Kill(bd, 0), syscall.ESRCH, "expected bd to have ended when docket had")
			requireEventuallyGone(t, child, "the child of bd")
			require.ErrorIs(t, answerErr, io.ErrUnexpectedEOF, "expected the change's connection closed with no answer")
			require.Equal(t, before, readLogLines(t, d.log), "expected nothing logged for the change")
			require.Equal(t, "docket on "+d.base+"/\n", stderr, "expected only the start-up line on stderr")
		})
	}
}

// The git run returns a second after docket's limit ends it, which is after
// docket has stopped waiting, and the bd lookup, started later, keeps docket
// from exiting until then.
func TestDocket_at_SIGTERM_leaves_no_line_for_a_file_request_it_cut_that_ends_before_the_exit(t *testing.T) {
	t.Parallel()
	d := startGroupDocket(t, heldOutputBd)
	bin, project := filepath.Dir(d.runs), t.TempDir()
	gits, gitChildren := filepath.Join(bin, "gits"), filepath.Join(bin, "git-children")
	git := strings.NewReplacer("RUNS", gits, "CHILDREN", gitChildren).Replace(heldOutputGit)
	testsetup.WriteScript(t, filepath.Join(bin, "git"), git)
	t.Cleanup(func() { killRecorded(t, gits, gitChildren) })
	require.NoError(t, os.WriteFile(filepath.Join(project, "notes.txt"), []byte("notes"), 0o644), "expected to write the file")
	session, err := json.Marshal(map[string]string{"sessionId": "s1", "cwd": project})
	require.NoError(t, err, "expected the session file to marshal")
	require.NoError(t, os.WriteFile(filepath.Join(d.sessions, "1.json"), session, 0o644), "expected to write the session file")
	postAsk(t, d.base, project)
	conn, err := net.Dial("tcp", strings.TrimPrefix(d.base, "http://"))
	require.NoError(t, err, "expected to connect to docket")
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(20*time.Second)), "expected to set a deadline")
	_, err = io.WriteString(conn, "GET /api/files?session=s1&path=notes.txt HTTP/1.1\r\nHost: "+strings.TrimPrefix(d.base, "http://")+"\r\nDocket-Page: p1\r\n\r\n")
	require.NoError(t, err, "expected to send a request for the file")
	awaitRecorded(t, gits, "expected the file request to start git")
	// The lookup has to end after the git run does, and each takes as long.
	<-time.After(400 * time.Millisecond)
	board, err := http.Get(d.base + "/api/snapshot")
	require.NoError(t, err, "expected the board to be served")
	require.NoError(t, board.Body.Close(), "expected the board to close")
	awaitRecorded(t, d.runs, "expected the board request to start the lookup")
	before := readLogLines(t, d.log)

	require.NoError(t, d.cmd.Process.Signal(syscall.SIGTERM), "expected to signal docket")
	stderr := d.awaitEnd(t, 8*time.Second)
	_, readErr := conn.Read(make([]byte, 1))

	require.ErrorIs(t, readErr, io.EOF, "expected the file request's connection closed with no answer")
	require.Equal(t, before, readLogLines(t, d.log), "expected no line logged for the file request")
	require.Equal(t, "docket on "+d.base+"/\n", stderr, "expected only the start-up line on stderr")
}

func TestDocket_at_SIGTERM_with_no_request_in_flight_exits_within_a_second_of_it(t *testing.T) {
	t.Parallel()
	d := startGroupDocket(t, hungLookupBd)
	silent, err := net.Dial("tcp", strings.TrimPrefix(d.base, "http://"))
	require.NoError(t, err, "expected to connect to docket")
	t.Cleanup(func() { _ = silent.Close() })
	// Connections are accepted in turn, so the silent one is once this one is.
	res, err := http.Get(d.base + "/metrics")
	require.NoError(t, err, "expected a later connection to be served")
	require.NoError(t, res.Body.Close(), "expected the answer to close")

	d.signalGroup(t, syscall.SIGTERM)

	d.awaitEnd(t, time.Second)
}

// postAsk posts an ask of session s1 of the project.
func postAsk(t *testing.T, base, project string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"session": "s1", "project": project, "source": "story-1", "kind": "story", "briefing": "b",
		"asks": []map[string]any{{"question": "Q?", "options": []string{"a", "b"}, "recommendation": "a", "why": "w"}}})
	require.NoError(t, err, "expected the ask to marshal")
	res, err := http.Post(base+"/api/asks", "application/json", strings.NewReader(string(body)))
	require.NoError(t, err, "expected the ask to be answered")
	require.NoError(t, res.Body.Close(), "expected the answer to close")
	require.Equal(t, http.StatusOK, res.StatusCode, "expected the ask to be posted")
}

// postFromPage posts to url as the page p1 and requires a 200.
func postFromPage(t *testing.T, url, body string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	require.NoError(t, err, "expected a request")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected %s to be answered", url)
	require.NoError(t, res.Body.Close(), "expected the answer to close")
	require.Equal(t, http.StatusOK, res.StatusCode, "expected %s to be taken", url)
}

// requireIgnored requires the process to have sig ignored, which shows without
// waiting that the signal cannot reach it.
func requireIgnored(t *testing.T, pid int, sig syscall.Signal) {
	t.Helper()
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	require.NoError(t, err, "expected to read the status of process %d", pid)
	_, rest, found := strings.Cut(string(raw), "\nSigIgn:")
	require.True(t, found, "expected the ignored signals in the status of process %d, got %q", pid, raw)
	line, _, _ := strings.Cut(rest, "\n")
	mask, err := strconv.ParseUint(strings.TrimSpace(line), 16, 64)
	require.NoError(t, err, "expected the ignored signals of process %d as a mask", pid)
	require.NotZero(t, mask&(1<<(sig-1)), "expected process %d to ignore %v, ignored mask %#x", pid, sig, mask)
}

func TestDocket_started_ignoring_hangups_keeps_serving_after_one(t *testing.T) {
	t.Parallel()
	d := startGroupDocketWithHangup(t, "--ignore-signal=HUP", hungLookupBd)
	// The start-up line is out, so docket has set up its signals.
	requireIgnored(t, d.cmd.Process.Pid, syscall.SIGHUP)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+"/api/snapshot", nil)
	require.NoError(t, err, "expected a board request")

	d.signalGroup(t, syscall.SIGHUP)
	res, err := http.DefaultClient.Do(req)

	require.NoError(t, err, "expected the board to be served after the SIGHUP")
	require.NoError(t, res.Body.Close(), "expected the board to close")
	require.Equal(t, http.StatusOK, res.StatusCode, "expected the board to be served after the SIGHUP")
}

func TestDocket_at_a_Ctrl_C_during_a_prefix_lookup_prints_nothing_but_the_start_up_line(t *testing.T) {
	t.Parallel()
	d := startGroupDocket(t, hungLookupBd)
	d.postProjectAsk(t)
	bd := awaitRecorded(t, d.runs, "expected the board request to start the lookup")
	requireOwnGroup(t, bd)

	d.signalGroup(t, syscall.SIGINT)
	stderr := d.awaitEnd(t, 5*time.Second)

	require.ErrorIs(t, syscall.Kill(bd, 0), syscall.ESRCH, "expected bd to have ended when docket had")
	require.Equal(t, "docket on "+d.base+"/\n", stderr, "expected only the start-up line on stderr")
}

// pageRex is the stand-in rex, linked into dir, and the flags that have the
// binary run it on a workspace holding the project "shop".
type pageRex struct {
	dir   string
	flags []string
}

func newPageRex(t *testing.T) pageRex {
	t.Helper()
	dir, rex := standInRex(t)
	workspace := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(workspace, "shop"), 0o755), "expected to make the project")
	return pageRex{dir: dir, flags: []string{"-rex", rex, "-workspace", workspace}}
}

// start starts the binary with the stand-in rex, on the session log given.
func (x pageRex) start(t *testing.T, log string) *groupDocket {
	t.Helper()
	return startGroupDocketOn(t, log, "--default-signal=HUP", hungLookupBd, x.flags...)
}

// hold keeps the stand-in running in the command its file name is for, until the
// file is removed.
func (x pageRex) hold(t *testing.T, name string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(x.dir, name), nil, 0o600), "expected to hold the stand-in rex")
}

// await waits until the stand-in has been asked for the command, such as
// "window new".
func (x pageRex) await(t *testing.T, command string) {
	t.Helper()
	call := "\x1e" + strings.ReplaceAll(command, " ", "\x1f") + "\x1f"
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(filepath.Join(x.dir, "calls"))
		last.Set("%q (%v)", raw, err)
		// Each call ends in \x1e, so one before the first makes all alike.
		return strings.Contains("\x1e"+string(raw), call)
	}, 5*time.Second, 10*time.Millisecond, "expected rex to be asked %q, saw %v", command, &last)
}

// postAsPage posts body as the page does, requires 200 and returns the reply.
func (d *groupDocket) postAsPage(t *testing.T, path, body string) string {
	t.Helper()
	res, err := d.sendAsPage(t.Context(), path, body)
	require.NoError(t, err, "expected %s to be answered", path)
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected the answer of %s", path)
	require.Equal(t, http.StatusOK, res.StatusCode, "expected %s to answer 200, got %s", path, got)
	return string(got)
}

func (d *groupDocket) sendAsPage(ctx context.Context, path, body string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	req.Header.Set("Docket-Change", "p1:1")
	return http.DefaultClient.Do(req)
}

const startShop = `{"project":"shop","mode":"auto","prompt":"fix it"}`

// stepLine is a log line, with why its step failed, if it did.
type stepLine struct{ Action, Error, CloseError string }

// stepLines lists the log's lines past the first skip.
func stepLines(t *testing.T, log string, skip int) []stepLine {
	t.Helper()
	lines := []stepLine{}
	raw, err := os.ReadFile(log)
	require.NoError(t, err, "expected to read the log")
	for text := range strings.Lines(string(raw)) {
		var line struct {
			Action string `json:"action"`
			Data   struct {
				Error      string `json:"error"`
				CloseError string `json:"closeError"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal([]byte(text), &line), "expected a log line, got %q", text)
		lines = append(lines, stepLine{line.Action, line.Data.Error, line.Data.CloseError})
	}
	return lines[skip:]
}

// ctrlCWhileHeld sends a Ctrl-C to the binary's group while the stand-in's file
// hold keeps rex running, removes the file once docket no longer listens and
// requests are done, and requires docket to end cleanly with only its start-up
// line on stderr. requests are those docket has to cut off before the release,
// none for a step no request waits for.
func (d *groupDocket) ctrlCWhileHeld(t *testing.T, x pageRex, hold string, requests *sync.WaitGroup) {
	t.Helper()
	d.signalGroup(t, syscall.SIGINT)
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", strings.TrimPrefix(d.base, "http://"))
		last.Set("%v", err)
		if err == nil {
			_ = conn.Close()
		}
		return err != nil
	}, 3*time.Second, 10*time.Millisecond, "expected docket to stop listening, last dial %v", &last)
	requests.Wait()
	require.NoError(t, os.Remove(filepath.Join(x.dir, hold)), "expected to release the stand-in rex")
	select {
	case <-d.ended:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "expected docket to end within 5s of the release")
	}
	require.NoError(t, d.cmd.Wait(), "expected docket to end cleanly at a Ctrl-C")
	require.Equal(t, "docket on "+d.base+"/\n", d.stderr.String(), "expected only the start-up line on stderr")
}

func TestDocket_at_a_Ctrl_C_while_rex_opens_a_tab_for_a_page_start_logs_the_session(t *testing.T) {
	t.Parallel()
	x := newPageRex(t)
	d := x.start(t, filepath.Join(t.TempDir(), "log.jsonl"))
	x.hold(t, "hold")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	var requests sync.WaitGroup
	defer requests.Wait()
	defer cancel()
	// docket waits 5s for its open requests and then cuts them off, before rex
	// is released, so what this one gets is of no interest.
	requests.Go(func() {
		res, err := d.sendAsPage(ctx, "/api/sessions/start", startShop)
		if err == nil {
			_ = res.Body.Close()
		}
	})
	x.await(t, "window new")

	d.ctrlCWhileHeld(t, x, "hold", &requests)

	require.Equal(t, []stepLine{{Action: "session.started"}}, stepLines(t, d.log, 0), "expected the start finished and logged")
}

func TestDocket_at_a_Ctrl_C_during_a_step_of_a_restart_finishes_and_logs_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// hold keeps rex in the command asked.
		hold, asked string
		want        []stepLine
	}{
		{name: "opening the successor's tab", hold: "hold", asked: "window new",
			want: []stepLine{{Action: "handoff.complete"}, {Action: "restart.opening"}, {Action: "session.started"}}},
		{name: "closing the old tab", hold: "hold-close", asked: "window close",
			want: []stepLine{{Action: "handoff.complete"}, {Action: "restart.opening"}, {Action: "session.started"}, {Action: "session.closed"}, {Action: "session.replaced"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			x := newPageRex(t)
			log := filepath.Join(t.TempDir(), "log.jsonl")
			first := x.start(t, log)
			var started struct {
				TabLabel string `json:"token"`
			}
			body := first.postAsPage(t, "/api/sessions/start", startShop)
			require.NoError(t, json.Unmarshal([]byte(body), &started), "expected a started session, got %q", body)
			first.postAsPage(t, "/api/sessions/claude-1/started", `{"tab":"`+started.TabLabel+`"}`)
			first.postAsPage(t, "/api/sessions/claude-1/land", `{}`)
			first.signalGroup(t, syscall.SIGINT)
			first.awaitEnd(t, 5*time.Second)
			handOffs := filepath.Join(filepath.Dir(log), "handovers")
			require.NoError(t, os.MkdirAll(handOffs, 0o700), "expected to make the hand-off directory")
			require.NoError(t, os.WriteFile(filepath.Join(handOffs, "claude-1.md"), []byte("carry on\nEND OF HANDOVER\n"), 0o600), "expected to write the hand-off")
			require.NoError(t, os.Remove(filepath.Join(x.dir, "calls")), "expected to forget the calls of the start and the land")
			x.hold(t, tt.hold)
			landed := len(stepLines(t, log, 0))
			// Its first look at the hand-off files is at once.
			d := x.start(t, log)
			x.await(t, tt.asked)

			d.ctrlCWhileHeld(t, x, tt.hold, &sync.WaitGroup{})

			require.Equal(t, tt.want, stepLines(t, log, landed), "expected the step under way finished and logged, and none begun")
		})
	}
}
