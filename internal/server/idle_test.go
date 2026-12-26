// Black-box budget: none; each test is one server rule of "idleSince" on the
// board, the flag of a session that went idle with nothing on the docket: when
// it shows, what time it holds, what the changes polls say of it, and what a
// remove does to a session docket knows only from its states. That a state
// after docket off is logged is with the other logging rules in
// session_state_test.go. The page's flag is tested with the page and in the
// browser, e2e/board.spec.ts.
//
// The log's clock is the test's, so a line's time is one the test set.

package server_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var (
	wentIdle = time.Date(2026, time.December, 25, 10, 42, 0, 0, time.UTC)
	tenFifty = time.Date(2026, time.December, 25, 10, 50, 0, 0, time.UTC)
)

// dated is a setup change that dates the log's lines by a clock at wentIdle.
func dated() (*testClock, func(*rexSetup)) {
	c := &testClock{held: wentIdle}
	return c, func(s *rexSetup) { s.logNow = c.Now }
}

func (e *rexEnv) says(session, body string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.state(session, body), 200)
}

// entries lists the sessions of the board at path as the reply holds them.
func (e *rexEnv) entries(path string) []map[string]any {
	e.t.Helper()
	got := e.do("GET", path, "", "")
	var b struct {
		Sessions []map[string]any `json:"sessions"`
	}
	require.Equal(e.t, 200, got.status, "expected a board from %s, got %q", path, got.body)
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board from %s, got %q", path, got.body)
	return b.Sessions
}

// stateOnly is the entry of a session docket knows only from its states, not
// flagged.
func stateOnly(session string) map[string]any {
	return map[string]any{"session": session, "project": "/work/shop", "cards": []any{}}
}

func flaggedSince(entry map[string]any, at time.Time) map[string]any {
	entry["idleSince"] = float64(at.UnixMilli())
	return entry
}

// responded adds the last response, a text of one plain line, to the entry.
func responded(entry map[string]any, text string) map[string]any {
	entry["lastMessageDoc"] = paraDoc(text)
	return entry
}

func markedEnded(entry map[string]any) map[string]any {
	entry["ended"] = true
	return entry
}

type idleStack struct {
	Session   string
	IdleSince int64
	Cards     []string
}

// idleStacks lists each session of the board at path with its idle flag, 0 when
// it has none, and its cards as "<id>:<status>".
func (e *rexEnv) idleStacks(path string) []idleStack {
	e.t.Helper()
	stacks := []idleStack{}
	for _, s := range e.entries(path) {
		got := idleStack{Cards: []string{}}
		got.Session, _ = s["session"].(string)
		since, _ := s["idleSince"].(float64)
		got.IdleSince = int64(since)
		cards, _ := s["cards"].([]any)
		for _, c := range cards {
			card, _ := c.(map[string]any)
			id, _ := card["id"].(string)
			status, _ := card["status"].(string)
			got.Cards = append(got.Cards, id+":"+status)
		}
		stacks = append(stacks, got)
	}
	return stacks
}

// idleMarks is what the board says of the session's idle flag, land and end,
// each key only when the board holds it.
func (e *rexEnv) idleMarks(session string) marks {
	e.t.Helper()
	got := e.marks(session)
	for _, s := range e.entries("/api/board") {
		if since, ok := s["idleSince"]; ok && s["session"] == session {
			got["idleSince"] = since
		}
	}
	return got
}

func TestServer_a_session_that_only_posted_idle_is_on_the_board_flagged_with_its_project(t *testing.T) {
	t.Parallel()
	clock, setup := dated()
	e := startRex(t, setup)
	e.asks("s2", "Which port?")
	clock.hold(wentIdle)

	e.says("s1", idle)
	s1 := flaggedSince(stateOnly("s1"), wentIdle)
	shown := e.entries("/api/board")
	after := e.entries(since(2))
	claimed := e.claim("s1")
	e.restarted()

	require.Len(t, shown, 2, "expected the stacks of s2 and s1")
	require.Equal(t, s1, shown[1], "expected the flagged stack of s1")
	require.Equal(t, []map[string]any{s1}, e.entries(since(1)), "expected s1 in the changes since before its flag")
	require.Equal(t, []map[string]any{}, after, "expected nothing changed since the flag")
	e.requireRefused(claimed, 404, "unknown session s1")
	require.Equal(t, s1, e.entries("/api/board")[1], "expected the flag and its time after a docket restart")
}

func TestServer_a_session_known_only_from_states_is_flagged_in_the_project_it_last_said_it_is_in(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup)
	e.says("s1", idle)
	e.says("s1", busy)

	e.says("s1", `{"status":"idle","project":"/work/blog"}`)

	want := flaggedSince(map[string]any{"session": "s1", "project": "/work/blog", "cards": []any{}}, wentIdle)
	require.Equal(t, []map[string]any{want}, e.entries("/api/board"), "expected s1 flagged in /work/blog")
}

func TestServer_flags_an_idle_session_only_when_none_of_its_cards_is_open_later_or_answered(t *testing.T) {
	t.Parallel()
	flagged := wentIdle.UnixMilli()
	tests := []struct {
		name  string
		given func(e *rexEnv)
		want  idleStack
	}{
		{"sent", func(e *rexEnv) {
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("s1"))
		}, idleStack{"s1", flagged, []string{}}},
		{"withdrawn", func(e *rexEnv) { e.requireOK(e.withdraw("s1", `["c1"]`)) },
			idleStack{"s1", flagged, []string{}}},
		{"open", func(*rexEnv) {}, idleStack{"s1", 0, []string{"c1:open"}}},
		{"later", func(e *rexEnv) { e.requireOK(e.later("c1")) }, idleStack{"s1", 0, []string{"c1:later"}}},
		{"answered", func(e *rexEnv) { e.requireOK(e.answer("c1", "8080")) },
			idleStack{"s1", 0, []string{"c1:answered"}}},
		{"one open beside one sent", func(e *rexEnv) {
			e.asks("s1", "Which host?")
			e.requireOK(e.answer("c2", "db"))
			e.requireOK(e.send("s1"))
		}, idleStack{"s1", 0, []string{"c1:open"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, setup := dated()
			e := startRex(t, setup)
			e.asks("s1", "Which port?")
			tt.given(e)

			e.says("s1", idle)

			require.Equal(t, []idleStack{tt.want}, e.idleStacks("/api/board"), "expected the stack of s1")
		})
	}
}

func TestServer_the_idle_flag_follows_the_cards_of_an_idle_session_and_keeps_its_time(t *testing.T) {
	t.Parallel()
	flagged := wentIdle.UnixMilli()
	tests := []struct {
		name  string
		given func(e *rexEnv)
		act   func(e *rexEnv)
		// was is the stack before the act, shown the first load after it and
		// changes the poll from before it.
		was, shown, changes idleStack
	}{
		{"an answered card is sent", func(e *rexEnv) { e.requireOK(e.answer("c1", "8080")) },
			func(e *rexEnv) { e.requireOK(e.send("s1")) },
			idleStack{"s1", 0, []string{"c1:answered"}},
			idleStack{"s1", flagged, []string{}}, idleStack{"s1", flagged, []string{"c1:sent"}}},
		{"an open card is withdrawn", func(*rexEnv) {},
			func(e *rexEnv) { e.requireOK(e.withdraw("s1", `["c1"]`)) },
			idleStack{"s1", 0, []string{"c1:open"}},
			idleStack{"s1", flagged, []string{}}, idleStack{"s1", flagged, []string{"c1:withdrawn"}}},
		{"a flagged session posts an ask", func(e *rexEnv) { e.requireOK(e.withdraw("s1", `["c1"]`)) },
			func(e *rexEnv) { e.asks("s1", "Which host?") },
			idleStack{"s1", flagged, []string{}},
			idleStack{"s1", 0, []string{"c2:open"}}, idleStack{"s1", 0, []string{"c2:open"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clock, setup := dated()
			e := startRex(t, setup)
			e.asks("s1", "Which port?")
			e.says("s1", idle)
			tt.given(e)
			was, before := e.idleStacks("/api/board"), len(e.lines())
			clock.hold(tenFifty)

			tt.act(e)

			require.Equal(t, []idleStack{tt.was}, was, "expected the stack of s1 before")
			require.Equal(t, []idleStack{tt.shown}, e.idleStacks("/api/board"), "expected the stack of s1")
			require.Equal(t, []idleStack{tt.changes}, e.idleStacks(since(before)), "expected the changes of s1")
		})
	}
}

func TestServer_the_idle_time_is_that_of_the_state_that_began_the_current_run_of_idle_states(t *testing.T) {
	t.Parallel()
	const idleDone = `{"status":"idle","lastMessage":"Done.","project":"/work/shop"}`
	tests := []struct {
		name string
		// then runs at 10:50, after the idle state of 10:42.
		then func(e *rexEnv)
		want map[string]any
	}{
		{"a docket restart", func(e *rexEnv) { e.restarted() }, flaggedSince(stateOnly("s1"), wentIdle)},
		{"an idle state that changes only the message", func(e *rexEnv) { e.says("s1", idleDone) }, responded(flaggedSince(stateOnly("s1"), wentIdle), "Done.")},
		{"a changed message and a docket restart", func(e *rexEnv) {
			e.says("s1", idleDone)
			e.restarted()
		}, responded(flaggedSince(stateOnly("s1"), wentIdle), "Done.")},
		{"busy, then idle", func(e *rexEnv) {
			e.says("s1", busy)
			e.says("s1", idle)
		}, flaggedSince(stateOnly("s1"), tenFifty)},
		{"waiting, then idle and a docket restart", func(e *rexEnv) {
			e.says("s1", prompted)
			e.says("s1", idle)
			e.restarted()
		}, flaggedSince(stateOnly("s1"), tenFifty)},
		{"docket off, then the same idle state", func(e *rexEnv) {
			e.turnsOff("s1")
			e.says("s1", idle)
		}, flaggedSince(stateOnly("s1"), tenFifty)},
		{"the end, then idle", func(e *rexEnv) {
			e.ends("s1")
			e.says("s1", idle)
		}, markedEnded(flaggedSince(stateOnly("s1"), tenFifty))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clock, setup := dated()
			e := startRex(t, setup)
			e.says("s1", idle)
			clock.hold(tenFifty)

			tt.then(e)

			require.Equal(t, []map[string]any{tt.want}, e.entries("/api/board"), "expected the flag's time")
		})
	}
}

func TestServer_a_session_known_only_from_states_that_ended_is_flagged_beside_ended_once_idle_again(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup)
	e.says("s1", idle)
	e.ends("s1")
	before := len(e.lines())

	e.says("s1", idle)
	shown, changes := e.entries("/api/board"), e.entries(since(before))
	e.restarted()

	want := []map[string]any{markedEnded(flaggedSince(stateOnly("s1"), wentIdle))}
	require.Equal(t, want, shown, "expected s1 flagged and ended")
	require.Equal(t, want, changes, "expected s1 flagged and ended in the changes since its end")
	require.Equal(t, want, e.entries("/api/board"), "expected s1 flagged and ended after a docket restart")
	require.Equal(t, want, e.entries(since(before)), "expected the same changes after a docket restart")
}

func TestServer_a_session_known_only_from_states_leaves_the_board_with_its_flag(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		act  func(e *rexEnv)
	}{
		{"busy", func(e *rexEnv) { e.says("s1", busy) }},
		{"waiting", func(e *rexEnv) { e.says("s1", prompted) }},
		{"docket off", func(e *rexEnv) { e.turnsOff("s1") }},
		{"ended", func(e *rexEnv) { e.ends("s1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, setup := dated()
			e := startRex(t, setup)
			e.says("s1", idle)
			before := len(e.lines())

			tt.act(e)
			shown, changes := e.entries("/api/board"), e.entries(since(before))
			after := e.entries(since(before + 1))
			e.says("s1", busy)
			next := e.entries(since(before + 1))
			e.restarted()

			require.Equal(t, []map[string]any{}, shown, "expected no stack once the flag is gone")
			require.Equal(t, []map[string]any{stateOnly("s1")}, changes, "expected s1 once more, unflagged, for the page to drop")
			require.Equal(t, []map[string]any{}, after, "expected nothing of s1 since its flag went")
			require.Equal(t, []map[string]any{}, next, "expected nothing of s1 for a later state with no flag")
			require.Equal(t, []map[string]any{}, e.entries("/api/board"), "expected no stack after a docket restart")
		})
	}
}

func TestServer_a_stack_with_a_sent_card_loses_its_idle_flag(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		act  func(e *rexEnv)
	}{
		{"busy", func(e *rexEnv) { e.says("s1", busy) }},
		{"waiting", func(e *rexEnv) { e.says("s1", prompted) }},
		{"docket off", func(e *rexEnv) { e.turnsOff("s1") }},
		{"docket off and a docket restart", func(e *rexEnv) {
			e.turnsOff("s1")
			e.restarted()
		}},
		{"ended", func(e *rexEnv) { e.ends("s1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, setup := dated()
			e := startRex(t, setup)
			e.asks("s1", "Which port?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("s1"))
			e.says("s1", idle)
			was, before := e.idleStacks("/api/board"), len(e.lines())

			tt.act(e)

			want := []idleStack{{"s1", 0, []string{}}}
			require.Equal(t, []idleStack{{"s1", wentIdle.UnixMilli(), []string{}}}, was, "expected s1 flagged before")
			require.Equal(t, want, e.idleStacks("/api/board"), "expected the stack of s1 unflagged")
			require.Equal(t, want, e.idleStacks(since(before)), "expected the change to reach a page that shows the flag")
		})
	}
}

func TestServer_the_idle_flag_beside_the_marks_of_a_session_s_land_and_end(t *testing.T) {
	t.Parallel()
	const calledOff = "landing called off: new thread c1"
	flag := float64(wentIdle.UnixMilli())
	idles := func(e *rexEnv) { e.says("claude-1", idle) }
	callOff := func(e *rexEnv) {
		e.asks("claude-1", "Which port?")
		e.poll(0)
		e.requireOK(e.withdraw("claude-1", `["c1"]`))
	}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		want  func(e *rexEnv) marks
	}{
		{"landing", func(e *rexEnv, _ string) { idles(e) },
			func(*rexEnv) marks { return marks{"landing": true} }},
		{"waiting for the hand-off", func(e *rexEnv, _ string) {
			e.poll(10 * time.Minute)
			idles(e)
		}, func(*rexEnv) marks { return marks{"landNote": waitingForHandOff} }},
		{"landed", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			idles(e)
		}, func(*rexEnv) marks { return marks{"landNote": "landed", "closable": true} }},
		{"its landing called off", func(e *rexEnv, _ string) {
			callOff(e)
			idles(e)
		}, func(*rexEnv) marks { return marks{"landNote": calledOff, "idleSince": flag} }},
		{"its restart failed", func(e *rexEnv, logDir string) {
			e.standIn("fail-window", "Error: no server\n")
			e.replaced(logDir)
			idles(e)
		}, func(*rexEnv) marks { return marks{"landNote": openFailed, "idleSince": flag} }},
		{"docket could not ask for the hand-off", func(e *rexEnv, _ string) {
			e.standIn("fail-send", "Error: no server\n")
			e.poll(10 * time.Minute)
			idles(e)
		}, func(*rexEnv) marks { return marks{"landNote": askFailed, "idleSince": flag} }},
		{"replaced", func(e *rexEnv, logDir string) {
			e.replaced(logDir)
			idles(e)
		}, (*rexEnv).replacedByTab},
		{"replaced, its tab still open", func(e *rexEnv, logDir string) {
			e.standIn("fail-close", "Error: no server\n")
			e.replaced(logDir)
			idles(e)
		}, func(e *rexEnv) marks {
			return marks{"replacedBy": e.openedToken(), "landNote": closeFailed, "closable": true}
		}},
		{"idle, then ended", func(e *rexEnv, _ string) {
			callOff(e)
			idles(e)
			e.ends("claude-1")
		}, func(*rexEnv) marks { return marks{"ended": true, "landNote": calledOff} }},
		{"ended, then resumed and idle", func(e *rexEnv, _ string) {
			e.ends("claude-1")
			idles(e)
		}, func(*rexEnv) marks { return marks{"ended": true, "idleSince": flag} }},
		{"docket off since it went idle, then a land", func(e *rexEnv, _ string) {
			callOff(e)
			idles(e)
			e.turnsOff("claude-1")
			e.landed("claude-1")
			callOffAgain(e)
		}, func(*rexEnv) marks { return marks{"landNote": "landing called off: new thread c2"} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, setup := dated()
			e, logDir := landedEnv(t, setup)

			tt.given(e, logDir)
			shown := e.idleMarks("claude-1")
			e.restarted()

			require.Equal(t, tt.want(e), shown, "expected the marks of claude-1")
			require.Equal(t, tt.want(e), e.idleMarks("claude-1"), "expected the marks after a docket restart")
		})
	}
}

// callOffAgain calls off a second landing of claude-1 with its card c2.
func callOffAgain(e *rexEnv) {
	e.t.Helper()
	e.asks("claude-1", "Which host?")
	e.poll(0)
	e.requireOK(e.withdraw("claude-1", `["c2"]`))
}

func TestServer_a_session_known_only_from_states_can_be_removed_and_is_back_once_it_asks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		state string
	}{
		{"flagged idle", idle},
		{"waiting", prompted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			clock, setup := dated()
			e := startRex(t, setup)
			e.says("s1", tt.state)
			lines := len(e.lines())
			removed := stateOnly("s1")
			removed["removed"] = true

			got := e.remove(removeChange, "s1")
			logged := noNullCards(e.newLines(lines))
			shown, changes := e.entries("/api/board"), e.entries(since(lines))
			again := e.remove("p1:3", "s1")
			e.says("s1", idle)
			idleShown, idleChanges := e.entries("/api/board"), e.entries(since(lines+1))
			e.restarted()
			restarted := e.entries("/api/board")
			e.asks("s1", "Which port?")
			asked := e.idleStacks("/api/board")
			e.says("s1", busy)
			clock.hold(tenFifty)
			e.says("s1", idle)
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("s1"))

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, []loggedLine{removeLine(removeChange, "s1")}, logged, "expected the one line of the remove")
			require.Equal(t, []map[string]any{}, shown, "expected no stack of the removed session")
			require.Equal(t, []map[string]any{removed}, changes, "expected s1 reported removed")
			e.requireJSON(`{}`, again, 200)
			require.Equal(t, []map[string]any{}, idleShown, "expected no stack when it goes idle")
			require.Equal(t, []map[string]any{}, idleChanges, "expected nothing of it in the changes since the remove")
			require.Equal(t, []map[string]any{}, restarted, "expected no stack after a docket restart")
			require.Equal(t, []idleStack{{"s1", 0, []string{"c1:open"}}}, asked, "expected s1 back with its ask")
			require.Equal(t, []idleStack{{"s1", tenFifty.UnixMilli(), []string{}}}, e.idleStacks("/api/board"), "expected s1 flagged as any other")
		})
	}
}

func TestServer_a_session_removed_while_flagged_idle_counts_its_idle_time_from_its_next_idle_state(t *testing.T) {
	t.Parallel()
	clock, setup := dated()
	e := startRex(t, setup)
	e.says("s1", idle)
	e.removed(removeChange, "s1")
	clock.hold(tenFifty)

	e.says("s1", idle)
	e.asks("s1", "Which port?")
	e.requireOK(e.withdraw("s1", `["c1"]`))

	require.Equal(t, []idleStack{{"s1", tenFifty.UnixMilli(), []string{}}}, e.idleStacks("/api/board"), "expected s1 flagged since 10:50")
}

func TestServer_a_session_removed_while_waiting_is_back_without_its_waiting_flag_once_it_asks(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup)
	e.says("s1", prompted)
	e.removed(removeChange, "s1")

	e.asks("s1", "Which port?")
	shown := e.entries("/api/board")

	require.Len(t, shown, 1, "expected the stack of s1")
	require.NotContains(t, shown[0], "waiting", "expected no waiting flag from before the remove")
}

func TestServer_a_removed_board_session_that_goes_idle_stays_absent_and_is_flagged_once_it_asks(t *testing.T) {
	t.Parallel()
	clock, setup := dated()
	e := startRex(t, setup)
	e.asks("s1", "Which port?")
	e.removed(removeChange, "s1")
	lines := len(e.lines())

	e.says("s1", idle)
	shown, changes := e.entries("/api/board"), e.entries(since(lines))
	e.restarted()
	restarted := e.entries("/api/board")
	e.asks("s1", "Which host?")
	asked := e.idleStacks("/api/board")
	e.says("s1", busy)
	clock.hold(tenFifty)
	e.says("s1", idle)
	e.requireOK(e.answer("c2", "db"))
	e.requireOK(e.send("s1"))

	require.Equal(t, []map[string]any{}, shown, "expected no stack of the removed session")
	require.Equal(t, []map[string]any{}, changes, "expected nothing of it in the changes since the remove")
	require.Equal(t, []map[string]any{}, restarted, "expected no stack after a docket restart")
	require.Equal(t, []idleStack{{"s1", 0, []string{"c2:open"}}}, asked, "expected s1 back with its new ask")
	require.Equal(t, []idleStack{{"s1", tenFifty.UnixMilli(), []string{}}}, e.idleStacks("/api/board"), "expected s1 flagged as any other")
}

func TestServer_a_removed_session_known_only_from_states_stays_removed_when_linked_until_it_asks(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup)
	e.says("s1", idle)
	e.removed(removeChange, "s1")

	e.linked("s1")
	shown := e.entries("/api/board")
	e.restarted()
	restarted := e.entries("/api/board")
	e.asks("s1", "Which port?")

	require.Equal(t, []map[string]any{}, shown, "expected no stack of the removed session once linked")
	require.Equal(t, []map[string]any{}, restarted, "expected no stack after a docket restart")
	require.Equal(t, []idleStack{{"s1", 0, []string{"c1:open"}}}, e.idleStacks("/api/board"), "expected s1 back with its ask")
}
