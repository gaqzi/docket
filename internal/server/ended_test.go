// Black-box budget: an ended post that marks the session, logs one line and
// still shows after a restart is the happy path of POST
// /api/sessions/{session}/ended. A post that is not well formed, which has to
// log nothing, is the unhappy one. Each other test is one server rule of
// "ended" and "replacedBy" on the board, whether the route, a close or a
// restart of the session sets them, of what an end does to a landing under way,
// or of what it does to the waiting flag. The page's mark is tested with the page,
// and the mod's post in mod/hooks/register.test.tsx.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1, so a restart opens window:w2.

package server_test

import (
	"maps"
	"net/http/httptrace"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type marks = map[string]any

var endedMark = marks{"ended": true}

func endedRequest(session string) request {
	return request{method: "POST", path: "/api/sessions/" + session + "/ended", headers: map[string]string{"Content-Type": "application/json"}}
}

// ends is the mod's post that the session has ended.
func (e *rexEnv) ends(session string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(endedRequest(session)), 200)
}

func endedLine(session string) loggedLine {
	return loggedLine{session, "session.ended", map[string]any{}}
}

// marks is what the board says of the session's land and end, each key only
// when the board holds it.
func (e *rexEnv) marks(session string) marks {
	e.t.Helper()
	got := marks{}
	for _, s := range e.bareSessions("/api/board") {
		if s["session"] != session {
			continue
		}
		for _, k := range []string{"ended", "replacedBy", "landing", "landNote", "closable"} {
			if v, ok := s[k]; ok {
				got[k] = v
			}
		}
		return got
	}
	e.t.Fatalf("expected the board to hold %s", session)
	return nil
}

// stackOf is the entry of a session docket started, without its cards, with
// the marks.
func (e *rexEnv) stackOf(session string, m marks) map[string]any {
	s := e.linkedSession(session)
	delete(s, "cards")
	maps.Copy(s, m)
	return s
}

// successorOf is stackOf for the session a restart of claude-1 started.
func (e *rexEnv) successorOf(session string) map[string]any {
	return e.stackOf(session, marks{"firstPrompt": restartPrompt})
}

// replaced has docket restart claude-1 from its hand-off, up to the
// session.replaced line.
func (e *rexEnv) replaced(logDir string) {
	e.t.Helper()
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)
}

func (e *rexEnv) replacedByTab() marks { return marks{"replacedBy": e.openedToken()} }

func TestServer_an_ended_post_marks_the_session_ended_keeps_its_cards_and_logs_one_line(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	e.asks("claude-1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	lines := len(e.lines())

	got := e.exec(endedRequest("claude-1"))
	logged, shown, cards := e.newLines(lines), e.bareSessions("/api/board"), e.stacks("/api/board")
	e.restarted()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{endedLine("claude-1")}, logged, "the one line of the post")
	require.Equal(t, []map[string]any{e.stackOf("claude-1", endedMark)}, shown, "the session marked ended")
	require.Equal(t, []stack{{Session: "claude-1", Cards: []string{"c1:answered"}}}, cards, "the answered card still on its stack")
	require.Equal(t, []map[string]any{e.stackOf("claude-1", endedMark)}, e.bareSessions("/api/board"), "still ended after a docket restart")
}

func TestServer_refuses_an_ended_post_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		session     string
		contentType string
		status      int
		want        string
	}{
		{"not posted as JSON", "claude-1", "text/plain", 415, "Content-Type must be application/json"},
		{"a session id that is not one", "..%2Fvictim", "application/json", 400, "session must be 1 to 128"},
		{"a session of 129 characters", strings.Repeat("s", 129), "application/json", 400, "session must be 1 to 128"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.linked("claude-1")
			lines := e.logged()

			got := e.exec(request{method: "POST", path: "/api/sessions/" + tt.session + "/ended", headers: map[string]string{"Content-Type": tt.contentType}})

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_an_ended_post_marks_only_its_session_also_one_docket_did_not_start(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	e.asks("claude-1", "Which port?")
	e.asks("s2", "Which host?")

	e.ends("s2")

	require.Equal(t, marks{}, e.marks("claude-1"), "neither ended nor replaced")
	require.Equal(t, endedMark, e.marks("s2"), "the session docket did not start")
}

func TestServer_each_ended_post_logs_a_line(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	lines := len(e.lines())

	e.ends("claude-1")
	e.ends("claude-1")

	require.Equal(t, []loggedLine{endedLine("claude-1"), endedLine("claude-1")}, e.newLines(lines), "a line for each post")
	require.Equal(t, endedMark, e.marks("claude-1"), "still ended")
}

func TestServer_an_ended_post_of_a_session_docket_has_never_seen_is_logged_and_adds_no_stack(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	lines := len(e.lines())

	got := e.exec(endedRequest("s9"))
	logged, shown := e.newLines(lines), e.bareSessions("/api/board")
	changes := e.bareSessions(since(lines))
	e.restarted()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{endedLine("s9")}, logged, "the post logged")
	require.Equal(t, []map[string]any{e.stackOf("claude-1", marks{})}, shown, "no stack for it")
	require.Equal(t, []map[string]any{}, changes, "nothing of it in the changes")
	require.Equal(t, shown, e.bareSessions("/api/board"), "no stack for it after a docket restart")
}

func TestServer_a_removed_session_that_posts_its_end_stays_removed(t *testing.T) {
	t.Parallel()
	e := mixedEnv(t)
	e.removed(removeChange, "s1")
	lines := len(e.lines())

	got := e.exec(endedRequest("s1"))
	logged, shown, changes := e.newLines(lines), e.stacks("/api/board"), e.stacks(since(lines))
	e.restarted()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{endedLine("s1")}, logged, "the post logged")
	require.Equal(t, []stack{otherStack}, shown, "the session still removed")
	require.Equal(t, []stack{}, changes, "nothing of it in the changes")
	require.Equal(t, []stack{otherStack}, e.stacks("/api/board"), "still removed after a docket restart")
}

func TestServer_the_board_marks_a_session_replaced_before_ended_and_ended_before_its_land(t *testing.T) {
	t.Parallel()
	const calledOff = "landing called off: new thread c1"
	endedAndClosable := func(*rexEnv) marks { return marks{"ended": true, "closable": true} }
	ended := func(*rexEnv) marks { return endedMark }
	endedBeside := func(text string) func(*rexEnv) marks {
		return func(*rexEnv) marks { return marks{"ended": true, "landNote": text} }
	}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		want  func(e *rexEnv) marks
	}{
		{"ends while landing", func(e *rexEnv, _ string) { e.ends("claude-1") }, ended},
		{"ends while waiting for the hand-off", func(e *rexEnv, _ string) {
			e.poll(10 * time.Minute)
			e.ends("claude-1")
		}, ended},
		{"ends after docket could not ask for the hand-off", func(e *rexEnv, _ string) {
			e.standIn("fail-send", "Error: no server\n")
			e.poll(10 * time.Minute)
			e.ends("claude-1")
		}, endedBeside(askFailed)},
		{"ends after its landing was called off", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.poll(0)
			e.ends("claude-1")
		}, endedBeside(calledOff)},
		{"ends with its hand-off finished and a card docket has not looked at", func(e *rexEnv, logDir string) {
			e.asks("claude-1", "Which port?")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.ends("claude-1")
			e.poll(0)
		}, endedBeside(calledOff)},
		{"ends with a card docket has not looked at and no hand-off", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.ends("claude-1")
		}, endedBeside(calledOff)},
		{"ends, reports in again, lands and docket asks for the hand-off", func(e *rexEnv, _ string) {
			e.ends("claude-1")
			e.reportsBack("claude-1")
			e.landed("claude-1")
			e.poll(10 * time.Minute)
		}, ended},
		{"ends after its restart failed", func(e *rexEnv, logDir string) {
			e.standIn("fail-window", "Error: no server\n")
			e.replaced(logDir)
			e.ends("claude-1")
		}, endedBeside(openFailed)},
		{"ends with its hand-off finished, and the restart then fails", func(e *rexEnv, logDir string) {
			e.standIn("fail-window", "Error: no server\n")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.ends("claude-1")
			e.poll(0)
		}, endedBeside(openFailed)},
		{"ends once landed, its tab open", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.ends("claude-1")
		}, endedAndClosable},
		{"ends with nothing to hand over that docket has not looked at", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.ends("claude-1")
		}, endedAndClosable},
		{"ends, then writes that there is nothing to hand over", func(e *rexEnv, logDir string) {
			e.ends("claude-1")
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
		}, ended},
		{"ends, and the owner answers its card", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.poll(0)
			e.ends("claude-1")
			e.requireOK(e.answer("c1", "8080"))
		}, endedBeside(calledOff)},
		{"landed and closed by the owner", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
		}, ended},
		{"ends, then is closed by the owner", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.ends("claude-1")
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
		}, ended},
		{"closed by the owner, then ends", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
			e.ends("claude-1")
		}, ended},
		{"its tab closed by a restart that stopped there", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			e.cutAfter("session.closed")
		}, ended},
		{"replaced, its tab closed", func(e *rexEnv, logDir string) { e.replaced(logDir) }, (*rexEnv).replacedByTab},
		{"replaced, then ends", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			e.ends("claude-1")
		}, (*rexEnv).replacedByTab},
		{"ends with its hand-off finished, then is replaced", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.ends("claude-1")
			e.poll(0)
		}, (*rexEnv).replacedByTab},
		{"replaced, its tab still open", func(e *rexEnv, logDir string) {
			e.standIn("fail-close", "Error: no server\n")
			e.replaced(logDir)
		}, func(e *rexEnv) marks {
			return marks{"replacedBy": e.openedToken(), "landNote": closeFailed, "closable": true}
		}},
		{"replaced with its tab still open, then ends", func(e *rexEnv, logDir string) {
			e.standIn("fail-close", "Error: no server\n")
			e.replaced(logDir)
			e.ends("claude-1")
		}, func(e *rexEnv) marks { return marks{"replacedBy": e.openedToken(), "closable": true} }},
		{"replaced, then posts an ask", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			e.asks("claude-1", "Which port?")
		}, (*rexEnv).replacedByTab},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)

			shown := e.marks("claude-1")
			e.restarted()

			require.Equal(t, tt.want(e), shown, "the marks of claude-1")
			require.Equal(t, tt.want(e), e.marks("claude-1"), "the marks after a docket restart")
		})
	}
}

func TestServer_an_ask_clears_ended(t *testing.T) {
	t.Parallel()
	landedOnly := marks{"landNote": "landed"}
	tests := []struct {
		name string
		// end ends the landed session claude-1, whose tab is open.
		end func(e *rexEnv)
	}{
		{"after the ended post", func(e *rexEnv) { e.ends("claude-1") }},
		{"after the owner's close", func(e *rexEnv) { e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			tt.end(e)
			before := e.marks("claude-1")["ended"]

			e.asks("claude-1", "Which port?")
			shown := e.marks("claude-1")
			e.restarted()

			require.Equal(t, any(true), before, "ended before the ask")
			require.Equal(t, landedOnly, shown, "no longer ended")
			require.Equal(t, landedOnly, e.marks("claude-1"), "no longer ended after a docket restart")
		})
	}
}

func TestServer_a_replaced_session_names_the_session_latest_linked_from_the_new_tab(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.replaced(logDir)
	token := e.openedToken()
	before := e.marks("claude-1")

	e.requireOK(e.reportIn("claude-2", token))
	linked := e.marks("claude-1")
	e.requireOK(e.reportIn("claude-3", token))
	relinked := e.marks("claude-1")
	e.restarted()

	require.Equal(t, marks{"replacedBy": token}, before, "the token before the successor reports in")
	require.Equal(t, marks{"replacedBy": "claude-2"}, linked, "the successor once it reports in")
	require.Equal(t, marks{"replacedBy": "claude-3"}, relinked, "the session that reported in from the tab last")
	require.Equal(t, marks{"replacedBy": "claude-3"}, e.marks("claude-1"), "the same after a docket restart")
}

func TestServer_a_changes_reply_carries_a_session_whose_mark_changed_after_the_seq(t *testing.T) {
	t.Parallel()
	alone := func(m marks) func(e *rexEnv) []map[string]any {
		return func(e *rexEnv) []map[string]any { return []map[string]any{e.stackOf("claude-1", m)} }
	}
	tests := []struct {
		name string
		// given makes the mark's line, the last one of the log.
		given func(e *rexEnv, logDir string)
		want  func(e *rexEnv) []map[string]any
	}{
		{"the ended post", func(e *rexEnv, _ string) { e.ends("claude-1") }, alone(endedMark)},
		{"the ended post of a waiting session", func(e *rexEnv, _ string) {
			e.requireOK(e.state("claude-1", prompted))
			e.ends("claude-1")
		}, alone(endedMark)},
		{"the owner's close of a waiting session", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.requireOK(e.state("claude-1", prompted))
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
		}, alone(endedMark)},
		{"the owner's close", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
		}, alone(endedMark)},
		{"docket's close of the old tab", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			e.cutAfter("session.closed")
		}, alone(endedMark)},
		{"the replacement", func(e *rexEnv, logDir string) { e.replaced(logDir) },
			func(e *rexEnv) []map[string]any { return []map[string]any{e.stackOf("claude-1", e.replacedByTab())} }},
		{"the successor reporting in", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			e.requireOK(e.reportIn("claude-2", e.openedToken()))
		}, func(e *rexEnv) []map[string]any {
			return []map[string]any{e.stackOf("claude-1", marks{"replacedBy": "claude-2"}), e.successorOf("claude-2")}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			seq := len(e.lines())

			before := e.bareSessions(since(seq - 1))
			at := e.bareSessions(since(seq))

			require.Equal(t, tt.want(e), before, "the changes since before the line")
			require.Equal(t, []map[string]any{}, at, "nothing since the line")
		})
	}
}

func TestServer_a_replaced_session_keeps_its_answered_card_on_its_stack(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.replaced(logDir)
	e.asks("claude-1", "Which port?")
	e.requireOK(e.answer("c1", "a"))

	shown := e.stacks("/api/board")
	e.restarted()

	require.Equal(t, []stack{{Session: "claude-1", Cards: []string{"c1:answered"}}}, shown, "the card of the replaced session")
	require.Equal(t, shown, e.stacks("/api/board"), "the card after a docket restart")
}

// reportsBack has the session report in once more from the tab it last linked.
func (e *rexEnv) reportsBack(session string) {
	e.t.Helper()
	tab := ""
	for _, l := range e.lines() {
		if l.Session == session && l.Action == "session.linked" {
			tab, _ = l.Data["tab"].(string)
		}
	}
	e.requireOK(e.reportIn(session, tab))
}

// landsAgain has claude-1, ended and back with its card c1, report in from its
// tab, land once more and hand off.
func (e *rexEnv) landsAgain(logDir string) {
	e.t.Helper()
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	e.reportsBack("claude-1")
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)
}

func TestServer_an_end_with_no_finished_hand_off_calls_the_landing_off(t *testing.T) {
	t.Parallel()
	noFile := func(*rexEnv, string) {}
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		// after runs after the end.
		after func(e *rexEnv)
		// back is what the board says once the session posts an ask.
		back marks
	}{
		{"before docket asks for the hand-off", noFile, stays, marks{}},
		{"before docket asks, then a docket restart", noFile, (*rexEnv).restarted, marks{}},
		{"with half a hand-off written", func(e *rexEnv, logDir string) { e.writeHandOff(logDir, "claude-1", "half written") }, stays, marks{}},
		{"after docket asked for the hand-off", func(e *rexEnv, _ string) { e.poll(10 * time.Minute) }, stays, marks{}},
		{"after docket could not ask for the hand-off", func(e *rexEnv, _ string) {
			e.standIn("fail-send", "Error: no server\n")
			e.poll(10 * time.Minute)
			e.removeStandIn("fail-send")
		}, stays, marks{"landNote": askFailed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			calls, lines := e.commands(), len(e.lines())

			e.ends("claude-1")
			tt.after(e)
			e.poll(10 * time.Minute)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(time.Hour)
			polledCalls, logged := e.commands(), e.newLines(lines)
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")
			e.poll(2 * time.Hour)
			afterAsk := e.newActions(lines + 1)

			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed after the end")
			require.Equal(t, []loggedLine{endedLine("claude-1")}, logged, "no step of the landing logged after the end")
			require.Equal(t, tt.back, back, "no label of the landing under way")
			require.Equal(t, []string{"asks.posted"}, afterAsk, "no landing left to call off")
			e.landsAgain(logDir)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
		})
	}
}

func TestServer_an_end_while_the_land_is_with_rex_starts_no_land(t *testing.T) {
	t.Parallel()
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// The land is held in the rex call of the stand-in file hold, the last
		// of submitted.
		hold      string
		submitted []string
		// between runs once the land request has ended.
		between func(e *rexEnv)
	}{
		{"looking for the tab", "hold-window-ls", []string{"window ls"}, stays},
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, stays},
		{"in the paste, then a docket restart", "hold-send", []string{"window ls", "send -s"}, (*rexEnv).restarted},
		{"in the Enter", "hold-send-key", typingCommands, stays},
		{"in the Enter, then a docket restart", "hold-send-key", typingCommands, (*rexEnv).restarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t)
			e.linked("claude-1")
			e.standIn(tt.hold, "")
			before := len(e.commands())
			land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
			e.awaitCalls(before + len(tt.submitted))

			e.ends("claude-1")
			e.removeStandIn(tt.hold)
			e.received(land)
			calls, lines := e.commands(), len(e.lines())
			submitted := e.newCommands(before)
			tt.between(e)
			e.pollAt(time.Now().Add(time.Hour))
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.pollAt(time.Now().Add(2 * time.Hour))
			polledCalls, logged := e.commands(), e.newLines(lines)
			atEnd := e.marks("claude-1")
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")

			require.Equal(t, tt.submitted, submitted, "nothing typed after the call under way")
			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed by later polls")
			require.Equal(t, []loggedLine{}, logged, "nothing logged by later polls")
			require.Equal(t, endedMark, atEnd, "ended alone")
			require.Equal(t, marks{}, back, "back and not landing")
			e.landsAgain(logDir)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
		})
	}
}

// The first landing of claude-1 is called off after its hand-off is complete, by
// a card posted while the new tab opens, so docket still holds that hand-off.
func TestServer_an_end_during_a_land_after_a_called_off_one_starts_no_land(t *testing.T) {
	t.Parallel()
	// The label of the first landing stays beside "ended".
	const calledOff = "landing called off: new thread c1"
	tests := []struct {
		name string
		// The second land is held in the rex call of the stand-in file hold,
		// the last of submitted.
		hold      string
		submitted []string
		// actions is what is logged from the end on: a land.typed line logged
		// after the end starts no land.
		actions []string
	}{
		{"looking for the tab", "hold-window-ls", []string{"window ls"}, []string{"session.ended"}},
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, []string{"session.ended", "land.failed"}},
		{"in the Enter", "hold-send-key", typingCommands, []string{"session.ended", "land.typed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standIn("hold", "")
			rexCalls := len(e.rexCalls())
			wait := e.pollInBackground(0)
			e.awaitCalls(rexCalls + 2)
			e.asks("claude-1", "Which port?")
			e.removeStandIn("hold")
			wait()
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
			first := e.marks("claude-1")
			e.standIn(tt.hold, "")
			before := len(e.commands())
			land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
			e.awaitCalls(before + len(tt.submitted))
			ending := len(e.lines())

			e.ends("claude-1")
			e.removeStandIn(tt.hold)
			e.received(land)
			calls, submitted := e.commands(), e.newCommands(before)
			e.pollAt(time.Now().Add(time.Hour))
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.pollAt(time.Now().Add(2 * time.Hour))
			polledCalls, logged := e.commands(), e.newActions(ending)
			atEnd := e.marks("claude-1")
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")

			require.Equal(t, marks{"landNote": calledOff}, first, "the first landing called off")
			require.Equal(t, tt.submitted, submitted, "nothing typed after the call under way")
			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed by later polls")
			require.Equal(t, tt.actions, logged, "the lines from the end on")
			require.Equal(t, marks{"ended": true, "landNote": calledOff}, atEnd, "ended, not landing")
			require.Equal(t, marks{"landNote": calledOff}, back, "back and not landing")
			e.requireOK(e.withdraw("claude-1", `["c2"]`))
			e.reportsBack("claude-1")
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(0)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.newCommands(len(calls)), "a new land typed and followed")
		})
	}
}

func TestServer_an_end_while_the_request_for_the_hand_off_is_under_way_presses_no_Enter(t *testing.T) {
	t.Parallel()
	// whileHeld ends claude-1 during the rex call, enterDue after it, when the
	// request is pasted and its Enter held back.
	whileHeld := func(e *rexEnv, release func()) int {
		lines := len(e.lines())
		e.ends("claude-1")
		release()
		return lines
	}
	enterDue := func(e *rexEnv, release func()) int {
		e.requireOK(e.state("claude-1", prompted))
		release()
		lines := len(e.lines())
		e.ends("claude-1")
		return lines
	}
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// The request is held in the rex call of the stand-in file hold, the
		// last of want.
		hold string
		want []string
		// end returns the number of lines logged before the end.
		end   func(e *rexEnv, release func()) int
		after func(e *rexEnv)
	}{
		{"looking for the tab", "hold-window-ls", []string{"window ls"}, whileHeld, stays},
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, whileHeld, stays},
		{"in the paste, then a docket restart", "hold-send", []string{"window ls", "send -s"}, whileHeld, (*rexEnv).restarted},
		{"pasted, its Enter due", "hold-send", []string{"window ls", "send -s"}, enterDue, stays},
		{"pasted, its Enter due, then a docket restart", "hold-send", []string{"window ls", "send -s"}, enterDue, (*rexEnv).restarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
			e.standIn(tt.hold, "")
			before, rexCalls := len(e.commands()), len(e.rexCalls())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(rexCalls + len(tt.want))

			lines := tt.end(e, func() {
				e.removeStandIn(tt.hold)
				wait()
			})
			tt.after(e)
			e.requireOK(e.state("claude-1", busy))
			e.poll(11 * time.Minute)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(time.Hour)
			commands, actions := e.newCommands(before), e.newActions(lines)
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")
			calls := len(e.commands())

			require.Equal(t, tt.want, commands, "the rex calls up to the held one and none after it")
			require.Equal(t, []string{"session.ended"}, without(actions, "session.state"), "no step of the landing logged after the end")
			require.Empty(t, stderr.String(), "no request reported as failed")
			require.Equal(t, marks{}, back, "back with no label of the landing")
			e.landsAgain(logDir)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.newCommands(calls), "a new land typed and followed")
		})
	}
}

func TestServer_after_an_end_that_called_the_landing_off_the_tab_is_left_to_the_next_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	token := e.openedToken()
	calls := e.commands()

	e.ends("claude-1")
	e.requireOK(e.reportIn("claude-2", token))
	e.asks("claude-2", "Which port?")
	e.poll(10 * time.Minute)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(time.Hour)

	require.Equal(t, calls, e.commands(), "nothing pasted and the tab not closed")
	require.Equal(t, endedMark, e.marks("claude-1"), "not replaced")
}

func TestServer_an_end_with_a_finished_hand_off_lets_the_landing_go_on(t *testing.T) {
	t.Parallel()
	complete := loggedLine{"claude-1", "handoff.complete", map[string]any{"handoff": handedOff}}
	unread := []loggedLine{complete, endedLine("claude-1")}
	goesOn := []string{"handoff.complete", "session.ended", "session.started", "session.closed", "session.replaced"}
	written := func(e *rexEnv, logDir string) { e.writeHandOff(logDir, "claude-1", handOffFile) }
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		// after runs after the end.
		after func(e *rexEnv)
		// post is what the ended post logs, actions what is logged from it on,
		// but for restart.opening.
		post    []loggedLine
		actions []string
	}{
		{"that docket has not looked at", written, stays, unread, goesOn},
		{"that docket has not looked at, then a docket restart", written, (*rexEnv).restarted, unread, goesOn},
		{"written after docket asked for it", func(e *rexEnv, logDir string) {
			e.poll(10 * time.Minute)
			written(e, logDir)
		}, stays, unread, goesOn},
		{"logged before the end, with no new tab yet", func(e *rexEnv, logDir string) {
			written(e, logDir)
			e.stopWithNoTab(logDir, "restart.opening")
		}, stays, []loggedLine{endedLine("claude-1")}, goesOn[1:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			lines := len(e.lines())

			e.ends("claude-1")
			post := e.newLines(lines)
			tt.after(e)
			e.poll(11 * time.Minute)

			require.Equal(t, tt.post, post, "the lines of the ended post")
			require.Equal(t, tt.actions, without(e.newActions(lines), "restart.opening"), "the restart")
			require.Equal(t, e.replacedByTab(), e.marks("claude-1"), "replaced")
		})
	}
}

// The poll lists both landings, and rex holds it in the restart of claude-1
// while claude-2 ends with its hand-off finished.
func TestServer_a_poll_under_way_at_an_end_records_the_hand_off_once(t *testing.T) {
	t.Parallel()
	ended := []string{"handoff.complete", "session.ended"}
	tests := []struct {
		name string
		// file is the hand-off of claude-2, actions what is logged of it from
		// the end on.
		file    string
		actions []string
	}{
		{"nothing to hand over", nothingFile, ended},
		{"a hand-off", handOffFile, slices.Concat(ended, []string{"restart.opening", "session.started", "session.closed", "session.replaced"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			second := e.started(startRequest("p1:2", "docket", "auto", firstPrompt))
			e.requireOK(e.reportIn("claude-2", second.Token))
			e.landed("claude-2")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.writeHandOff(logDir, "claude-2", tt.file)
			e.standIn("hold", "")
			calls := len(e.rexCalls())
			wait := e.pollInBackground(0)
			e.awaitCalls(calls + 2)
			lines := len(e.lines())

			e.ends("claude-2")
			e.removeStandIn("hold")
			wait()

			require.Equal(t, tt.actions, e.actionsOf("claude-2", lines), "the lines of claude-2")
		})
	}
}

func TestServer_an_end_with_a_hand_off_file_over_1_MiB_fails_the_restart_and_keeps_showing_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
	}{
		{"one that ends with the sentinel", tooLargeFile},
		{"one with no sentinel", tooLargeHalfFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.content)
			calls, lines := e.commands(), len(e.lines())
			want := marks{"ended": true, "landNote": tooLargeNote}

			e.ends("claude-1")
			shown := e.marks("claude-1")
			e.restarted()
			e.poll(10 * time.Minute)

			require.Equal(t, []loggedLine{tooLargeLine("claude-1"), endedLine("claude-1")}, e.newLines(lines), "the failure and the end")
			require.Equal(t, calls, e.commands(), "no tab opened, closed or typed into")
			require.Equal(t, want, shown, "the failure shown after the end, and nothing offered to close")
			require.Equal(t, want, e.marks("claude-1"), "the same after a docket restart")
		})
	}
}

// actionsOf is the actions of the session's lines after the first n.
func (e *rexEnv) actionsOf(session string, n int) []string {
	e.t.Helper()
	actions := []string{}
	for _, l := range e.newLines(n) {
		if l.Session == session {
			actions = append(actions, l.Action)
		}
	}
	return actions
}

// openPipeForWriting opens and closes path for writing without blocking, which
// lets a read that waits on a named pipe there go on.
func openPipeForWriting(t *testing.T, path string) {
	t.Helper()
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	require.NoError(t, syscall.Close(fd), "expected %s to be closed", path)
}

// namedPipe makes a named pipe at path, which a read waits on until someone
// opens it for writing, as the returned func and the end of the test do.
func (e *rexEnv) namedPipe(path string) (release func()) {
	e.t.Helper()
	e.mkdir(filepath.Dir(path))
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		e.t.Fatal(err)
	}
	release = func() { openPipeForWriting(e.t, path) }
	e.t.Cleanup(release)
	return release
}

func TestServer_an_end_with_a_hand_off_that_cannot_be_read_calls_the_landing_off(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// put makes what is at the hand-off path, and returns what lets a read
		// of it go on.
		put func(e *rexEnv, path string) (release func())
	}{
		{"a directory", func(e *rexEnv, path string) func() {
			e.mkdir(path)
			return func() {}
		}},
		{"a named pipe", (*rexEnv).namedPipe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
			release := tt.put(e, handOffPath(logDir, "claude-1"))
			calls, lines := e.commands(), len(e.lines())

			replies := e.inBackground(t.Context(), endedRequest("claude-1"))
			// Cleanups run last first: a read still waiting is let go before the
			// server is closed, which would wait for it.
			t.Cleanup(release)
			got := e.endedWithin(replies, 5*time.Second)
			require.NoError(t, got.err, "the ended post to be sent")
			e.requireJSON(`{}`, got.reply, 200)
			atEnd := stderr.String()
			e.poll(10 * time.Minute)

			require.Equal(t, []loggedLine{endedLine("claude-1")}, e.newLines(lines), "the end alone")
			require.Equal(t, calls, e.commands(), "nothing typed, opened or closed after the end")
			require.Equal(t, endedMark, e.marks("claude-1"), "ended alone")
			require.Contains(t, atEnd, "cannot take the last hand-off of session claude-1: ", "the failure on stderr")
		})
	}
}

func TestServer_a_poll_does_not_wait_on_a_hand_off_that_is_a_named_pipe(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
	e.namedPipe(handOffPath(logDir, "claude-1"))
	calls, lines := e.commands(), len(e.lines())

	e.pollInBackground(10 * time.Minute)()

	require.Equal(t, []loggedLine{}, e.newLines(lines), "nothing logged")
	require.Equal(t, calls, e.commands(), "nothing typed, opened or closed")
	require.Contains(t, stderr.String(), "cannot go on with the landing of session claude-1: cannot read the hand-off ", "the failure on stderr")
}

// waitingOf is the session's waiting flag on the board, nil when it has none.
func (e *rexEnv) waitingOf(session string) any {
	e.t.Helper()
	for _, s := range e.bareSessions("/api/board") {
		if s["session"] == session {
			return s["waiting"]
		}
	}
	e.t.Fatalf("expected the board to hold %s", session)
	return nil
}

var promptedFlag = map[string]any{"waitingFor": "permission prompt"}

func TestServer_the_end_of_a_session_clears_its_waiting_flag_for_good(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// end ends claude-1, which is landing and waiting.
		end func(e *rexEnv, logDir string)
	}{
		{"the ended post", func(e *rexEnv, _ string) { e.ends("claude-1") }},
		{"the owner's close", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
		}},
		{"docket's close of its tab", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			e.cutAfter("session.closed")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.requireOK(e.state("claude-1", prompted))
			before := e.waitingOf("claude-1")

			tt.end(e, logDir)
			atEnd := e.waitingOf("claude-1")
			e.restarted()
			restarted := e.waitingOf("claude-1")
			e.asks("claude-1", "Which port?")
			asked := e.waitingOf("claude-1")
			e.requireOK(e.state("claude-1", prompted))
			again := e.waitingOf("claude-1")

			require.Equal(t, any(promptedFlag), before, "flagged before the end")
			require.Nil(t, atEnd, "no flag once ended")
			require.Nil(t, restarted, "no flag after a docket restart")
			require.Nil(t, asked, "the old flag not back with the ask")
			require.Equal(t, any(promptedFlag), again, "the same state posted anew shows")
		})
	}
}

func TestServer_the_end_of_a_session_with_no_stack_clears_its_waiting_flag(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s2", prompted))

	e.ends("s2")
	e.asks("s2", "Which port?")
	asked := e.waitingOf("s2")
	e.restarted()

	require.Nil(t, asked, "no old flag on its first card")
	require.Nil(t, e.waitingOf("s2"), "none after a docket restart")
}

func TestServer_a_waiting_state_posted_after_the_end_is_flagged(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s2", "Which port?")
	e.ends("s2")

	e.requireOK(e.state("s2", prompted))

	require.Equal(t, any(promptedFlag), e.waitingOf("s2"), "the new flag")
	require.Equal(t, endedMark, e.marks("s2"), "still ended")
}

func TestServer_a_report_held_when_the_end_of_its_session_is_posted_does_not_undo_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given runs while the report is held, before the end.
		given func(e *rexEnv)
	}{
		{"a session the board does not know", func(*rexEnv) {}},
		{"a session on the board", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.standIn("hold", "")
			start := e.inBackground(t.Context(), okStart())
			e.awaitCommand("window new")
			report := e.heldReport("claude-1", e.openedToken())
			tt.given(e)

			e.ends("claude-1")
			early := len(report)
			e.removeStandIn("hold")
			got := e.received(report)
			e.received(start)
			calls, lines := e.rexCalls(), e.logged()
			land := e.land("claude-1")

			require.Equal(t, 0, early, "the report still held when the end is answered")
			e.requireJSON(`{}`, got, 200)
			require.Equal(t, []logged{}, e.env.lines("session.linked"), "no link logged")
			e.requireNotLanded(notStarted, land)
			require.Equal(t, calls, e.rexCalls(), "nothing typed")
			require.Equal(t, lines, e.logged(), "nothing logged by the land")
		})
	}
}

// heldReport is reportIn on its own goroutine, for a tab whose start is held. It
// returns once the server has the post and is reading it.
func (e *rexEnv) heldReport(session, tab string) <-chan sentReply {
	e.t.Helper()
	// The server answers 100 Continue when its handler first reads the body.
	reading := make(chan struct{})
	ctx := httptrace.WithClientTrace(e.t.Context(), &httptrace.ClientTrace{Got100Continue: func() { close(reading) }})
	r := pageRequest("/api/sessions/"+session+"/started", mustJSONString(map[string]string{"tab": tab}))
	r.headers["Expect"] = "100-continue"
	report := e.inBackground(ctx, r)
	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		e.t.Fatal("expected the server to read the report")
	}
	// Time for the server to go from reading the report to holding it.
	require.Never(e.t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer to the report while the start is held")
	return report
}
