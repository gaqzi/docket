// Black-box budget: none; each test is one server rule of what docket does
// while a landing waits for its hand-off (asking for it again after ten
// minutes, holding back while the session waits, an Enter held back, and
// Server.Watch, which repeats the poll, until Close), of a land refused
// because the session waits, or of a poll that rex fails, which writes why to
// stderr.

package server_test

import (
	"os"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const askFailed = "rex could not ask for the hand-off: Error: no server"

// askedAgain is the rex calls and the log lines of a poll that types the request
// for claude-1's hand-off, or of one that does not.
func askedAgain(typed bool, logDir string) ([][]string, []loggedLine) {
	if !typed {
		return [][]string{}, []loggedLine{}
	}
	return typingCalls("block:b1", askAgainMessage(logDir, "claude-1")),
		[]loggedLine{{"claude-1", "handoff.asked-again", map[string]any{}}}
}

func TestServer_docket_asks_for_the_hand_off_once_ten_minutes_after_the_land(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after time.Duration
		// between runs before the poll.
		between func(e *rexEnv)
		typed   bool
		label   map[string]any
	}{
		{"just before ten minutes", 10*time.Minute - time.Nanosecond, func(*rexEnv) {}, false, landingLabel},
		{"at ten minutes", 10 * time.Minute, func(*rexEnv) {}, true, note(waitingForHandOff)},
		{"at ten minutes after a docket restart", 10 * time.Minute, func(e *rexEnv) { e.restarted() }, true, note(waitingForHandOff)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.between(e)
			calls, lines := len(e.rexCalls()), len(e.lines())
			wantCalls, wantLines := askedAgain(tt.typed, logDir)

			e.poll(tt.after)

			require.Equal(t, wantCalls, e.rexCallsAfter(calls), "the rex calls of the poll")
			require.Equal(t, wantLines, e.newLines(lines), "the lines of the poll")
			require.Equal(t, tt.label, e.label("claude-1"), "what the board shows")
		})
	}
}

func TestServer_after_asking_again_docket_waits_with_no_limit_for_the_hand_off(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", "half written")
	e.poll(10 * time.Minute)
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(20 * time.Minute)
	e.restarted()
	e.poll(48 * time.Hour)
	waited := e.newCommands(calls)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(72 * time.Hour)

	require.Equal(t, []string{}, waited, "nothing typed again")
	require.Equal(t, restartCommands, e.newCommands(calls), "restarted once the file is complete")
	require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.closed", "session.replaced"}, e.newActions(lines), "the lines of the restart")
}

func TestServer_a_hand_off_complete_before_docket_asks_again_is_not_asked_for(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after time.Duration
	}{
		{"a second before ten minutes", 10*time.Minute - time.Second},
		{"first polled after ten minutes", 11 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			calls := len(e.commands())

			e.poll(tt.after)
			e.poll(20 * time.Minute)

			require.Equal(t, restartCommands, e.newCommands(calls), "the restart and nothing typed")
		})
	}
}

func TestServer_a_request_for_the_hand_off_that_rex_cannot_type_shows_the_failure_and_is_not_tried_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		fails string
		calls []string
		// stderr is what the failure writes there.
		stderr string
	}{
		{"the tab cannot be found", "fail-window-ls", []string{"window ls"},
			"cannot ask session claude-1 for its hand-off: rex could not list the windows of session docket: Error: no server\n"},
		{"the message cannot be sent", "fail-send", []string{"window ls", "send -s"},
			"cannot ask session claude-1 for its hand-off: rex could not send to block block:b1: Error: no server\n"},
		{"Enter cannot be sent", "fail-send-key", typingCommands,
			"cannot ask session claude-1 for its hand-off: rex could not press Enter in block block:b1: Error: no server\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, _ := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
			e.standIn(tt.fails, "Error: no server\n")
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(10 * time.Minute)
			e.removeStandIn(tt.fails)
			e.poll(20 * time.Minute)
			e.restarted()
			e.poll(30 * time.Minute)

			require.Equal(t, tt.calls, e.newCommands(calls), "tried once")
			require.Equal(t, []loggedLine{{"claude-1", "handoff.ask-failed", map[string]any{"error": askFailed}}, e.askFailedLine(askFailed)}, e.newLines(lines), "the failure logged")
			require.Equal(t, note(askFailed), e.label("claude-1"), "the failure shown")
			require.Equal(t, tt.stderr, stderr.String(), "the failure written to stderr")
		})
	}
}

func TestServer_a_poll_that_rex_fails_writes_why_to_stderr(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	// With a tab asked for and not logged, the poll must list the windows.
	e.standIn("fail-window-ls", "Error: no server\n")

	e.poll(time.Minute)

	require.Equal(t, "cannot go on with the landing of session claude-1: rex could not list the windows of session docket: Error: no server\n", stderr.String(), "the failed poll written to stderr")
}

func TestServer_a_hand_off_completed_after_the_request_for_it_failed_restarts_the_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("fail-send", "Error: no server\n")
	e.poll(10 * time.Minute)
	calls := len(e.commands())

	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(11 * time.Minute)

	require.Equal(t, restartCommands, e.newCommands(calls), "the restart")
	require.Equal(t, noLabel, e.label("claude-1"), "the failed request no longer shown")
}

func TestServer_a_land_of_a_waiting_session_types_and_logs_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		state string
	}{
		{"on a permission prompt", prompted},
		{"on a dialog", `{"status":"waiting","waitingFor":"dialog open","project":"/work/shop"}`},
		{"with nothing named", `{"status":"waiting","project":"/work/shop"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.linked("claude-1")
			e.requireOK(e.state("claude-1", tt.state))
			calls, lines := e.commands(), e.logged()

			refused := e.land("claude-1")
			loggedByRefusal, typedByRefusal := e.logged(), typed(e.commands()[len(calls):])
			e.requireOK(e.state("claude-1", busy))
			again := e.land("claude-1")

			e.requireNotLanded(cannotType, refused)
			require.Equal(t, lines, loggedByRefusal, "nothing logged by the refused land")
			require.Equal(t, []string(nil), typedByRefusal, "nothing typed")
			e.requireJSON(`{}`, again, 200)
		})
	}
}

func TestServer_a_session_that_starts_waiting_as_the_land_is_pasted_gets_no_Enter(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	e.standIn("hold-send", "")
	calls, rexCalls := len(e.commands()), len(e.rexCalls())
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCalls(rexCalls + 2)

	e.requireOK(e.state("claude-1", prompted))
	e.removeStandIn("hold-send")
	got := e.received(land)

	e.requireNotLanded(cannotType, got)
	require.Equal(t, []string{"window ls", "send -s"}, e.newCommands(calls), "no Enter")
	require.Equal(t, []string{"session.started", "session.linked", "land.requested", "session.state", "land.failed"}, e.actions(), "the failure logged")
}

func TestServer_the_request_for_the_hand_off_is_held_while_the_session_waits(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.requireOK(e.state("claude-1", prompted))
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.poll(10 * time.Minute)
	e.poll(time.Hour)
	heldCalls, heldLines := e.rexCallsAfter(calls), e.newLines(lines)
	e.requireOK(e.state("claude-1", busy))
	e.poll(time.Hour)
	e.poll(2 * time.Hour)

	require.Equal(t, [][]string{}, heldCalls, "nothing typed while waiting")
	require.Equal(t, []loggedLine{}, heldLines, "nothing logged while waiting")
	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "typed once it no longer waits")
	require.Equal(t, []string{"session.state", "handoff.asked-again"}, e.newActions(lines), "logged when typed")
}

func TestServer_a_hand_off_completed_while_the_session_waits_restarts_it_and_types_nothing(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.requireOK(e.state("claude-1", prompted))
	calls := len(e.commands())
	e.poll(10 * time.Minute)

	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(11 * time.Minute)
	e.requireOK(e.state("claude-1", busy))
	e.poll(12 * time.Minute)

	require.Equal(t, restartCommands, e.newCommands(calls), "the restart alone")
}

// startedOverdue stops docket, dates every line of its log long ago, so that a
// request for a hand-off is overdue, and starts it again.
func (e *rexEnv) startedOverdue() {
	e.t.Helper()
	e.srv.Close()
	raw, err := os.ReadFile(e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	aged := regexp.MustCompile(`"at":"[^"]*"`).ReplaceAllString(string(raw), `"at":"2026-01-01T00:00:00Z"`)
	writeFile(e.t, e.path, aged)
	e.serve()
}

func TestServer_an_overdue_request_for_the_hand_off_is_typed_once_10_seconds_after_docket_starts(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	calls, lines := len(e.rexCalls()), len(e.lines())
	e.startedOverdue()

	e.clock.advance(10*time.Second - time.Millisecond)
	e.docket.Poll(t.Context())
	early := e.rexCallsAfter(calls)
	e.clock.advance(time.Millisecond)
	e.docket.Poll(t.Context())
	e.clock.advance(time.Hour)
	e.docket.Poll(t.Context())

	require.Equal(t, [][]string{}, early, "nothing typed within 10 seconds of the start")
	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "typed once after them")
	require.Equal(t, []string{"handoff.asked-again"}, e.newActions(lines), "logged when typed")
}

func TestServer_a_waiting_state_posted_just_after_docket_starts_holds_back_an_overdue_request(t *testing.T) {
	t.Parallel()
	e, _ := landedEnv(t)
	calls := len(e.rexCalls())
	e.startedOverdue()

	e.clock.advance(time.Second)
	e.docket.Poll(t.Context())
	e.requireOK(e.state("claude-1", prompted))
	e.clock.advance(9 * time.Second)
	e.docket.Poll(t.Context())

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "nothing typed")
}

func TestServer_a_request_whose_Enter_was_held_back_gets_only_Enter_once_the_session_no_longer_waits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// enter steers the stand-in before Enter is sent.
		enter func(e *rexEnv)
		line  loggedLine
		label map[string]any
		// noted is the action of the entry on the feed that follows, if any.
		noted []string
	}{
		{"Enter is sent", func(*rexEnv) {},
			loggedLine{"claude-1", "handoff.asked-again", map[string]any{}}, note(waitingForHandOff), nil},
		{"Enter cannot be sent", func(e *rexEnv) { e.standIn("fail-send-key", "Error: no server\n") },
			loggedLine{"claude-1", "handoff.ask-failed", map[string]any{"error": askFailed}}, note(askFailed), []string{"feed.noted"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.standIn("hold-send", "")
			rexCalls, lines := len(e.rexCalls()), len(e.lines())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(rexCalls + 2)
			e.requireOK(e.state("claude-1", prompted))
			e.removeStandIn("hold-send")
			wait()
			e.poll(11 * time.Minute)
			held, heldLines := e.rexCallsAfter(rexCalls), e.newActions(lines)

			e.requireOK(e.state("claude-1", busy))
			tt.enter(e)
			e.poll(12 * time.Minute)
			e.poll(13 * time.Minute)

			typing := typingCalls("block:b1", askAgainMessage(logDir, "claude-1"))
			require.Equal(t, typing[:2], held, "pasted and no Enter while waiting")
			require.Equal(t, []string{"session.state", "handoff.pasted"}, heldLines, "the paste alone logged, once, while waiting")
			require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the paste")
			require.Equal(t, typing, e.rexCallsAfter(rexCalls), "pasted once, then Enter alone")
			require.Equal(t, append([]string{"session.state", "handoff.pasted", "session.state", tt.line.Action}, tt.noted...), e.newActions(lines), "logged after Enter")
			require.Equal(t, tt.line, e.lines()[lines+3], "the line of the request")
			require.Equal(t, tt.label, e.label("claude-1"), "what the board shows")
		})
	}
}

func TestServer_Watch_follows_the_lands_again_after_its_first_pass(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.linked("claude-2")
	e.landed("claude-2")
	// claude-2 is followed after claude-1, so its line shows that the first pass
	// has read for claude-1's file.
	e.writeHandOff(logDir, "claude-2", nothingFile)
	e.docket.Watch(t.Context())
	e.awaitLine("claude-2", "handoff.complete")

	e.writeHandOff(logDir, "claude-1", nothingFile)

	e.awaitLine("claude-1", "handoff.complete")
}

func TestServer_Close_ends_the_watch(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.docket.Watch(t.Context())
	e.awaitLine("claude-1", "handoff.complete")

	requireStops(t, e.stop)
}

// The log line of the paste cannot be written, so only this docket's memory
// keeps the request from being pasted a second time.
func TestServer_an_Enter_held_back_whose_log_line_failed_is_pressed_alone_once_the_session_no_longer_waits(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("hold-send", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	wait := e.pollInBackground(10 * time.Minute)
	e.awaitCalls(calls + 2)
	e.requireOK(e.state("claude-1", prompted))
	e.log.fail = true
	e.removeStandIn("hold-send")
	wait()
	e.log.fail = false

	e.requireOK(e.state("claude-1", busy))
	e.poll(11 * time.Minute)

	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "pasted once, then Enter alone")
	require.Equal(t, []string{"session.state", "session.state", "handoff.asked-again"}, e.newActions(lines), "no line for the paste")
}

func TestServer_an_Enter_held_back_before_a_docket_stop_is_pressed_alone_once_the_session_no_longer_waits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// stop ends the paste, held in "hold-send", and stops docket.
		stop func(e *rexEnv, wait func())
	}{
		{"a stop after the paste", func(e *rexEnv, wait func()) {
			e.removeStandIn("hold-send")
			wait()
			e.stopping()
			e.stop()
		}},
		{"a stop while the paste is under way", func(e *rexEnv, wait func()) {
			e.closeWhileHeld("hold-send")
			wait()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.standIn("hold-send", "")
			calls, lines := len(e.rexCalls()), len(e.lines())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(calls + 2)
			e.requireOK(e.state("claude-1", prompted))
			tt.stop(e, wait)

			e.restarted()
			e.poll(20 * time.Minute)
			held, heldLines := e.rexCallsAfter(calls), e.newActions(lines)
			e.requireOK(e.state("claude-1", busy))
			e.poll(21 * time.Minute)
			e.poll(22 * time.Minute)

			typing := typingCalls("block:b1", askAgainMessage(logDir, "claude-1"))
			require.Equal(t, typing[:2], held, "nothing typed by the new docket while waiting")
			require.Equal(t, []string{"session.state", "handoff.pasted"}, heldLines, "the paste logged, once")
			require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the paste")
			require.Equal(t, typing, e.rexCallsAfter(calls), "pasted once, then Enter alone")
			require.Equal(t, []string{"session.state", "handoff.pasted", "session.state", "handoff.asked-again"}, e.newActions(lines), "logged after Enter")
		})
	}
}

func TestServer_an_Enter_held_back_before_a_docket_restart_is_dropped_with_its_land(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("hold-send", "")
	rexCalls, lines := len(e.rexCalls()), len(e.lines())
	wait := e.pollInBackground(10 * time.Minute)
	e.awaitCalls(rexCalls + 2)
	e.requireOK(e.state("claude-1", prompted))
	e.removeStandIn("hold-send")
	wait()
	e.restarted()
	e.asks("claude-1", "Which port?")
	e.requireOK(e.state("claude-1", busy))
	e.poll(11 * time.Minute)
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	calls := len(e.rexCalls())

	e.landed("claude-1")
	e.poll(10 * time.Minute)

	want := slices.Concat(
		typingCalls("block:b1", landMessage(logDir, "claude-1")),
		typingCalls("block:b1", askAgainMessage(logDir, "claude-1")))
	require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the first land's paste")
	require.Equal(t, want, e.rexCallsAfter(calls), "the new land typed, then its own request pasted and submitted")
}
