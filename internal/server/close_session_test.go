// Black-box budget: the close of a session docket did not open is the epic's
// unhappy path of the close (its happy pair, a start, is in start_test.go).
// Each other test is one server rule of POST /api/sessions/{session}/close, of
// "closable" on the board or of replaying session.closed. The page's button is
// tested with the page.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1.

package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	closeChange = "p1:2"
	busyServer  = "rex could not close the tab: Error: server busy"
)

func closeRequest(change, session string) request {
	return changed(change, pageRequest("/api/sessions/"+session+"/close", ""))
}

func (e *rexEnv) close(change, session string) reply {
	e.t.Helper()
	return e.exec(closeRequest(change, session))
}

func (e *rexEnv) requireNotClosed(want string, got reply) {
	e.t.Helper()
	e.requireJSON(mustJSONString(map[string]string{"error": want}), got, 409)
}

// closableEnv is a server whose session claude-1 has landed with nothing to
// hand over, at seq 5.
func closableEnv(t *testing.T, change ...func(*rexSetup)) *rexEnv {
	t.Helper()
	e, logDir := landedEnv(t, change...)
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	return e
}

// landedSession is the board's session once it has landed, without "closable".
func (e *rexEnv) landedSession(session string) map[string]any {
	s := e.linkedSession(session)
	s["landNote"] = "landed"
	return s
}

// closableSession is the board's session once it has landed, its tab open.
func (e *rexEnv) closableSession(session string) map[string]any {
	s := e.landedSession(session)
	s["closable"] = true
	return s
}

// endedSession is the board's session once its tab is closed.
func (e *rexEnv) endedSession(session string) map[string]any {
	s := e.linkedSession(session)
	s["ended"] = true
	return s
}

// closables lists the sessions whose board entry has "closable".
func (e *rexEnv) closables() []string {
	e.t.Helper()
	got := e.load()
	var b struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if got.status != 200 || json.Unmarshal([]byte(got.body), &b) != nil {
		e.t.Fatalf("expected a JSON board, got %d %q", got.status, got.body)
	}
	closables := []string{}
	for _, s := range b.Sessions {
		if _, ok := s["closable"]; ok {
			session, named := s["session"].(string)
			require.True(e.t, named, "expected a session id, got %v", s["session"])
			closables = append(closables, session)
		}
	}
	return closables
}

// bareSessions lists the sessions of the board at path, each without its cards.
func (e *rexEnv) bareSessions(path string) []map[string]any {
	e.t.Helper()
	got := e.do("GET", path, "", "")
	var b struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if got.status != 200 || json.Unmarshal([]byte(got.body), &b) != nil {
		e.t.Fatalf("expected a JSON board from %s, got %d %q", path, got.status, got.body)
	}
	for _, s := range b.Sessions {
		delete(s, "cards")
	}
	return b.Sessions
}

// bare is the session without its cards, as bareSessions lists it.
func bare(session map[string]any) []map[string]any {
	delete(session, "cards")
	return []map[string]any{session}
}

func closeLine(change, session, window string) loggedLine {
	return loggedLine{"p1", "session.closed", map[string]any{"session": session, "window": window, "change": change, "format": "change"}}
}

func TestServer_a_close_of_a_landed_session_closes_its_tab_and_logs_one_line(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
	}{
		{"at once", func(*rexEnv) {}},
		{"after a docket restart", func(e *rexEnv) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			tt.between(e)
			calls, lines := len(e.rexCalls()), len(e.lines())
			before := e.load()

			got, seq := e.sendWithSeq(closeRequest(closeChange, "claude-1"))
			after := e.load()
			e.restarted()

			e.requireJSON(e.loadedBoard(5, e.closableSession("claude-1")), before, 200)
			e.requireJSON(`{}`, got, 200)
			require.Equal(t, "6", seq, "Docket-Seq of the close")
			require.Equal(t, [][]string{closeArgs("window:w1")}, e.rexCallsAfter(calls), "the rex calls of the close")
			require.Equal(t, []loggedLine{closeLine(closeChange, "claude-1", "window:w1")}, e.newLines(lines), "the one line of the close")
			e.requireJSON(e.loadedBoard(6, e.endedSession("claude-1")), after, 200)
			e.requireJSON(e.loadedBoard(6, e.endedSession("claude-1")), e.load(), 200)
		})
	}
}

func TestServer_refuses_to_close_a_session_docket_did_not_open(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	e.asks("s2", "Which port?")
	calls, lines := e.rexCalls(), e.logged()

	got := e.close(closeChange, "s2")

	e.requireNotClosed("s2 was not opened by docket", got)
	require.Equal(t, calls, e.rexCalls(), "no rex call")
	require.Equal(t, lines, e.logged(), "nothing logged")
	require.Equal(t, []string{"claude-1"}, e.closables(), "only the session docket opened is closable")
}

func TestServer_refuses_a_close(t *testing.T) {
	t.Parallel()
	const notLanded = "claude-1 has not landed"
	const alreadyClosed = "claude-1 is already closed"
	landedWith := func(content string) func(*rexEnv, string) {
		return func(e *rexEnv, logDir string) {
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", content)
			e.poll(0)
		}
	}
	tests := []struct {
		name    string
		session string
		// given brings the linked session claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		want  string
	}{
		{"a session docket has never heard of", "s9", func(*rexEnv, string) {}, "s9 was not opened by docket"},
		{"it never asked to land", "claude-1", func(*rexEnv, string) {}, notLanded},
		{"still landing", "claude-1", func(e *rexEnv, _ string) { e.landed("claude-1") }, notLanded},
		{"waiting for the hand-off", "claude-1", func(e *rexEnv, _ string) {
			e.landed("claude-1")
			e.poll(10 * time.Minute)
		}, notLanded},
		{"its landing was called off", "claude-1", func(e *rexEnv, _ string) {
			e.landed("claude-1")
			e.asks("claude-1", "Which port?")
			e.poll(0)
		}, notLanded},
		{"its new tab failed to open", "claude-1", func(e *rexEnv, logDir string) {
			e.standIn("fail-window", "Error: no server\n")
			landedWith(handOffFile)(e, logDir)
		}, notLanded},
		{"replaced with its split tab left, and it has posted a card since", "claude-1", func(e *rexEnv, logDir string) {
			e.standIn("blocks.json", twoBlocks)
			landedWith(handOffFile)(e, logDir)
			e.asks("claude-1", "Which port?")
		}, "claude-1 has outstanding threads: c1 (open)"},
		{"replaced and its tab closed", "claude-1", landedWith(handOffFile), alreadyClosed},
		{"its restart closed the tab and stopped there", "claude-1", func(e *rexEnv, logDir string) {
			landedWith(handOffFile)(e, logDir)
			e.cutAfter("session.closed")
		}, alreadyClosed},
		{"the owner closed it", "claude-1", func(e *rexEnv, logDir string) {
			landedWith(nothingFile)(e, logDir)
			e.requireJSON(`{}`, e.close("p1:8", "claude-1"), 200)
		}, alreadyClosed},
		{"the owner closed it before a docket restart", "claude-1", func(e *rexEnv, logDir string) {
			landedWith(nothingFile)(e, logDir)
			e.requireJSON(`{}`, e.close("p1:8", "claude-1"), 200)
			e.restarted()
		}, alreadyClosed},
		{"the owner closed it, and it has posted a card since", "claude-1", func(e *rexEnv, logDir string) {
			landedWith(nothingFile)(e, logDir)
			e.requireJSON(`{}`, e.close("p1:8", "claude-1"), 200)
			e.asks("claude-1", "Which port?")
		}, alreadyClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t)
			e.linked("claude-1")
			tt.given(e, logDir)
			calls, lines := e.rexCalls(), e.logged()

			got := e.close("p1:9", tt.session)

			e.requireNotClosed(tt.want, got)
			require.Equal(t, calls, e.rexCalls(), "no rex call")
			require.Equal(t, lines, e.logged(), "nothing logged")
			require.Equal(t, []string{}, e.closables(), "nothing offered to close")
		})
	}
}

func TestServer_a_landed_session_is_closable_only_once_every_card_is_sent_or_withdrawn(t *testing.T) {
	t.Parallel()
	openCard := func(e *rexEnv) { e.asks("claude-1", "Which port?") }
	withdrawn := func(e *rexEnv) { e.requireOK(e.withdraw("claude-1", `["c1"]`)) }
	tests := []struct {
		name string
		// given posts cards to the landed session claude-1 and leaves some
		// outstanding.
		given func(e *rexEnv)
		want  string
		// back gets every card sent or withdrawn.
		back func(e *rexEnv)
	}{
		{"an open card, then withdrawn", openCard,
			"claude-1 has outstanding threads: c1 (open)", withdrawn},
		{"a card set aside, then withdrawn", func(e *rexEnv) {
			openCard(e)
			e.requireOK(e.later("c1"))
		}, "claude-1 has outstanding threads: c1 (later)", withdrawn},
		{"an answered card, then sent", func(e *rexEnv) {
			openCard(e)
			e.requireOK(e.answer("c1", "8080"))
		}, "claude-1 has outstanding threads: c1 (answered)", func(e *rexEnv) { e.requireOK(e.send("claude-1")) }},
		{"an open and an answered card beside a sent one", func(e *rexEnv) {
			e.asks("claude-1", "Which port?", "Which host?", "Which name?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("claude-1"))
			e.requireOK(e.answer("c3", "docket"))
		}, "claude-1 has outstanding threads: c2 (open), c3 (answered)", func(e *rexEnv) {
			e.requireOK(e.send("claude-1"))
			e.requireOK(e.withdraw("claude-1", `["c2"]`))
		}},
		{"an open card after a docket restart", func(e *rexEnv) {
			openCard(e)
			e.restarted()
		}, "claude-1 has outstanding threads: c1 (open)", withdrawn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			posted := len(e.lines())
			tt.given(e)
			calls, lines := e.rexCalls(), e.logged()

			shown := e.bareSessions("/api/board")
			since := e.bareSessions("/api/board?since=" + strconv.Itoa(posted))
			refused := e.close(closeChange, "claude-1")
			refusedCalls, refusedLines := e.rexCalls(), e.logged()
			before := len(refusedLines)
			tt.back(e)
			shownBack := e.bareSessions("/api/board")
			sinceBack := e.bareSessions("/api/board?since=" + strconv.Itoa(before))
			sent := len(e.lines())
			closed := e.close("p1:3", "claude-1")

			require.Equal(t, bare(e.landedSession("claude-1")), shown, "landed and not closable with a card outstanding")
			require.Equal(t, bare(e.landedSession("claude-1")), since, "the changes since the card was posted to say not closable")
			e.requireNotClosed(tt.want, refused)
			require.Equal(t, calls, refusedCalls, "no rex call by the refused close")
			require.Equal(t, lines, refusedLines, "nothing logged by the refused close")
			require.Equal(t, bare(e.closableSession("claude-1")), shownBack, "closable once no card is outstanding")
			require.Equal(t, bare(e.closableSession("claude-1")), sinceBack, "the changes since then to say closable")
			e.requireJSON(`{}`, closed, 200)
			require.Equal(t, []loggedLine{closeLine("p1:3", "claude-1", "window:w1")}, e.newLines(sent), "the close logged")
		})
	}
}

func TestServer_a_card_posted_while_rex_is_closing_the_tab_does_not_stop_the_close(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	e.standIn("hold-close", "")
	lines := len(e.lines())
	closing := e.inBackground(t.Context(), closeRequest(closeChange, "claude-1"))
	e.awaitCommand("window close")

	e.asks("claude-1", "Which port?")
	e.removeStandIn("hold-close")
	got := e.received(closing)

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{"asks.posted", "session.closed"}, e.newActions(lines), "the card, then the close")
	require.Equal(t, closeLine(closeChange, "claude-1", "window:w1"), e.lines()[lines+1], "the line of the close")
}

func TestServer_a_close_queued_behind_a_slow_one_has_its_own_time_to_run_rex(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	second := e.started(startRequest("p1:4", "docket", "auto", firstPrompt))
	e.requireOK(e.reportIn("claude-2", second.Token))
	e.landed("claude-2")
	e.writeHandOff(e.setup.logDir, "claude-2", nothingFile)
	e.pollAfterLandOf("claude-2", 0)
	// One rex call fits the limit and two do not, each with 2s to spare.
	e.setup.rex.Limit = 6 * time.Second
	e.restarted()
	e.standIn("delay", "4")
	calls := len(e.rexCalls())
	slow := e.inBackground(t.Context(), closeRequest(closeChange, "claude-1"))
	e.awaitCommand("window close")

	queued := e.inBackground(t.Context(), closeRequest("p1:3", "claude-2"))
	gotSlow := e.received(slow)
	gotQueued := e.received(queued)

	e.requireJSON(`{}`, gotSlow, 200)
	e.requireJSON(`{}`, gotQueued, 200)
	require.Equal(t, [][]string{closeArgs("window:w1"), closeArgs("window:w2")}, e.rexCallsAfter(calls), "rex asked for each tab")
}

func TestServer_a_resent_close_is_answered_as_done_and_asks_rex_for_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
	}{
		{"at once", func(*rexEnv) {}},
		{"after a docket restart", func(e *rexEnv) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200)
			tt.between(e)
			calls, lines := e.rexCalls(), e.logged()

			got, seq := e.sendWithSeq(closeRequest(closeChange, "claude-1"))

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, "6", seq, "Docket-Seq of the first close's line")
			require.Equal(t, calls, e.rexCalls(), "no rex call")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_a_second_close_while_rex_is_still_closing_asks_it_once(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change string
		status int
		want   string
	}{
		{"the same change sent again", closeChange, 200, `{}`},
		{"another change", "p1:3", 409, `{"error":"claude-1 is already closed"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			e.standIn("hold-close", "")
			calls, lines := len(e.rexCalls()), len(e.lines())
			first := e.inBackground(t.Context(), closeRequest(closeChange, "claude-1"))
			e.awaitCommand("window close")

			second := e.inBackground(t.Context(), closeRequest(tt.change, "claude-1"))
			// Time for the second close to arrive while rex runs.
			e.neverAskRexPast(calls+1, 500*time.Millisecond)
			e.removeStandIn("hold-close")
			gotSecond := e.received(second)
			gotFirst := e.received(first)

			e.requireJSON(`{}`, gotFirst, 200)
			e.requireJSON(tt.want, gotSecond, tt.status)
			require.Equal(t, [][]string{closeArgs("window:w1")}, e.rexCallsAfter(calls), "rex asked once")
			require.Equal(t, []loggedLine{closeLine(closeChange, "claude-1", "window:w1")}, e.newLines(lines), "one line")
		})
	}
}

func TestServer_a_running_close_does_not_hold_up_the_board_or_another_change(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	e.asks("s2", "Which port?")
	e.standIn("hold-close", "")
	closing := e.inBackground(t.Context(), closeRequest(closeChange, "claude-1"))
	e.awaitCommand("window close")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	board := e.received(e.inBackground(ctx, request{method: "GET", path: "/api/board"}))
	later := e.received(e.inBackground(ctx, laterRequest("c1")))
	e.removeStandIn("hold-close")
	got := e.received(closing)

	require.Equal(t, http.StatusOK, board.status, "the board to answer while rex runs")
	require.Equal(t, http.StatusOK, later.status, "a card to be set aside while rex runs")
	e.requireJSON(`{}`, got, 200)
}

func TestServer_a_close_whose_connection_drops_while_rex_runs_still_finishes(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	e.standIn("hold-close", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	ctx, drop := context.WithCancel(t.Context())
	first := e.inBackground(ctx, closeRequest(closeChange, "claude-1"))
	e.awaitCommand("window close")

	drop()
	<-first
	// Time for the server to see the connection gone.
	e.neverAskRexPast(calls+1, 300*time.Millisecond)
	e.removeStandIn("hold-close")
	e.awaitLine("p1", "session.closed")
	resent := e.close(closeChange, "claude-1")

	e.requireJSON(`{}`, resent, 200)
	require.Equal(t, [][]string{closeArgs("window:w1")}, e.rexCallsAfter(calls), "rex asked once")
	require.Equal(t, []loggedLine{closeLine(closeChange, "claude-1", "window:w1")}, e.newLines(lines), "one line")
}

func TestServer_a_close_of_a_window_rex_no_longer_finds_counts_as_closed(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	e.standIn("fail-close", "Error: window target \"window:w1\" not found\n")
	e.standIn("close-status", "3")
	lines := len(e.lines())

	got := e.close(closeChange, "claude-1")

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{closeLine(closeChange, "claude-1", "window:w1")}, e.newLines(lines), "the close logged")
}

func TestServer_a_close_rex_fails_shows_why_logs_nothing_and_can_be_pressed_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status string
		stderr string
		want   string
		// again is the change id of the next press.
		again string
	}{
		{"exit 1", "1", "Error: no server", closeFailed, closeChange},
		{"exit 3 with another message", "3", "Error: server busy", busyServer, "p1:3"},
		{"not found with another exit", "1", "Error: socket not found", "rex could not close the tab: Error: socket not found", closeChange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			e.standIn("fail-close", tt.stderr+"\n")
			e.standIn("close-status", tt.status)
			calls, lines := len(e.rexCalls()), len(e.lines())

			failed := e.close(closeChange, "claude-1")
			failedLines, shown := e.newLines(lines), e.load()
			e.removeStandIn("fail-close")
			again := e.close(tt.again, "claude-1")

			e.requireNotClosed(tt.want, failed)
			require.Equal(t, []loggedLine{}, failedLines, "nothing logged by the failed close")
			e.requireJSON(e.loadedBoard(5, e.closableSession("claude-1")), shown, 200)
			e.requireJSON(`{}`, again, 200)
			require.Equal(t, [][]string{closeArgs("window:w1"), closeArgs("window:w1")}, e.rexCallsAfter(calls), "rex asked at each press")
			require.Equal(t, []loggedLine{closeLine(tt.again, "claude-1", "window:w1")}, e.newLines(lines), "the line of the second press")
		})
	}
}

func TestServer_a_close_rex_does_not_answer_in_time_is_refused_and_logs_nothing(t *testing.T) {
	t.Parallel()
	e := closableEnv(t, func(s *rexSetup) { s.rex.Limit = 2 * time.Second })
	e.standIn("hold-close", "")
	lines := len(e.lines())

	got := e.received(e.inBackground(t.Context(), closeRequest(closeChange, "claude-1")))

	e.requireRefused(got, 409, "rex could not close the tab: ")
	require.Equal(t, []loggedLine{}, e.newLines(lines), "nothing logged")
	require.Equal(t, []string{"claude-1"}, e.closables(), "still closable")
}

func TestServer_a_close_whose_line_cannot_be_logged_leaves_the_session_closable_until_resent(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	lines := len(e.lines())
	e.log.fail = true

	failed := e.close(closeChange, "claude-1")
	shown := e.load()
	e.log.fail = false
	again := e.close(closeChange, "claude-1")

	e.requireJSON(`{"error":"cannot write the log: disk full"}`, failed, 500)
	e.requireJSON(e.loadedBoard(5, e.closableSession("claude-1")), shown, 200)
	e.requireJSON(`{}`, again, 200)
	require.Equal(t, []loggedLine{closeLine(closeChange, "claude-1", "window:w1")}, e.newLines(lines), "one line")
}

func TestServer_refuses_a_close_that_names_no_page(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	calls, lines := e.rexCalls(), e.logged()

	got := e.exec(request{method: "POST", path: "/api/sessions/claude-1/close",
		headers: map[string]string{"Content-Type": "application/json", changeHeader: closeChange}})

	e.requireJSON(`{"error":"missing Docket-Page header"}`, got, 400)
	require.Equal(t, calls, e.rexCalls(), "no rex call")
	require.Equal(t, lines, e.logged(), "nothing logged")
}

func TestServer_refuses_a_close_that_is_not_posted_as_JSON(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	calls, lines := e.rexCalls(), e.logged()

	got := e.exec(request{method: "POST", path: "/api/sessions/claude-1/close",
		headers: map[string]string{"Content-Type": "text/plain", "Docket-Page": "p1", changeHeader: closeChange}})

	e.requireRefused(got, 415, "Content-Type must be application/json")
	require.Equal(t, calls, e.rexCalls(), "no rex call")
	require.Equal(t, lines, e.logged(), "nothing logged")
}

func TestServer_starts_on_a_log_of_a_restarts_close_line_and_a_pages(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)
	e.requireOK(e.reportIn("claude-2", e.openedToken()))
	e.landed("claude-2")
	e.writeHandOff(logDir, "claude-2", nothingFile)
	e.pollAfterLandOf("claude-2", 0)
	e.requireJSON(`{}`, e.close(closeChange, "claude-2"), 200)
	replaced := e.linkedSession("claude-1")
	replaced["replacedBy"] = "claude-2"
	successor := e.endedSession("claude-2")
	successor["firstPrompt"] = restartPrompt

	e.restarted()

	require.Equal(t, []loggedLine{
		{"claude-1", "session.closed", map[string]any{"window": "window:w1"}},
		closeLine(closeChange, "claude-2", "window:w2"),
	}, []loggedLine{e.lines()[7], e.lines()[13]}, "a close line of each kind")
	e.requireJSON(e.loadedBoard(14, replaced, successor), e.load(), 200)
	e.requireNotClosed("claude-1 is already closed", e.close("p1:3", "claude-1"))
	e.requireNotClosed("claude-2 is already closed", e.close("p1:4", "claude-2"))
}

func TestServer_a_changes_reply_carries_a_session_whose_closable_changed_after_the_seq(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given makes the line at seq, the last one.
		given func(e *rexEnv)
		seq   int
		want  func(e *rexEnv) map[string]any
	}{
		{"the hand-off completes", func(*rexEnv) {}, 5,
			func(e *rexEnv) map[string]any { return e.closableSession("claude-1") }},
		{"the tab is closed", func(e *rexEnv) { e.requireJSON(`{}`, e.close(closeChange, "claude-1"), 200) }, 6,
			func(e *rexEnv) map[string]any { return e.endedSession("claude-1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := closableEnv(t)
			tt.given(e)
			changes := func(sessions ...map[string]any) string {
				return mustJSONString(map[string]any{"seq": tt.seq, "sessions": append([]map[string]any{}, sessions...), "home": e.home, "units": []any{}, "running": []any{}, "scheduler": map[string]any{"on": false, "runs": []any{}}, "prefixes": []any{}, "feed": []any{}, "reports": []any{}})
			}

			before := e.do("GET", "/api/board?since="+strconv.Itoa(tt.seq-1), "", "")
			at := e.do("GET", "/api/board?since="+strconv.Itoa(tt.seq), "", "")

			e.requireJSON(changes(tt.want(e)), before, 200)
			e.requireJSON(changes(), at, 200)
		})
	}
}
