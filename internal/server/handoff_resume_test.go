// Black-box budget: none; each test is one server rule of a restart that does
// not go through in one pass: a docket stop halfway, a step that cannot be
// logged, and a late report from the new tab.

package server_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// ls --json and restart.opening are left out of what is compared: a resume may
// look for the docket session and log its tab label more than once.
func TestServer_a_docket_restart_resumes_a_session_restart_from_the_last_logged_step(t *testing.T) {
	t.Parallel()
	all := []string{"session.started", "session.closed", "session.replaced"}
	open := []string{}
	left := []string{"claude-1"}
	tests := []struct {
		name    string
		stop    func(e *rexEnv, logDir string)
		calls   []string
		actions []string
		// closable are the sessions then offered "Close tab".
		closable []string
	}{
		{"after the hand-off", func(e *rexEnv, logDir string) { e.stopWithNoTab(logDir, "handoff.complete") },
			[]string{"window new", "block ls", "window close"}, all, open},
		{"with the new tab asked for and open", func(e *rexEnv, logDir string) { e.stopAt(logDir, "restart.opening") },
			[]string{"window ls", "block ls", "window close"}, all, open},
		{"with the new tab asked for and not open", func(e *rexEnv, logDir string) { e.stopWithNoTab(logDir, "restart.opening") },
			[]string{"window ls", "window new", "block ls", "window close"}, all, open},
		{"with the new tab asked for and the docket session gone", func(e *rexEnv, logDir string) {
			e.stopWithNoTab(logDir, "restart.opening")
			e.standIn("ls.json", `{"sessions":[]}`)
		}, []string{"new docket", "window ls", "window new", "block ls", "window close"}, all, open},
		{"after the new tab", func(e *rexEnv, logDir string) { e.stopAt(logDir, "session.started") },
			[]string{"block ls", "window close"}, []string{"session.closed", "session.replaced"}, open},
		{"after the close", func(e *rexEnv, logDir string) { e.stopAt(logDir, "session.closed") },
			[]string{}, []string{"session.replaced"}, open},
		{"after the new tab, the old one split", func(e *rexEnv, logDir string) {
			e.stopAt(logDir, "session.started")
			e.standIn("blocks.json", twoBlocks)
		}, []string{"block ls"}, []string{"session.close-left", "session.replaced"}, left},
		{"after the split tab was left", func(e *rexEnv, logDir string) {
			e.standIn("blocks.json", twoBlocks)
			e.stopAt(logDir, "session.close-left")
		}, []string{}, []string{"session.replaced"}, left},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			tt.stop(e, logDir)
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(time.Minute)
			e.poll(2 * time.Minute)

			require.Equal(t, tt.calls, without(e.newCommands(calls), "ls --json"), "the rex calls left to make")
			require.Equal(t, tt.actions, without(e.newActions(lines), "restart.opening"), "the lines left to log")
			require.Equal(t, map[string]any{"tab": e.openedTabLabel()}, e.lines()[len(e.lines())-1].Data, "replaced by the last tab opened")
			require.Equal(t, tt.closable, e.closables(), "what is offered to close")
		})
	}
}

func TestServer_a_resumed_restart_records_the_tab_under_the_tab_label_logged_before_the_stop(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		stop func(e *rexEnv, logDir string)
	}{
		{"the tab is open", func(e *rexEnv, logDir string) { e.stopAt(logDir, "restart.opening") }},
		{"the tab is not open", func(e *rexEnv, logDir string) { e.stopWithNoTab(logDir, "restart.opening") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			tt.stop(e, logDir)
			tabLabel, lines := e.openingTabLabel(), len(e.lines())

			e.poll(time.Minute)

			started := slices.DeleteFunc(e.newLines(lines), func(l loggedLine) bool { return l.Action != "session.started" })
			require.Equal(t, []loggedLine{{"claude-1", "session.started", map[string]any{"token": tabLabel, "window": "window:w2",
				"project": "docket", "dir": filepath.Join(e.workspace, "docket"), "mode": "auto", "model": "sonnet", "prompt": restartPrompt}}}, started, "the new tab")
			require.Equal(t, windowArgs(tabLabel, filepath.Join(e.workspace, "docket"), "auto", "sonnet", restartPrompt), e.lastWindowNew(), "the last tab rex was asked to open")
		})
	}
}

func TestServer_a_resumed_restart_that_cannot_list_the_windows_opens_nothing_and_lists_again(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	e.standIn("fail-window-ls", "Error: no server\n")
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(time.Minute)
	e.poll(2 * time.Minute)
	failed, failedLines := without(e.newCommands(calls), "ls --json"), e.newActions(lines)
	e.removeStandIn("fail-window-ls")
	e.poll(3 * time.Minute)

	require.Equal(t, []string{"window ls", "window ls"}, failed, "listed at each poll, nothing opened or closed")
	require.Equal(t, []string{}, failedLines, "nothing logged")
	require.Equal(t, []string{"window ls", "window ls", "window ls", "block ls", "window close"}, without(e.newCommands(calls), "ls --json"), "the tab found once listed")
	require.Equal(t, []string{"session.started", "session.closed", "session.replaced"}, e.newActions(lines), "the lines of the restart")
}

func TestServer_a_report_from_the_new_tab_sent_while_a_resumed_restart_looks_for_it_is_linked(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	tabLabel := e.openingTabLabel()
	e.standIn("hold-window-ls", "")
	rexCalls := len(e.rexCalls())
	wait := e.pollInBackground(time.Minute)
	// The list of sessions, then that of the windows.
	e.awaitCalls(rexCalls + 2)

	report := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-2/started", mustJSONString(map[string]string{"tab": tabLabel})))
	// Time for a server that does not make the report wait to answer it.
	require.Never(t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer while the windows are listed")
	e.removeStandIn("hold-window-ls")
	got := e.received(report)
	wait()

	e.requireJSON(`{}`, got, 200)
}

func TestServer_rex_is_not_asked_for_the_new_tab_until_its_tab_label_is_logged(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls, lines := len(e.commands()), len(e.lines())
	// The log fails from after handoff.complete on.
	e.log.onAppend = func() { e.log.fail = true }

	e.poll(0)
	whileFailing := e.newCommands(calls)
	e.log.fail, e.log.onAppend = false, nil
	e.poll(time.Minute)

	require.Equal(t, 0, count(whileFailing, "window new"), "no tab asked for before the line")
	require.Equal(t, []string{"window new", "block ls", "window close"}, without(e.newCommands(calls), "ls --json"), "restarted once it is logged")
	require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.closed", "session.replaced"}, e.newActions(lines), "the lines of the restart")
}

func TestServer_a_step_whose_line_cannot_be_logged_is_not_taken_twice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		// breaks makes the log fail at the line that follows the step.
		breaks func(e *rexEnv)
		after  time.Duration
		calls  []string
	}{
		{"the new tab", handOffFile, func(e *rexEnv) {
			// handoff.complete and restart.opening are written, session.started not.
			appends := 0
			e.log.onAppend = func() {
				appends++
				e.log.fail = appends >= 2
			}
		}, 0, []string{"ls --json", "window new"}},
		{"the request for the hand-off", "half written", func(e *rexEnv) { e.log.fail = true }, 10 * time.Minute, typingCommands},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.file)
			calls := len(e.commands())
			tt.breaks(e)

			e.poll(tt.after)
			e.poll(tt.after + time.Minute)

			require.Equal(t, tt.calls, e.newCommands(calls), "taken once, and no further step")
		})
	}
}

func TestServer_no_tab_is_opened_until_the_hand_off_is_logged(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls := len(e.commands())
	e.log.fail = true

	e.poll(0)
	whileFailing := e.newCommands(calls)
	e.log.fail = false
	e.poll(time.Minute)

	require.Equal(t, []string{}, whileFailing, "no rex call before the line")
	require.Equal(t, restartCommands, e.newCommands(calls), "restarted once it is logged")
}

// allowWindowList removes the stand-in's "fail-window-ls", if it is there.
func (e *rexEnv) allowWindowList() {
	e.t.Helper()
	if err := os.Remove(filepath.Join(e.rex, "fail-window-ls")); err != nil && !os.IsNotExist(err) {
		e.t.Fatal(err)
	}
}

// report sends the report of the new tab's session, claude-2, on its own
// goroutine.
func (e *rexEnv) report(tabLabel string) <-chan sentReply {
	e.t.Helper()
	return e.inBackground(e.t.Context(), pageRequest("/api/sessions/claude-2/started", mustJSONString(map[string]string{"tab": tabLabel})))
}

func TestServer_a_report_from_a_tab_asked_for_before_a_docket_restart_waits_until_the_tab_is_logged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// before runs after the docket restart and before the report.
		before func(e *rexEnv)
	}{
		{"sent before the first poll", func(*rexEnv) {}},
		{"sent between polls while the windows cannot be listed", func(e *rexEnv) {
			e.standIn("fail-window-ls", "Error: no server\n")
			e.poll(time.Minute)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopAt(logDir, "restart.opening")
			tabLabel := e.openingTabLabel()
			tt.before(e)

			report := e.report(tabLabel)
			// Time for a server that does not make the report wait to answer it.
			require.Never(t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer before the tab is logged")
			e.allowWindowList()
			e.poll(2 * time.Minute)
			got := e.received(report)

			e.requireJSON(`{}`, got, 200)
		})
	}
}

// The mod posts again only when it gets no answer, never on a status.
func TestServer_a_report_still_waiting_after_the_rex_time_limit_gets_no_response_and_can_be_sent_again(t *testing.T) {
	t.Parallel()
	const limit = 2 * time.Second
	e, logDir := landedEnv(t, func(s *rexSetup) { s.rex.Limit = limit })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	tabLabel := e.openingTabLabel()

	sent := time.Now()
	first := e.endedWithin(e.report(tabLabel), limit+5*time.Second)
	waited := time.Since(sent)
	e.poll(time.Minute)
	again := e.received(e.report(tabLabel))
	counted := e.scrape()

	require.Error(t, first.err, "no response, got "+strconv.Itoa(first.reply.status)+" "+first.reply.body)
	require.GreaterOrEqual(t, waited, limit, "held for the time limit, waited "+waited.String())
	e.requireJSON(`{}`, again, 200)
	// The dropped request is not counted: only the answered one is.
	requireLine(t, counted, `docket_http_request_seconds_count{route="POST /api/sessions/{session}/started",code="200"} 1`)
}

func TestServer_a_report_from_a_tab_whose_restart_ended_without_it_is_refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// end ends the restart without a tab.
		end func(e *rexEnv)
		// last is the action of the last line the end leaves, that of its entry on
		// the feed for a failure.
		last string
	}{
		{"called off", func(e *rexEnv) { e.asks("claude-1", "Which port?") }, "land.called-off"},
		{"failed", func(e *rexEnv) { e.standIn("fail-window", "Error: no server\n") }, "feed.noted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopWithNoTab(logDir, "restart.opening")
			tabLabel := e.openingTabLabel()
			tt.end(e)
			e.poll(time.Minute)
			ended := e.actions()

			got := e.received(e.report(tabLabel))
			e.restarted()
			replayed := e.received(e.report(tabLabel))

			require.Equal(t, tt.last, ended[len(ended)-1], "the restart ended")
			want := mustJSONString(map[string]string{"error": "no session was started as tab " + tabLabel})
			e.requireJSON(want, got, 404)
			e.requireJSON(want, replayed, 404)
		})
	}
}
