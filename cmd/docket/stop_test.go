// A Ctrl-C signals every process of the terminal's process group, as does a
// closed terminal with SIGHUP. Each test starts the binary in a group of its own
// with a stand-in bd on PATH and signals that group: a Ctrl-C and a SIGHUP with
// a priority change's bd update hanging, a Ctrl-C with a prefix lookup hanging,
// and a SIGHUP to a docket started ignoring it. How the server ends each kind of
// bd run is in internal/server/close_test.go, and for bd update in
// internal/server/priority_test.go.

package main_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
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

	"docket/internal/testsetup"
)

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
echo $$ >> 'RUNS'
exec sleep 30
`
)

// groupDocket is the binary, leading a process group of its own.
type groupDocket struct {
	base string
	cmd  *exec.Cmd
	// ended is closed once stderr has been read to its end.
	ended  chan struct{}
	stderr strings.Builder
	// log is the path of the session log.
	log string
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
	bin := t.TempDir()
	d := &groupDocket{
		ended: make(chan struct{}), log: filepath.Join(t.TempDir(), "log.jsonl"),
		runs: filepath.Join(bin, "runs"), children: filepath.Join(bin, "children"),
	}
	script = strings.NewReplacer("RUNS", d.runs, "CHILDREN", d.children).Replace(script)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "bd"), []byte(script), 0o755), "expected to write the stand-in bd")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	// env execs the binary, which keeps the process id and the group.
	d.cmd = exec.CommandContext(ctx, "env", hangup, docketBinary, "-listen", "127.0.0.1", "-port", "0", "-log", d.log, "-sessions", t.TempDir())
	d.cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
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
	case <-time.After(5 * time.Second):
		require.FailNow(t, "expected a start-up line within 5s")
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
	body, err := json.Marshal(map[string]any{"session": "s1", "project": project, "source": "story-1", "kind": "story", "briefing": "b",
		"asks": []map[string]any{{"question": "Q?", "options": []string{"a", "b"}, "recommendation": "a", "why": "w"}}})
	require.NoError(t, err, "expected the ask to marshal")
	res, err := http.Post(d.base+"/api/asks", "application/json", strings.NewReader(string(body)))
	require.NoError(t, err, "expected the ask to be answered")
	require.NoError(t, res.Body.Close(), "expected the answer to close")
	require.Equal(t, http.StatusOK, res.StatusCode, "expected the ask to be posted")
	board, err := http.Get(d.base + "/api/board")
	require.NoError(t, err, "expected the board to be served")
	require.NoError(t, board.Body.Close(), "expected the board to close")
	return project
}

// awaitPrefixAl waits until the board lists the prefix al.
func (d *groupDocket) awaitPrefixAl(t *testing.T) {
	t.Helper()
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		res, err := http.Get(d.base + "/api/board")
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

// stopBy signals the binary's group with sig, waits for the binary to end and
// returns all it wrote to stderr.
func (d *groupDocket) stopBy(t *testing.T, sig syscall.Signal) string {
	t.Helper()
	d.signalGroup(t, sig)
	select {
	case <-d.ended:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "expected docket to end within 5s of the signal", "signal %v", sig)
	}
	require.NoError(t, d.cmd.Wait(), "expected docket to end cleanly at %v", sig)
	return d.stderr.String()
}

// requireEventuallyGone requires the process to be gone, or to go: one that
// docket is not the parent of is reaped by another, in its own time.
func requireEventuallyGone(t *testing.T, pid int, what string) {
	t.Helper()
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
		5*time.Second, 10*time.Millisecond, "expected %s, process %d, to have ended", what, pid)
}

// hungChange is a priority change whose bd update hangs.
type hungChange struct {
	d *groupDocket
	// bd and child are the process ids of the bd update and of its child.
	bd, child int
	// before is the session log before the signal.
	before []string
	// answered receives how the change's request ended, once requests is done.
	answered chan error
	requests sync.WaitGroup
}

// Close waits for the change's request.
func (c *hungChange) Close() { c.requests.Wait() }

// startHungChange starts the binary and posts a priority change that hangs.
func startHungChange(t *testing.T) *hungChange {
	t.Helper()
	d := startGroupDocket(t, hungUpdateBd)
	project := d.postProjectAsk(t)
	d.awaitPrefixAl(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+"/api/beads/al-1/priority?project="+url.QueryEscape(project), strings.NewReader(`{"priority":1}`))
	require.NoError(t, err, "expected a priority change")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	// One place for the one send, so it does not block when nobody receives.
	c := &hungChange{d: d, answered: make(chan error, 1)}
	// Registered after cancel, so it runs before it: the binary's end, or the
	// deadline, ends the request.
	t.Cleanup(c.Close)
	c.requests.Go(func() {
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			err = res.Body.Close()
		}
		c.answered <- err
	})
	c.bd = awaitRecorded(t, d.runs, "expected the change to start bd update")
	c.child = awaitRecorded(t, d.children, "expected bd to start its child")
	requireOwnGroup(t, c.bd)
	c.before = readLogLines(t, d.log)
	return c
}

// requireStopEndsIt stops docket with sig and requires that to end the bd
// update and its child, and the change to get no answer and no log line.
func (c *hungChange) requireStopEndsIt(t *testing.T, sig syscall.Signal) {
	t.Helper()

	stderr := c.d.stopBy(t, sig)
	// The binary's end has ended the request.
	c.requests.Wait()

	require.ErrorIs(t, syscall.Kill(c.bd, 0), syscall.ESRCH, "expected bd to have ended when docket had")
	requireEventuallyGone(t, c.child, "the child of bd")
	require.Error(t, <-c.answered, "expected the change's connection dropped with no answer")
	require.Equal(t, c.before, readLogLines(t, c.d.log), "expected nothing logged for the change")
	require.Equal(t, "docket on "+c.d.base+"/\n", stderr, "expected only the start-up line on stderr")
}

func TestDocket_at_a_Ctrl_C_ends_the_bd_update_it_is_running_and_answers_the_change_nothing(t *testing.T) {
	t.Parallel()
	c := startHungChange(t)

	c.requireStopEndsIt(t, syscall.SIGINT)
}

func TestDocket_at_a_hangup_ends_the_bd_update_it_is_running_and_answers_the_change_nothing(t *testing.T) {
	t.Parallel()
	c := startHungChange(t)

	c.requireStopEndsIt(t, syscall.SIGHUP)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+"/api/board", nil)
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

	stderr := d.stopBy(t, syscall.SIGINT)

	require.ErrorIs(t, syscall.Kill(bd, 0), syscall.ESRCH, "expected bd to have ended when docket had")
	require.Equal(t, "docket on "+d.base+"/\n", stderr, "expected only the start-up line on stderr")
}
