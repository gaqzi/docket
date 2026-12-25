// Black-box budget: none; each test is one server rule of POST
// /api/sessions/{session}/off, the mod's post that docket is off in a session:
// what it logs and refuses, that it holds the Enter of a land being pasted, and
// that the session gets no request for its hand-off for the rest of that
// landing. The mod's post is tested in mod/hooks/register.test.tsx.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1 (block:b1) and docket has typed a land into it.

package server_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func docketOffRequest(session string) request {
	return request{method: "POST", path: "/api/sessions/" + session + "/off", headers: map[string]string{"Content-Type": "application/json"}}
}

// turnsOff is the mod's post that docket is off in the session.
func (e *rexEnv) turnsOff(session string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(docketOffRequest(session)), 200)
}

func docketOffLine(session string) loggedLine {
	return loggedLine{session, "session.docket-off", map[string]any{}}
}

// idle is the state of a session that has finished its turn.
const idle = `{"status":"idle","project":"/work/shop"}`

// After a /clear whose ended post is lost, the last state is idle and the off
// post is all docket gets. A later state is the session resumed elsewhere.
func TestServer_docket_off_holds_the_reminder_after_a_lost_end_and_after_a_later_state(t *testing.T) {
	t.Parallel()
	e, _ := landedEnv(t)
	e.requireOK(e.state("claude-1", idle))
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.turnsOff("claude-1")
	e.poll(10 * time.Minute)
	e.poll(time.Hour)
	e.requireOK(e.state("claude-1", idle))
	e.poll(2 * time.Hour)
	e.poll(3 * time.Hour)

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "nothing typed for the rest of the landing")
	stateAfterOff := loggedLine{"claude-1", "session.state", map[string]any{"status": "idle", "project": "/work/shop"}}
	require.Equal(t, []loggedLine{docketOffLine("claude-1"), stateAfterOff}, e.newLines(lines), "the off post, then the state though it equals the one before the off")
	require.Equal(t, landingLabel, e.label("claude-1"), "still shown landing")
}

func TestServer_docket_off_still_holds_the_reminder_after_a_docket_restart_and_a_later_state(t *testing.T) {
	t.Parallel()
	e, _ := landedEnv(t)
	e.turnsOff("claude-1")
	calls := len(e.rexCalls())

	e.restarted()
	e.poll(10 * time.Minute)
	e.requireOK(e.state("claude-1", busy))
	e.restarted()
	e.poll(time.Hour)

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "nothing typed, before the state or after it")
}

func TestServer_docket_turned_off_as_the_request_for_the_hand_off_is_pasted_holds_its_Enter(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("hold-send", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	wait := e.pollInBackground(10 * time.Minute)
	e.awaitCalls(calls + 2)

	e.turnsOff("claude-1")
	e.removeStandIn("hold-send")
	wait()
	e.poll(11 * time.Minute)
	e.requireOK(e.state("claude-1", busy))
	e.poll(12 * time.Minute)
	e.poll(13 * time.Minute)

	pasteOnly := typingCalls("block:b1", askAgainMessage(logDir, "claude-1"))[:2]
	require.Equal(t, pasteOnly, e.rexCallsAfter(calls), "pasted and no Enter, also after a later state")
	require.Equal(t, []string{"session.docket-off", "handoff.pasted", "session.state"}, e.newActions(lines), "the paste alone logged for the request")
	require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the paste")
}

func TestServer_docket_turned_off_as_the_land_is_pasted_holds_its_Enter_and_fails_the_land(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.standIn("hold-send", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCalls(calls + 2)

	e.turnsOff("claude-1")
	e.removeStandIn("hold-send")
	got := e.received(land)

	e.requireNotLanded(cannotType, got)
	pasteOnly := typingCalls("block:b1", landMessage(logDir, "claude-1"))[:2]
	require.Equal(t, pasteOnly, e.rexCallsAfter(calls), "pasted and no Enter")
	require.Equal(t, []string{"land.requested", "session.docket-off", "land.failed"}, e.newActions(lines), "the failure logged")
}

func TestServer_a_new_land_lifts_the_hold_of_docket_off_on_the_reminder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given takes the linked claude-1 to docket off and not landing.
		given func(e *rexEnv)
	}{
		{"off before any land", func(e *rexEnv) { e.turnsOff("claude-1") }},
		{"off during a landing then called off", func(e *rexEnv) {
			e.landed("claude-1")
			e.turnsOff("claude-1")
			e.asks("claude-1", "Which port?")
			e.poll(0)
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t)
			e.linked("claude-1")
			tt.given(e)
			calls := len(e.rexCalls())

			e.landed("claude-1")
			e.poll(10 * time.Minute)

			want := slices.Concat(
				typingCalls("block:b1", landMessage(logDir, "claude-1")),
				typingCalls("block:b1", askAgainMessage(logDir, "claude-1")))
			require.Equal(t, want, e.rexCallsAfter(calls), "the land typed, then its reminder")
		})
	}
}

func TestServer_a_hand_off_completed_with_docket_off_still_restarts_the_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.turnsOff("claude-1")
	calls := len(e.commands())

	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(time.Minute)

	require.Equal(t, restartCommands, e.newCommands(calls), "the restart")
}

func TestServer_docket_off_in_a_session_it_does_not_know_is_logged_and_holds_no_other_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.turnsOff("claude-9")
	logged := e.newLines(lines)
	e.poll(10 * time.Minute)

	require.Equal(t, []loggedLine{docketOffLine("claude-9")}, logged, "the one line of the post")
	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "claude-1 asked for its hand-off")
}

func TestServer_refuses_an_off_post_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		session     string
		contentType string
		status      int
		want        string
	}{
		{"not posted as JSON", "claude-1", "text/plain", 415, "Content-Type must be application/json"},
		{"a session id that is not one", strings.Repeat("s", 129), "application/json", 400, "session must be 1 to 128"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			lines := e.logged()

			got := e.exec(request{method: "POST", path: "/api/sessions/" + tt.session + "/off", headers: map[string]string{"Content-Type": tt.contentType}})

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}
