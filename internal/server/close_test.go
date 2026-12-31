// What Close does with the work the server has in the background, the prefix
// lookups and the sends to push devices, and with the bd runs of requests; and
// what ending a bd run does to its process group.
//
// The stand-in bd of startHung is the script a test gives it. The bd that hangs
// appends its process id to a file and then sleeps far past every wait for it
// to end, under a time limit of a minute, so that only Close can end it in time,
// except in the test of the time limit. The test of the second lookup of a
// failed one uses the stand-in bd of beads_test.go, whose lookup fails.

package server_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
	"docket/internal/testsetup"
)

const (
	hungBd = `#!/bin/sh
echo $$ >> 'RUNS'
exec sleep 30
`
	// hungBdWithChild also leaves a child that holds its output.
	hungBdWithChild = `#!/bin/sh
sleep 30 &
echo $! >> 'CHILDREN'
echo $$ >> 'RUNS'
exec sleep 30
`
	// hungBdWithHolder also leaves a process in a group of its own, which holds
	// its output and which ending bd does not reach. bd's id is recorded once
	// that process is started, so that a recorded run is one that has it.
	hungBdWithHolder = `#!/bin/sh
bash -c 'set -m; sleep 30 & echo $! >> "$0"; echo "$1" >> "$2"; wait' 'HOLDERS' $$ 'RUNS' &
exec sleep 30
`
	// hungRequestBd answers a prefix lookup with the name of the project's
	// folder, hangs on the command HUNG once the file HANG is there, and
	// otherwise lists nothing.
	hungRequestBd = `#!/bin/sh
if [ "$1" = config ]; then echo "${PWD##*/}"; exit 0; fi
if [ "$1" != HUNG ] || [ ! -f 'HANG' ]; then echo '[]'; exit 0; fi
echo $$ >> 'RUNS'
exec sleep 30
`
	// recordingBd answers at once and records each run that is no prefix lookup.
	recordingBd = `#!/bin/sh
if [ "$1" = config ]; then echo "${PWD##*/}"; exit 0; fi
echo $$ >> 'RUNS'
echo '[]'
`
)

// closeLimit is how long Close may take.
const closeLimit = 2 * time.Second

// requireStops requires stop to return within closeLimit. It never waits for a
// stuck one.
func requireStops(t *testing.T, stop func()) {
	t.Helper()
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		stop()
		close(done)
	})
	select {
	case <-done:
		group.Wait()
	case <-time.After(closeLimit):
		require.FailNow(t, "expected Close to return within "+closeLimit.String())
	}
}

// pidsIn reads the process ids the stand-in bd wrote to the file.
func pidsIn(path string) ([]int, error) {
	raw, err := os.ReadFile(path)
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

// killAll kills what is left of the processes whose ids the files hold.
func killAll(t *testing.T, paths ...string) {
	t.Helper()
	var errs []error
	for _, path := range paths {
		pids, err := pidsIn(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("read the process ids in %s: %w", path, err))
		}
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGKILL) //nolint:errcheck // the process has ended already unless the test failed (agreed cleanup-failure-dropped)
		}
	}
	require.NoError(t, errors.Join(errs...), "cleanup: expected to read every process id")
}

type hungEnv struct {
	*env

	projects []string
	runs     string
	children string
	stderr   *syncBuffer
	// hang is the file that lets hungRequestBd hang.
	hang string
	// requests are the goroutines of the requests sent off the test's goroutine.
	requests sync.WaitGroup
}

// Close waits for the requests sent off the test's goroutine.
func (e *hungEnv) Close() {
	e.requests.Wait()
}

// startHung starts a server whose bd is the script, with a session on the board
// for each of the projects. No board has been asked for, so no lookup has
// started.
func startHung(t *testing.T, script string, projects int) *hungEnv {
	t.Helper()
	return startHungWithLimit(t, script, projects, time.Minute)
}

// startHungWithLimit is startHung with limit ending each bd run.
func startHungWithLimit(t *testing.T, script string, projects int, limit time.Duration) *hungEnv {
	t.Helper()
	e := &hungEnv{}
	// Registered first, so it runs last, once the test's context, which the
	// requests are sent on, has ended them.
	t.Cleanup(e.Close)
	root := t.TempDir()
	runs, children := filepath.Join(root, "runs"), filepath.Join(root, "children")
	require.NoError(t, os.WriteFile(runs, nil, 0o644), "setup: write the file of runs")
	require.NoError(t, os.WriteFile(children, nil, 0o644), "setup: write the file of children")
	holders := filepath.Join(root, "holders")
	require.NoError(t, os.WriteFile(holders, nil, 0o644), "setup: write the file of holders")
	hang := filepath.Join(root, "hang")
	script = strings.NewReplacer("RUNS", runs, "CHILDREN", children, "HOLDERS", holders, "HANG", hang).Replace(script)
	bd := filepath.Join(root, "bd")
	testsetup.WriteScript(t, bd, script)
	l, err := log.Open(filepath.Join(root, "log.jsonl"), logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	stderr := &syncBuffer{}
	srv := httptest.NewTestServer(t, nil)
	h, err := server.New(fl, &testClock{}, docketURL, filepath.Join(root, "reports"), server.Bd{Path: bd, Limit: limit}, pathGit, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), server.WithStderr(stderr))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	stop := sync.OnceFunc(h.Close)
	t.Cleanup(stop)
	t.Cleanup(srv.Close)
	// Registered last, so it runs first and frees a Close stuck on a bd.
	t.Cleanup(func() { killAll(t, runs, children, holders) })
	e.env = &env{t: t, log: fl, srv: srv, stop: stop}
	e.runs, e.children, e.stderr = runs, children, stderr
	e.hang = hang
	for i := range projects {
		project := t.TempDir()
		got := e.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project = "s"+strconv.Itoa(i), project }))
		require.Equal(t, 200, got.status, "expected the ask to be posted, got body %s", got.body)
		e.projects = append(e.projects, project)
	}
	return e
}

// awaitRuns waits until bd has been started n times.
func (e *hungEnv) awaitRuns(n int) {
	e.t.Helper()
	awaitCount(e.t, n, "bd runs", func() (int, error) {
		pids, err := pidsIn(e.runs)
		return len(pids), err
	})
}

// neverMoreRuns requires bd to be started no more than n times over a while.
func (e *hungEnv) neverMoreRuns(n int) {
	e.t.Helper()
	var seen testsetup.LastSeen
	require.Never(e.t, func() bool {
		pids, err := pidsIn(e.runs)
		seen.Set("%d (%v)", len(pids), err)
		return err != nil || len(pids) > n
	}, 300*time.Millisecond, 10*time.Millisecond, "expected no more than %d bd runs, got %v", n, &seen)
}

// requireEnded requires every bd process that was started to be gone.
func (e *hungEnv) requireEnded() {
	e.t.Helper()
	requireGone(e.t, e.runs)
}

// requireGone requires every process whose id the file holds to be gone.
func requireGone(t *testing.T, path string) {
	t.Helper()
	pids, err := pidsIn(path)
	require.NoError(t, err, "expected to read the ids of the bd processes")
	for _, pid := range pids {
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected the bd process %d to have ended", pid)
	}
}

// awaitChildrenGone waits until every child bd left in its group is gone. They
// are not children of the server, so another process reaps them, in its own
// time.
func (e *hungEnv) awaitChildrenGone() {
	e.t.Helper()
	pids, err := pidsIn(e.children)
	require.NoError(e.t, err, "expected to read the ids of the children of bd")
	require.Eventually(e.t, func() bool {
		return !slices.ContainsFunc(pids, func(pid int) bool { return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
	}, 5*time.Second, 10*time.Millisecond, "expected the children of bd %v to have ended", pids)
}

// requireRunCount requires bd to have recorded exactly n runs.
func (e *hungEnv) requireRunCount(n int) {
	e.t.Helper()
	pids, err := pidsIn(e.runs)
	require.NoError(e.t, err, "expected to read the ids of the bd processes")
	require.Len(e.t, pids, n, "expected %d bd runs", n)
}

// awaitProjectPrefixes waits until the board lists the prefix of each project,
// which the stand-in bd gives as the name of its folder.
func (e *hungEnv) awaitProjectPrefixes() {
	e.t.Helper()
	var names []string
	for _, project := range e.projects {
		names = append(names, filepath.Base(project))
	}
	slices.Sort(names)
	raw, err := json.Marshal(names)
	require.NoError(e.t, err, "setup: marshal the prefixes")
	want := `"prefixes":` + string(raw)
	var seen testsetup.LastSeen
	require.Eventually(e.t, func() bool {
		got, err := e.tryBoard()
		seen.Set("%s (%v)", got.body, err)
		return err == nil && strings.Contains(got.body, want)
	}, 30*time.Second, 20*time.Millisecond, "expected the board to hold %s, last got %v%v", want, &seen, backlogAtFailure{e.env})
}

// sendGet sends a GET of the path off the test's goroutine. The channel it
// returns is closed once the request has ended, however it ended.
func (e *hungEnv) sendGet(path string) <-chan struct{} {
	e.t.Helper()
	req := e.newRequest(request{method: "GET", path: path}, http.NoBody)
	ended := make(chan struct{})
	e.requests.Go(func() {
		defer close(ended)
		e.roundTrip(req)
	})
	return ended
}

func beadPath(e *hungEnv) string {
	return "/api/beads/" + filepath.Base(e.projects[0]) + "-1?project=" + url.QueryEscape(e.projects[0])
}

func backlogPath(*hungEnv) string { return "/api/backlog" }

// 6 projects for bd list: 4 have theirs running and 2 wait for a place.
func TestServer_Close_ends_a_bd_run_of_a_request_waits_for_it_and_starts_none_waiting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		command  string
		projects int
		path     func(*hungEnv) string
		running  int
	}{
		{"bd show of a bead", "show", 1, beadPath, 1},
		{"bd list of the backlog", "list", 6, backlogPath, 4},
		{"bd ready of the backlog", "ready", 1, backlogPath, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startHung(t, strings.Replace(hungRequestBd, "HUNG", tt.command, 1), tt.projects)
			e.awaitProjectPrefixes()
			require.NoError(t, os.WriteFile(e.hang, nil, 0o644), "setup: let bd hang")
			ended := e.sendGet(tt.path(e))
			e.awaitRuns(tt.running)

			requireStops(t, e.stop)

			e.requireEnded()
			requireClosed(t, ended, "expected the request to end")
			e.requireRunCount(tt.running)
		})
	}
}

func TestServer_Close_leaves_a_bd_run_of_a_later_request_not_started(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path func(*hungEnv) string
	}{
		{"bd show of a bead", beadPath},
		{"bd list and bd ready of the backlog", backlogPath},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startHung(t, recordingBd, 1)
			e.awaitProjectPrefixes()
			requireStops(t, e.stop)

			ended := e.sendGet(tt.path(e))

			requireClosed(t, ended, "expected the request to end")
			e.requireRunCount(0)
		})
	}
}

// The lookup is the run: its limit is long enough for the stand-in to have
// started its child.
func TestServer_a_bd_run_ended_by_its_time_limit_takes_the_child_in_its_group_with_it(t *testing.T) {
	t.Parallel()
	e := startHungWithLimit(t, hungBdWithChild, 1, 2*time.Second)

	e.board()
	e.awaitRuns(1)

	e.awaitChildrenGone()
}

func TestServer_Close_ends_the_running_and_the_queued_lookups_and_waits_for_them(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		script string
	}{
		{"a bd that never answers", hungBd},
		{"a bd that leaves a child in its group holding its output", hungBdWithChild},
		{"a bd that leaves a child outside its group holding its output", hungBdWithHolder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startHung(t, tt.script, 6)
			board := e.within(time.Second, "the board", e.tryBoard)
			e.awaitRuns(4)
			e.neverMoreRuns(4)

			requireStops(t, e.stop)

			e.requireEnded()
			e.awaitChildrenGone()
			e.neverMoreRuns(4)
			require.Equal(t, 200, board.status, "expected the board to be answered while its lookups run")
			require.Empty(t, e.stderr.String(), "expected nothing on stderr")
		})
	}
}

// requireNoLookupLeft requires a priority change for each project to be refused
// for good: one of a project with a lookup still counted is to be sent again.
func (e *hungEnv) requireNoLookupLeft() {
	e.t.Helper()
	for i, project := range e.projects {
		got := e.exec(priorityRequest("p1:"+strconv.Itoa(i), "al-1", project, 1))

		require.Equal(e.t, "docket cannot confirm that al-1 is a bead of "+project, e.errorText(got, 400),
			"expected the change for project %d to be refused for good", i)
	}
}

// Which projects' lookups wait for their turn is not known, so every project's
// change is sent.
func TestServer_Close_counts_a_lookup_still_waiting_for_its_turn_as_ended(t *testing.T) {
	t.Parallel()
	e := startHung(t, hungBd, 6)
	e.board()
	e.awaitRuns(4)
	e.neverMoreRuns(4)

	requireStops(t, e.stop)

	e.requireNoLookupLeft()
}

func TestServer_Close_leaves_a_lookup_asked_for_afterwards_not_started(t *testing.T) {
	t.Parallel()
	e := startHung(t, hungBd, 1)
	requireStops(t, e.stop)

	got := e.board()

	e.neverMoreRuns(0)
	require.Equal(t, 200, got.status, "expected the board to be answered, got body %s", got.body)
}

// heldPush holds each send until it is cancelled, then until finish is called,
// and then ends it with answer. A send that finish reaches before its cancel
// fails.
type heldPush struct {
	answer   func(*http.Request) (*http.Response, error)
	reached  chan struct{}
	finished chan struct{}
	finish   func()
}

func newHeldPush(answer func(*http.Request) (*http.Response, error)) *heldPush {
	// One place for the one send of a test.
	h := &heldPush{answer: answer, reached: make(chan struct{}, 1), finished: make(chan struct{})}
	h.finish = sync.OnceFunc(func() { close(h.finished) })
	return h
}

func (h *heldPush) RoundTrip(r *http.Request) (*http.Response, error) {
	h.reached <- struct{}{}
	select {
	case <-r.Context().Done():
	case <-h.finished:
		return nil, errors.New("finished before the send was cancelled")
	}
	<-h.finished
	return h.answer(r)
}

// requireStopsOnlyOnceFinished requires stop not to return while the send it
// cancelled is still held, and to return within closeLimit once it is finished.
func requireStopsOnlyOnceFinished(t *testing.T, stop func(), push *heldPush) {
	t.Helper()
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		stop()
		close(done)
	})
	require.Never(t, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}, 200*time.Millisecond, 10*time.Millisecond, "expected Close to wait for the send")
	push.finish()
	select {
	case <-done:
		group.Wait()
	case <-time.After(closeLimit):
		require.FailNow(t, "expected Close to return within "+closeLimit.String())
	}
}

func cancelled(r *http.Request) (*http.Response, error) { return nil, r.Context().Err() }

func goneDevice(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusGone, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
}

// startSending starts a server with one device and a send to it that push
// holds.
func startSending(t *testing.T, push *heldPush, stderr *syncBuffer) *env {
	t.Helper()
	e, p := notifying(t, withPush(&http.Client{Transport: push}), withStderr(stderr))
	t.Cleanup(push.finish)
	e.turnOn("p1:1", p.device(t, "phone"))
	e.ask("s1", "story-1", "Which port?")
	requireClosed(t, push.reached, "expected the send to start")
	return e
}

// requireClosed requires a value on ch, or ch closed, within 5s.
func requireClosed(t *testing.T, ch <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		require.FailNow(t, message)
	}
}

func TestServer_Close_ends_a_send_still_running_waits_for_it_and_prints_nothing(t *testing.T) {
	t.Parallel()
	push, stderr := newHeldPush(cancelled), &syncBuffer{}
	e := startSending(t, push, stderr)

	requireStopsOnlyOnceFinished(t, e.stop, push)

	require.Empty(t, stderr.String(), "expected nothing on stderr for a send that Close ended")
}

func TestServer_Close_waits_for_a_device_found_gone_to_be_logged_as_forgotten(t *testing.T) {
	t.Parallel()
	push, stderr := newHeldPush(goneDevice), &syncBuffer{}
	e := startSending(t, push, stderr)
	e.stopping()

	requireStopsOnlyOnceFinished(t, e.stop, push)

	require.Len(t, e.lines(forgottenAction), 1, "expected one "+forgottenAction+" line when Close returned")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func refusedSend(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusInternalServerError, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
}

func TestServer_Close_still_prints_a_send_the_push_service_refused_as_docket_stops(t *testing.T) {
	t.Parallel()
	push, stderr := newHeldPush(refusedSend), &syncBuffer{}
	e := startSending(t, push, stderr)
	e.stopping()

	requireStopsOnlyOnceFinished(t, e.stop, push)

	require.True(t, strings.HasPrefix(stderr.String(), "cannot notify a device of the asks of session s1"),
		"expected the refused send on stderr, got %q", stderr)
}

func TestServer_Close_leaves_a_send_asked_for_afterwards_not_started(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	e.turnOn("p1:1", p.device(t, "phone"))
	requireStops(t, e.stop)

	e.ask("s1", "story-1", "Which port?")

	p.requireQuiet(t)
}

func TestServer_Close_ending_a_lookup_prints_nothing_and_shows_no_failure_on_the_backlog(t *testing.T) {
	t.Parallel()
	e := startHung(t, hungBd, 1)
	e.board()
	e.awaitRuns(1)
	requireStops(t, e.stop)

	got := e.do("GET", "/api/backlog", "", "")

	e.requireJSON(`{"projects":[],"reportBeads":[]}`, got, 200)
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

// A lookup whose bd says nothing prints its cause just before it records the
// failure, and Close waits for it: the second lookup is then due.
func TestServer_Close_leaves_no_lookup_to_start_afterwards_not_the_second_of_a_failed_one(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b := startBeadWithStderr(t, "", stderr)
	failing := b.project("failing", "")
	b.write(failing, ".prefixfail", "")
	b.ask("s1", failing)
	b.board()
	awaitText(t, stderr)
	requireStops(t, b.stop)
	b.ask("s2", b.project("unseen", "un"))

	backlog := b.backlog()
	change := b.exec(priorityRequest("p1:1", "al-1", failing, 1))

	b.neverMoreLookups(1, 300*time.Millisecond, nil)
	b.requireJSON(backlogOf(fmt.Sprintf(`{"project":%q,"name":"failing","beads":[],"error":"bd could not list the beads: bd config get issue_prefix failed: exit status 1"}`, failing)), backlog, 200)
	b.requireError(change, 400, "docket cannot confirm that al-1 is a bead of "+failing)
	require.Equal(t, "bd config get issue_prefix in "+failing+": exit status 1\n", stderr.String(), "expected only the line of the lookup before Close")
}
