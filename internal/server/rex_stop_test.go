// What a stop, Server.Stopping and then Close, does with the steps docket has
// rex take: a step under way is finished and its line logged, and no other
// begins. cmd/docket/rex_stop_test.go runs the two stops that could double an
// action through the binary's run.
//
// rex is the stand-in of start_test.go.

package server_test

import (
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// stopSeen is what a stop left behind.
type stopSeen struct {
	// Early says that Close returned while rex was still held.
	Early    bool
	Actions  []string
	Commands []string
}

// closeWhileHeld stops the server while the stand-in's file hold keeps rex
// running, then removes it. early says that Close did not wait for that.
func (e *rexEnv) closeWhileHeld(hold string) (early bool) {
	e.t.Helper()
	e.stopping()
	closed := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		defer close(closed)
		e.stop()
	})
	// Time for a Close that does not wait for rex to return.
	select {
	case <-closed:
		early = true
	case <-time.After(200 * time.Millisecond):
	}
	e.removeStandIn(hold)
	select {
	case <-closed:
		group.Wait()
	case <-time.After(closeLimit):
		require.FailNow(e.t, "expected Close to return once rex was done")
	}
	return early
}

// plainRex is startRex with no options.
func plainRex(t *testing.T) *rexEnv {
	t.Helper()
	return startRex(t)
}

// plainClosable is closableEnv with no options.
func plainClosable(t *testing.T) *rexEnv {
	t.Helper()
	return closableEnv(t)
}

// linkedRex is a server whose session claude-1 is linked.
func linkedRex(t *testing.T) *rexEnv {
	t.Helper()
	e := startRex(t)
	e.linked("claude-1")
	return e
}

func TestServer_Close_waits_for_the_rex_step_of_a_request_and_logs_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(t *testing.T) *rexEnv
		send  request
		// hold keeps rex in the call asked, one of the step's.
		hold  string
		asked string
		want  stopSeen
	}{
		{name: "a start", given: plainRex, send: okStart(), hold: "hold", asked: "window new",
			want: stopSeen{Actions: []string{"session.started"}, Commands: []string{"ls --json", "window ls", "window new"}}},
		{name: "a land, in the paste", given: linkedRex, send: pageRequest("/api/sessions/claude-1/land", `{}`), hold: "hold-send", asked: "send -s",
			want: stopSeen{Actions: []string{"land.requested", "land.typed"}, Commands: typingCommands}},
		{name: "the owner ending a session", given: plainClosable, send: closeRequest(closeChange, "claude-1"), hold: "hold-close", asked: "window close",
			want: stopSeen{Actions: []string{"session.closed"}, Commands: []string{"window close"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.given(t)
			e.standIn(tt.hold, "")
			calls, lines := len(e.commands()), len(e.lines())
			sent := e.inBackground(t.Context(), tt.send)
			e.awaitCommand(tt.asked)

			early := e.closeWhileHeld(tt.hold)
			got := stopSeen{Early: early, Actions: e.newActions(lines), Commands: e.newCommands(calls)}
			e.endedWithin(sent, closeLimit)

			require.Equal(t, tt.want, got, "expected Close to wait for the step and its line")
		})
	}
}

func TestServer_a_request_for_the_hand_off_under_way_at_a_stop_is_logged_and_not_typed_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// hold keeps rex in the call asked.
		hold  string
		calls int
	}{
		{"in the paste", "hold-send", 2},
		{"in the Enter", "hold-send-key", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := landedEnv(t)
			e.standIn(tt.hold, "")
			calls, lines, rexCalls := len(e.commands()), len(e.lines()), len(e.rexCalls())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(rexCalls + tt.calls)

			early := e.closeWhileHeld(tt.hold)
			got := stopSeen{Early: early, Actions: e.newActions(lines)}
			wait()
			e.restarted()
			e.poll(20 * time.Minute)
			got.Commands = e.newCommands(calls)

			require.Equal(t, stopSeen{Actions: []string{"handoff.asked-again"}, Commands: typingCommands}, got, "expected the request logged and typed once")
		})
	}
}

func TestServer_a_rex_run_that_never_answers_holds_Close_until_its_time_limit(t *testing.T) {
	t.Parallel()
	const limit = time.Second
	e := startRex(t, func(o *rexSetup) { o.rex.Limit = limit })
	e.standIn("hang", "")
	pids := filepath.Join(e.rex, "pids")
	e.standIn("pids", "")
	t.Cleanup(func() { killAll(t, pids) })
	sent := time.Now()
	start := e.inBackground(t.Context(), okStart())
	awaitCount(t, 1, "rex runs", func() (int, error) {
		ids, err := pidsIn(pids)
		return len(ids), err
	})

	e.stopping()
	requireStops(t, e.stop)
	took := time.Since(sent)

	ids, err := pidsIn(pids)
	require.NoError(t, err, "expected to read the id of the rex process")
	require.ErrorIs(t, syscall.Kill(ids[0], 0), syscall.ESRCH, "expected the rex process %d to have ended", ids[0])
	require.GreaterOrEqual(t, took, limit, "expected Close to return only once the run's limit was over")
	e.endedWithin(start, closeLimit)
}

func TestServer_a_rex_run_ended_by_its_time_limit_takes_the_child_in_its_group_with_it(t *testing.T) {
	t.Parallel()
	// Long enough for the stand-in to have started its child.
	e := startRex(t, func(o *rexSetup) { o.rex.Limit = time.Second })
	e.standIn("child", "")
	pids := filepath.Join(e.rex, "pids")
	t.Cleanup(func() { killAll(t, pids) })

	e.requireRefused(e.exec(okStart()), 400, "rex could not list its sessions: ")

	ids, err := pidsIn(pids)
	require.NoError(t, err, "expected to read the id of the child of rex")
	require.Len(t, ids, 1, "expected one child of rex")
	// Another process reaps it, in its own time.
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(ids[0], 0), syscall.ESRCH) },
		5*time.Second, 10*time.Millisecond, "expected the child of rex, process %d, to have ended", ids[0])
}

// queuedEnv is a server whose sessions claude-1 and claude-2 can both be closed.
func queuedEnv(t *testing.T) *rexEnv {
	t.Helper()
	e := closableEnv(t)
	second := e.started(startRequest("p1:4", "docket", "auto", firstPrompt))
	e.requireOK(e.reportIn("claude-2", second.TabLabel))
	e.landed("claude-2")
	e.writeHandOff(e.setup.logDir, "claude-2", nothingFile)
	e.pollAfterLandOf("claude-2", 0)
	return e
}

func TestServer_a_request_waiting_for_its_turn_at_a_stop_gets_no_answer_and_asks_rex_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(t *testing.T) *rexEnv
		// first is held by the file hold in the call asked, and queued waits
		// behind it.
		first, queued request
		hold          string
		asked         string
		want          stopSeen
	}{
		{name: "a start behind a start", given: plainRex,
			first: okStart(), queued: startRequest("p1:2", "docket", "auto", firstPrompt), hold: "hold", asked: "window new",
			want: stopSeen{Actions: []string{"session.started"}, Commands: []string{"ls --json", "window ls", "window new"}}},
		{name: "a close behind a close", given: queuedEnv,
			first: closeRequest(closeChange, "claude-1"), queued: closeRequest("p1:3", "claude-2"), hold: "hold-close", asked: "window close",
			want: stopSeen{Actions: []string{"session.closed"}, Commands: []string{"window close"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.given(t)
			e.standIn(tt.hold, "")
			calls, lines := len(e.commands()), len(e.lines())
			first := e.inBackground(t.Context(), tt.first)
			e.awaitCommand(tt.asked)
			queued := e.inBackground(t.Context(), tt.queued)
			// Time for the second request to arrive and wait.
			e.neverAskRexPast(len(e.rexCalls()), 300*time.Millisecond)

			e.stopping()
			e.removeStandIn(tt.hold)
			e.endedWithin(first, closeLimit)
			cut := e.endedWithin(queued, closeLimit)
			got := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}

			require.Error(t, cut.err, "expected no answer to the queued request, got %d %s", cut.reply.status, cut.reply.body)
			require.Equal(t, tt.want, got, "expected only the step under way taken and logged")
		})
	}
}

func TestServer_a_stopping_server_begins_no_rex_step_for_a_request(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(t *testing.T) *rexEnv
		send  request
	}{
		{"a start", plainRex, okStart()},
		{"a land", linkedRex, pageRequest("/api/sessions/claude-1/land", `{}`)},
		{"the owner's close", plainClosable, closeRequest(closeChange, "claude-1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.given(t)
			calls, lines := len(e.commands()), len(e.lines())
			e.stopping()

			cut := e.endedWithin(e.inBackground(t.Context(), tt.send), closeLimit)
			got := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}

			require.Error(t, cut.err, "expected no answer, got %d %s", cut.reply.status, cut.reply.body)
			require.Equal(t, stopSeen{Actions: []string{}, Commands: []string{}}, got, "expected nothing asked or logged")
		})
	}
}

func TestServer_a_stop_while_the_successors_tab_opens_leaves_the_old_tab_to_the_next_start(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.standIn("hold", "")
	calls, lines, rexCalls := len(e.commands()), len(e.lines()), len(e.rexCalls())
	wait := e.pollInBackground(0)
	// The list of sessions, then the new tab.
	e.awaitCalls(rexCalls + 2)

	e.stopping()
	e.removeStandIn("hold")
	wait()
	stopped := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}
	calls, lines = len(e.commands()), len(e.lines())
	e.restarted()
	e.poll(time.Minute)
	resumed := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}

	require.Equal(t, stopSeen{Actions: []string{"handoff.complete", "restart.opening", "session.started"}, Commands: []string{"ls --json", "window new"}}, stopped, "expected the tab opened and logged, and no close begun")
	require.Equal(t, stopSeen{Actions: []string{"session.closed", "session.replaced"}, Commands: []string{"block ls", "window close"}}, resumed, "expected the next start to close the old tab")
}

func TestServer_docket_stopped_while_a_restart_lists_the_blocks_of_the_old_tab_logs_what_follows_before_it_exits(t *testing.T) {
	t.Parallel()
	listed := []string{"ls --json", "window new", "block ls"}
	logged := []string{"handoff.complete", "restart.opening", "session.started"}
	tests := []struct {
		name string
		// blocks is what rex lists, "" for one block.
		blocks string
		want   stopSeen
	}{
		{"a split tab", twoBlocks,
			stopSeen{Actions: slices.Concat(logged, []string{"session.close-left", "session.replaced"}), Commands: listed}},
		{"a tab of one block", "",
			stopSeen{Actions: slices.Concat(logged, []string{"session.closed", "session.replaced"}), Commands: restartCommands}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standInUnlessEmpty("blocks.json", tt.blocks)
			e.standIn("hold-block-ls", "")
			calls, lines := len(e.commands()), len(e.lines())
			wait := e.pollInBackground(0)
			e.awaitCommand("block ls")

			early := e.closeWhileHeld("hold-block-ls")
			got := stopSeen{Early: early, Actions: e.newActions(lines), Commands: e.newCommands(calls)}
			wait()

			require.Equal(t, tt.want, got, "expected Close to wait for the list and what follows it")
		})
	}
}

// standInUnlessEmpty is standIn, but writes no file for "".
func (e *rexEnv) standInUnlessEmpty(name, content string) {
	e.t.Helper()
	if content != "" {
		e.standIn(name, content)
	}
}

func TestServer_a_restart_waiting_behind_a_page_start_at_a_stop_takes_no_step(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.standIn("hold", "")
	calls, lines, rexCalls := len(e.commands()), len(e.lines()), len(e.rexCalls())
	start := e.inBackground(t.Context(), startRequest("p1:2", "docket", "auto", firstPrompt))
	// The list of sessions, the look for the tab, then the new tab.
	e.awaitCalls(rexCalls + 3)
	wait := e.pollInBackground(0)
	// The restart's last line before it waits for its turn.
	e.awaitAction("handoff.complete")

	e.stopping()
	e.removeStandIn("hold")
	e.endedWithin(start, closeLimit)
	wait()
	got := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}

	require.Equal(t, stopSeen{Actions: []string{"handoff.complete", "session.started"}, Commands: []string{"ls --json", "window ls", "window new"}}, got, "expected only the page start's tab opened and logged")
}

func TestServer_a_stop_keeps_the_watch_from_the_next_landings_step(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.linked("claude-2")
	e.landed("claude-2")
	e.standIn("hold-send-key", "")
	lines, rexCalls := len(e.lines()), len(e.rexCalls())
	// Late enough that both sessions are to be asked, claude-1 first.
	wait := e.pollInBackground(11 * time.Minute)
	e.awaitCalls(rexCalls + 3)

	e.stopping()
	e.removeStandIn("hold-send-key")
	wait()
	got := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(rexCalls)}

	require.Equal(t, stopSeen{Actions: []string{"handoff.asked-again"}, Commands: typingCommands}, got, "expected only claude-1 asked for %s", filepath.Base(handOffPath(logDir, "claude-1")))
}
