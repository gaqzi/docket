// Black-box budget: the working path of the idle flag (a session that went idle
// with nothing on the docket is on the board, flagged, also after a docket
// restart) and one server rule of removing such a session: a second remove is
// answered as done. When the flag shows, what time it holds, what the changes
// say of it and what a remove does to the board of a session docket knows only
// from its states are tested in internal/things. That a state after docket off is
// logged is with the other logging rules in session_state_test.go. The page's
// flag is tested with the page and in the browser, e2e/sessions/remove.spec.ts. The
// helpers here are shared with other tests.
//
// The log's clock is the test's, so a line's time is one the test set.

package server_test

import (
	"encoding/json/v2"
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
	for _, s := range e.entries("/api/snapshot") {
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
	shown := e.entries("/api/snapshot")
	after := e.entries(since(2))
	claimed := e.claim("s1")
	e.restarted()

	require.Len(t, shown, 2, "expected the stacks of s2 and s1")
	require.Equal(t, s1, shown[1], "expected the flagged stack of s1")
	require.Equal(t, []map[string]any{s1}, e.entries(since(1)), "expected s1 in the changes since before its flag")
	require.Equal(t, []map[string]any{}, after, "expected nothing changed since the flag")
	e.requireRefused(claimed, 404, "unknown session s1")
	require.Equal(t, s1, e.entries("/api/snapshot")[1], "expected the flag and its time after a docket restart")
}

// Only the server shows the replies to the removes and the lines they log. The
// board no longer takes the removed session as removable, so the second remove
// is answered as done only because the route first asks whether it was removed.
func TestServer_a_second_remove_of_a_session_known_only_from_states_is_answered_as_done_with_no_line(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup)
	e.says("s1", idle)
	lines := len(e.lines())

	got := e.remove(removeChange, "s1")
	logged := noNullCards(e.newLines(lines))
	after := e.logged()
	again, seq := e.sendWithSeq(removeRequest("p1:3", "s1"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{removeLine(removeChange, "s1")}, logged, "expected the one line of the remove")
	e.requireJSON(`{}`, again, 200)
	require.Equal(t, "2", seq, "Docket-Seq of the line that removed it")
	require.Equal(t, after, e.logged(), "nothing logged")
}
