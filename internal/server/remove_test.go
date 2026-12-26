// Black-box budget: a remove that withdraws the session's unsent cards, logs one
// line and takes the session off the board, also after a restart, is the happy
// path of POST /api/sessions/{session}/remove. A remove whose line cannot be
// logged, which has to leave the session as it was, is the unhappy one. Each
// other test is one server rule of the route or of replaying session.removed.
// The page's button is tested with the page.
//
// rex is the stand-in of start_test.go.

package server_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const removeChange = "p1:2"

func removeRequest(change, session string) request {
	return changed(change, pageRequest("/api/sessions/"+session+"/remove", ""))
}

func (e *rexEnv) remove(change, session string) reply {
	e.t.Helper()
	return e.exec(removeRequest(change, session))
}

func (e *rexEnv) removed(change, session string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.remove(change, session), 200)
}

func removeLine(change, session string) loggedLine {
	return loggedLine{"p1", "session.removed", map[string]any{"session": session, "change": change, "format": "change"}}
}

// namingRequest is a remove whose body is body, such as `{"cards":["c1"]}`.
func namingRequest(change, session, body string) request {
	return changed(change, pageRequest("/api/sessions/"+session+"/remove", body))
}

// removeLineNaming is the line of a remove that named the cards.
func removeLineNaming(change, session string, cards ...string) loggedLine {
	line := removeLine(change, session)
	named := []any{}
	for _, c := range cards {
		named = append(named, c)
	}
	line.Data["cards"] = named
	return line
}

// removeLineOf is the line of a remove with the list named, nil for one with no
// list.
func removeLineOf(change, session string, named []string) loggedLine {
	if named == nil {
		return removeLine(change, session)
	}
	return removeLineNaming(change, session, named...)
}

// noNullCards is lines without any "cards": null, which says the same as no
// "cards" in the line of a remove that named none.
func noNullCards(lines []loggedLine) []loggedLine {
	for _, l := range lines {
		if cards, ok := l.Data["cards"]; ok && cards == nil {
			delete(l.Data, "cards")
		}
	}
	return lines
}

// stack is what a board reply says of one session: whether it is marked
// removed or flagged waiting, and its cards as "<id>:<status>".
type stack struct {
	Session string
	Removed bool
	Waiting bool
	Cards   []string
}

// stacks lists the sessions of the board at path.
func (e *rexEnv) stacks(path string) []stack {
	e.t.Helper()
	got := e.do("GET", path, "", "")
	var b struct {
		Sessions []struct {
			Session string          `json:"session"`
			Removed bool            `json:"removed"`
			Waiting json.RawMessage `json:"waiting"`
			Cards   []sinceCard     `json:"cards"`
		} `json:"sessions"`
	}
	if got.status != 200 || json.Unmarshal([]byte(got.body), &b) != nil {
		e.t.Fatalf("expected a JSON board from %s, got %d %q", path, got.status, got.body)
	}
	stacks := []stack{}
	for _, s := range b.Sessions {
		cards := []string{}
		for _, c := range s.Cards {
			cards = append(cards, c.ID+":"+c.Status)
		}
		stacks = append(stacks, stack{Session: s.Session, Removed: s.Removed, Waiting: s.Waiting != nil, Cards: cards})
	}
	return stacks
}

func since(seq int) string { return "/api/board?since=" + strconv.Itoa(seq) }

// mixedEnv is a server with the session s1, whose card c1 is sent, c2 open, c3
// set aside and c4 answered, and the session s2 with the open card c5.
func mixedEnv(t *testing.T) *rexEnv {
	t.Helper()
	e := startRex(t)
	e.asks("s1", "Which port?", "Which host?", "Which name?", "Which disk?")
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("s1"))
	e.requireOK(e.later("c3"))
	e.requireOK(e.answer("c4", "ssd"))
	e.asks("s2", "Which shell?")
	return e
}

var otherStack = stack{Session: "s2", Cards: []string{"c5:open"}}

func TestServer_a_remove_withdraws_the_unsent_cards_logs_one_line_and_hides_the_session(t *testing.T) {
	t.Parallel()
	e := mixedEnv(t)
	e.requireOK(e.state("s1", stateBody("/work/shop", "permission prompt", "")))
	lines := len(e.lines())
	entry := mustJSONString([]map[string]any{{"session": "s1", "project": filepath.Join(e.workspace, "docket"), "cards": []any{}, "removed": true}})
	sessionsSince := func() reply {
		got := e.do("GET", since(lines), "", "")
		var b struct {
			Sessions json.RawMessage `json:"sessions"`
		}
		if got.status != 200 || json.Unmarshal([]byte(got.body), &b) != nil {
			t.Fatalf("expected a JSON board, got %d %q", got.status, got.body)
		}
		return reply{status: got.status, body: string(b.Sessions)}
	}

	got, seq := e.sendWithSeq(removeRequest(removeChange, "s1"))
	logged, shown, changes, at := e.newLines(lines), e.stacks("/api/board"), sessionsSince(), e.stacks(since(lines+1))
	e.restarted()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, strconv.Itoa(lines+1), seq, "Docket-Seq of the remove's line")
	require.Equal(t, []loggedLine{removeLine(removeChange, "s1")}, noNullCards(logged), "the one line of the remove")
	require.Equal(t, []stack{otherStack}, shown, "the board without the removed session")
	e.requireJSON(entry, changes, 200)
	require.Equal(t, []stack{}, at, "nothing of it in the changes since the remove")
	require.Equal(t, []stack{otherStack}, e.stacks("/api/board"), "still hidden after a docket restart")
	e.requireJSON(entry, sessionsSince(), 200)
	require.Equal(t, [][]string(nil), e.rexCalls(), "no rex call")
}

func TestServer_a_remove_whose_line_cannot_be_logged_leaves_the_session_until_resent(t *testing.T) {
	t.Parallel()
	e := mixedEnv(t)
	lines, before := len(e.lines()), e.load()
	e.log.fail = true

	failed := e.remove(removeChange, "s1")
	shown := e.load()
	e.log.fail = false
	again := e.remove(removeChange, "s1")

	e.requireJSON(`{"error":"cannot write the log: disk full"}`, failed, 500)
	require.Equal(t, before, shown, "the board as it was")
	e.requireJSON(`{}`, again, 200)
	require.Equal(t, []loggedLine{removeLine(removeChange, "s1")}, noNullCards(e.newLines(lines)), "one line")
}

func TestServer_a_removed_session_that_posts_again_is_shown_with_its_new_cards_only(t *testing.T) {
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
			e := mixedEnv(t)
			e.requireOK(e.state("s1", stateBody("/work/shop", "permission prompt", "")))
			before := len(e.lines())
			e.removed(removeChange, "s1")
			tt.between(e)

			e.asks("s1", "Which key?")

			back := stack{Session: "s1", Cards: []string{"c6:open"}}
			require.Equal(t, []stack{back, otherStack}, e.stacks("/api/board"), "the new card only, not waiting")
			require.Equal(t, []stack{{Session: "s1", Cards: []string{"c2:withdrawn", "c3:withdrawn", "c4:withdrawn", "c6:open"}}},
				e.stacks(since(before)), "the unsent cards withdrawn, to a page from before the remove")
			require.Equal(t, []stack{back}, e.stacks(since(before+1)), "the changes since the remove")
			require.Equal(t, []stack{
				{Session: "s1", Cards: []string{"c1:sent", "c2:withdrawn", "c3:withdrawn", "c4:withdrawn", "c6:open"}},
				otherStack,
			}, e.stacks(since(0)), "the sent card still sent")
		})
	}
}

func TestServer_a_repeated_remove_is_answered_as_done_with_the_first_seq_and_no_line(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		change  string
		between func(e *rexEnv)
	}{
		{"the same change", removeChange, func(*rexEnv) {}},
		{"the same change after a docket restart", removeChange, func(e *rexEnv) { e.restarted() }},
		{"another change", "p2:1", func(*rexEnv) {}},
		{"another change after a docket restart", "p2:1", func(e *rexEnv) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.asks("s1", "Which port?")
			e.removed(removeChange, "s1")
			e.asks("s2", "Which shell?")
			tt.between(e)
			lines := e.logged()

			got, seq := e.sendWithSeq(removeRequest(tt.change, "s1"))

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, "2", seq, "Docket-Seq of the line that removed it")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

// The reply to the second remove is lost, and it is sent again after the
// session is back.
func TestServer_a_remove_answered_as_done_with_no_line_does_nothing_when_sent_again(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.removed(removeChange, "s1")
	done, doneSeq := e.sendWithSeq(removeRequest("p2:1", "s1"))
	e.asks("s1", "Which key?")
	lines := e.logged()

	got, seq := e.sendWithSeq(removeRequest("p2:1", "s1"))

	e.requireJSON(`{}`, done, 200)
	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{"2", "2"}, []string{doneSeq, seq}, "Docket-Seq of the remove and of its resend")
	require.Equal(t, []stack{{Session: "s1", Cards: []string{"c2:open"}}}, e.stacks("/api/board"), "the session still shown with its new card")
	require.Equal(t, lines, e.logged(), "nothing logged")
}

func TestServer_a_session_that_came_back_can_be_removed_again(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.removed(removeChange, "s1")
	e.asks("s1", "Which key?")
	lines := len(e.lines())

	first, firstSeq := e.sendWithSeq(removeRequest(removeChange, "s1"))
	kept := e.stacks("/api/board")
	second, secondSeq := e.sendWithSeq(removeRequest("p1:3", "s1"))
	repeat, repeatSeq := e.sendWithSeq(removeRequest("p1:4", "s1"))

	e.requireJSON(`{}`, first, 200)
	require.Equal(t, []stack{{Session: "s1", Cards: []string{"c2:open"}}}, kept, "a resend of the first remove leaves it shown")
	e.requireJSON(`{}`, second, 200)
	e.requireJSON(`{}`, repeat, 200)
	require.Equal(t, []string{"2", "4", "4"}, []string{firstSeq, secondSeq, repeatSeq}, "Docket-Seq of each")
	require.Equal(t, []loggedLine{removeLine("p1:3", "s1")}, noNullCards(e.newLines(lines)), "a line for the second remove alone")
	require.Equal(t, []stack{}, e.stacks("/api/board"), "removed again")
}

func TestServer_a_remove_withdraws_the_cards_it_names_and_hides_the_session_once_none_is_left(t *testing.T) {
	t.Parallel()
	gone := stack{Session: "s1", Removed: true, Cards: []string{}}
	kept := func(cards ...string) stack { return stack{Session: "s1", Waiting: true, Cards: cards} }
	none := func(*rexEnv) {}
	tests := []struct {
		name string
		// given changes the cards of mixedEnv before the remove.
		given func(e *rexEnv)
		body  string
		// named is the list the line holds, nil for a remove with no list.
		named []string
		// shown is the first load after the remove, changes the reply to a
		// page from just before it, all every card of the board.
		shown, changes, all []stack
	}{
		{"some of the unsent cards", none, `{"cards":["c3","c4"]}`, []string{"c3", "c4"},
			[]stack{kept("c2:open"), otherStack},
			[]stack{kept("c3:withdrawn", "c4:withdrawn")},
			[]stack{kept("c1:sent", "c2:open", "c3:withdrawn", "c4:withdrawn"), otherStack}},
		{"beside cards sent, withdrawn, unknown and another session's",
			func(e *rexEnv) { e.requireOK(e.withdraw("s1", `["c3"]`)) },
			`{"cards":["c1","c3","c99","c5","c2"]}`, []string{"c1", "c3", "c99", "c5", "c2"},
			[]stack{kept("c4:answered"), otherStack},
			[]stack{kept("c2:withdrawn")},
			[]stack{kept("c1:sent", "c2:withdrawn", "c3:withdrawn", "c4:answered"), otherStack}},
		{"an empty list", none, `{"cards":[]}`, []string{},
			[]stack{kept("c2:open", "c3:later", "c4:answered"), otherStack},
			[]stack{},
			[]stack{kept("c1:sent", "c2:open", "c3:later", "c4:answered"), otherStack}},
		{"every unsent card", none, `{"cards":["c2","c3","c4"]}`, []string{"c2", "c3", "c4"},
			[]stack{otherStack}, []stack{gone}, []stack{gone, otherStack}},
		{"an empty list with no unsent card left", func(e *rexEnv) {
			e.requireOK(e.withdraw("s1", `["c2","c3"]`))
			e.requireOK(e.send("s1"))
		}, `{"cards":[]}`, []string{},
			[]stack{otherStack}, []stack{gone}, []stack{gone, otherStack}},
		{"no body", none, "", nil, []stack{otherStack}, []stack{gone}, []stack{gone, otherStack}},
		{"a body with no list", none, `{}`, nil, []stack{otherStack}, []stack{gone}, []stack{gone, otherStack}},
		{"a null list", none, `{"cards":null}`, nil, []stack{otherStack}, []stack{gone}, []stack{gone, otherStack}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := mixedEnv(t)
			e.requireOK(e.state("s1", stateBody("/work/shop", "permission prompt", "")))
			tt.given(e)
			before := len(e.lines())
			want := removeLineOf(removeChange, "s1", tt.named)

			got, seq := e.sendWithSeq(namingRequest(removeChange, "s1", tt.body))
			logged := e.newLines(before)
			shown, changes, all := e.stacks("/api/board"), e.stacks(since(before)), e.stacks(since(0))
			e.restarted()

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, strconv.Itoa(before+1), seq, "Docket-Seq of the remove's line")
			require.Equal(t, []loggedLine{want}, noNullCards(logged), "the one line of the remove")
			require.Equal(t, tt.shown, shown, "the first load after the remove")
			require.Equal(t, tt.changes, changes, "the changes since before the remove")
			require.Equal(t, tt.all, all, "every card")
			require.Equal(t, tt.shown, e.stacks("/api/board"), "the first load after a docket restart")
			require.Equal(t, tt.changes, e.stacks(since(before)), "the changes after a docket restart")
			require.Equal(t, tt.all, e.stacks(since(0)), "every card after a docket restart")
		})
	}
}

func TestServer_a_second_remove_naming_the_card_left_hides_the_session(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?", "Which host?")
	e.requireJSON(`{}`, e.exec(namingRequest(removeChange, "s1", `{"cards":["c1"]}`)), 200)
	lines := len(e.lines())

	got, seq := e.sendWithSeq(namingRequest("p1:3", "s1", `{"cards":["c2"]}`))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, "3", seq, "Docket-Seq of the second remove's line")
	require.Equal(t, []loggedLine{removeLineNaming("p1:3", "s1", "c2")}, e.newLines(lines), "a line for the second remove")
	require.Equal(t, []stack{}, e.stacks("/api/board"), "hidden")
}

func TestServer_a_remove_that_leaves_a_card_still_ends_the_land_in_progress(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.asks("claude-1", "Which port?")
	calls, lines := e.commands(), len(e.lines())

	e.requireJSON(`{}`, e.exec(namingRequest(removeChange, "claude-1", `{"cards":[]}`)), 200)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(time.Hour)
	polledCalls, logged := e.commands(), e.newLines(lines)
	shown, back := e.stacks("/api/board"), e.bareSessions("/api/board")
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)

	require.Equal(t, calls, polledCalls, "nothing typed, opened or closed after it")
	require.Equal(t, []loggedLine{removeLineNaming(removeChange, "claude-1")}, logged, "no step of the land logged after it")
	require.Equal(t, []stack{{Session: "claude-1", Cards: []string{"c1:open"}}}, shown, "shown with the card left")
	require.Equal(t, bare(e.linkedSession("claude-1")), back, "no label of the land")
	require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
}

// The session posts a card while the step is held, and the remove names none.
func TestServer_a_remove_that_leaves_a_card_still_stops_a_step_under_way(t *testing.T) {
	t.Parallel()
	// polled holds the request for the hand-off of a typed land.
	polled := func(t *testing.T, hold string) (*rexEnv, func() (wait func())) {
		t.Helper()
		e, _ := landedEnv(t)
		e.standIn(hold, "")
		return e, func() func() { return e.pollInBackground(10 * time.Minute) }
	}
	landing := func(t *testing.T, hold string) (*rexEnv, func() (wait func())) {
		t.Helper()
		e, _ := startLand(t)
		e.linked("claude-1")
		e.standIn(hold, "")
		return e, func() func() {
			land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
			return func() { e.received(land) }
		}
	}
	tests := []struct {
		name string
		// given readies the step, and returns what starts it.
		given func(t *testing.T, hold string) (*rexEnv, func() (wait func()))
		// The step is held in the rex call of the stand-in file hold, the last
		// of want.
		hold string
		want []string
	}{
		{"a request for the hand-off looking for the tab", polled, "hold-window-ls", []string{"window ls"}},
		{"a request for the hand-off pasted and not submitted", polled, "hold-send", []string{"window ls", "send -s"}},
		{"a land pasted and not submitted", landing, "hold-send", []string{"window ls", "send -s"}},
		{"a land in its Enter", landing, "hold-send-key", typingCommands},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, begin := tt.given(t, tt.hold)
			before, rexCalls := len(e.commands()), len(e.rexCalls())
			wait := begin()
			e.awaitCalls(rexCalls + len(tt.want))

			e.asks("claude-1", "Which port?")
			e.requireJSON(`{}`, e.exec(namingRequest(removeChange, "claude-1", `{"cards":[]}`)), 200)
			e.removeStandIn(tt.hold)
			wait()

			require.Equal(t, tt.want, e.newCommands(before), "the rex calls up to the held one and none after it")
			require.Equal(t, []stack{{Session: "claude-1", Cards: []string{"c1:open"}}}, e.stacks("/api/board"), "shown with the card left")
			require.Equal(t, noLabel, e.label("claude-1"), "no label of the land")
		})
	}
}

func TestServer_refuses_to_remove_a_session_it_does_not_know(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv)
	}{
		{"never heard of", func(*rexEnv) {}},
		{"its only state was forgotten at its end", func(e *rexEnv) {
			e.requireOK(e.state("s9", stateBody("/work/shop", "permission prompt", "")))
			e.ends("s9")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.asks("s1", "Which port?")
			tt.given(e)
			lines := e.logged()

			got := e.remove(removeChange, "s9")

			e.requireJSON(`{"error":"unknown session s9"}`, got, 404)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_refuses_a_remove_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	const path = "/api/sessions/s1/remove"
	headers := func(contentType, page, change string) map[string]string {
		return map[string]string{"Content-Type": contentType, "Docket-Page": page, changeHeader: change}
	}
	tests := []struct {
		name    string
		path    string
		headers map[string]string
		body    string
		status  int
		want    string
	}{
		{"not posted as JSON", path, headers("text/plain", "p1", removeChange), "", 415, "Content-Type must be application/json"},
		{"no page named", path, headers("application/json", "", removeChange), "", 400, "missing Docket-Page header"},
		{"a change id that is not one", path, headers("application/json", "p1", "not one"), "", 400, "Docket-Change is not valid"},
		{"a session id that is not one", "/api/sessions/a%20b/remove", headers("application/json", "p1", removeChange), "", 400,
			"session must be 1 to 128 letters, digits, dots, underscores or hyphens"},
		{"a body that is not JSON", path, headers("application/json", "p1", removeChange), `{"cards":`, 400, "invalid JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.asks("s1", "Which port?")
			lines := e.logged()

			got := e.exec(request{method: "POST", path: tt.path, headers: tt.headers, body: tt.body})

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_an_undo_after_a_remove_takes_back_only_other_sessions_changes(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?", "Which host?")
	e.asks("s2", "Which shell?")
	e.requireOK(e.answer("c3", "fish"))
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.later("c2"))
	e.removed(removeChange, "s1")

	first := e.undo()
	second := e.undo()
	shown := e.stacks("/api/board")
	e.asks("s1", "Which key?")

	e.requireJSON(`{"card":"c3"}`, first, 200)
	e.requireJSON(`{"error":"nothing to undo"}`, second, 409)
	require.Equal(t, []stack{{Session: "s2", Cards: []string{"c3:open"}}}, shown, "no undo brings the removed session back")
	require.Equal(t, []stack{
		{Session: "s1", Cards: []string{"c1:withdrawn", "c2:withdrawn", "c4:open"}},
		{Session: "s2", Cards: []string{"c3:open"}},
	}, e.stacks(since(0)), "the removed session's cards stay withdrawn")
}

func TestServer_only_new_asks_bring_a_removed_session_back(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		event func(e *rexEnv)
	}{
		{"it says it is waiting", func(e *rexEnv) {
			e.requireOK(e.state("claude-1", stateBody("/work/shop", "permission prompt", "")))
		}},
		{"it reports in from another tab", func(e *rexEnv) {
			e.requireOK(e.reportIn("claude-1", e.started(startRequest("p1:5", "docket", "auto", firstPrompt)).Token))
		}},
		{"it claims its answers", func(e *rexEnv) {
			e.requireJSON(mustJSONString(map[string]string{"batch": "b1", "text": answers1}), e.claim("claude-1"), 200)
		}},
		{"it asks to land", func(e *rexEnv) { e.land("claude-1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := startLand(t)
			e.linked("claude-1")
			e.asks("claude-1", "Which port?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("claude-1"))
			before := len(e.lines())
			e.removed(removeChange, "claude-1")

			tt.event(e)

			gone := []stack{{Session: "claude-1", Removed: true, Cards: []string{}}}
			require.Equal(t, []stack{}, e.stacks("/api/board"), "still not on the board")
			require.Equal(t, []stack{}, e.stacks(since(before+1)), "nothing of it in the changes since the remove")
			require.Equal(t, gone, e.stacks(since(before)), "still removed to a page from before the remove")
		})
	}
}

func TestServer_a_remove_ends_the_land_in_progress(t *testing.T) {
	t.Parallel()
	landing := func(*rexEnv, string) {}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		// after runs after the remove.
		after func(e *rexEnv)
	}{
		{"waiting for the hand-off", landing, func(*rexEnv) {}},
		{"waiting for the hand-off, then a docket restart", landing, func(e *rexEnv) { e.restarted() }},
		{"asked again for the hand-off", func(e *rexEnv, _ string) { e.poll(10 * time.Minute) }, func(*rexEnv) {}},
		{"the hand-off complete and no new tab yet", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopWithNoTab(logDir, "restart.opening")
		}, func(*rexEnv) {}},
		{"the new tab open and the old one not closed", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopAt(logDir, "session.started")
		}, func(*rexEnv) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			calls, lines := e.commands(), len(e.lines())

			e.removed(removeChange, "claude-1")
			removeCalls := e.commands()
			tt.after(e)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(time.Hour)
			polledCalls, logged := e.commands(), e.newLines(lines)
			e.asks("claude-1", "Which port?")
			back := e.bareSessions("/api/board")
			e.poll(time.Hour)
			calledOff := e.newActions(lines + 1)
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(0)

			require.Equal(t, calls, removeCalls, "no rex call by the remove")
			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed after it")
			require.Equal(t, []loggedLine{removeLine(removeChange, "claude-1")}, noNullCards(logged), "no step of the land logged after it")
			require.Equal(t, bare(e.linkedSession("claude-1")), back, "back with no label of the land")
			require.Equal(t, []string{"asks.posted"}, calledOff, "no landing to call off")
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
		})
	}
}

func TestServer_a_land_still_being_typed_when_its_session_is_removed_comes_to_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// The land is held in the rex call of the stand-in file hold, the last
		// of submitted.
		hold      string
		submitted []string
		// between runs once the land request has ended.
		between func(e *rexEnv)
	}{
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, func(*rexEnv) {}},
		{"in the paste, then a docket restart", "hold-send", []string{"window ls", "send -s"}, func(e *rexEnv) { e.restarted() }},
		{"in the Enter", "hold-send-key", typingCommands, func(*rexEnv) {}},
		{"in the Enter, then a docket restart", "hold-send-key", typingCommands, func(e *rexEnv) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t)
			e.linked("claude-1")
			e.standIn(tt.hold, "")
			before := len(e.commands())
			land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
			e.awaitCommand(tt.submitted[len(tt.submitted)-1])

			e.removed(removeChange, "claude-1")
			e.removeStandIn(tt.hold)
			e.received(land)
			calls, lines := e.commands(), len(e.lines())
			submitted := e.newCommands(before)
			tt.between(e)
			e.pollAt(time.Now().Add(time.Hour))
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.pollAt(time.Now().Add(2 * time.Hour))
			polledCalls, logged := e.commands(), e.newLines(lines)
			e.asks("claude-1", "Which port?")
			back := e.bareSessions("/api/board")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(0)

			require.Equal(t, tt.submitted, submitted, "nothing typed after the call under way")
			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed by later polls")
			require.Equal(t, []loggedLine{}, logged, "nothing logged by later polls")
			require.Equal(t, bare(e.linkedSession("claude-1")), back, "back and not landing")
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
		})
	}
}

func TestServer_a_land_not_yet_logged_as_requested_when_its_session_is_removed_types_nothing(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.standIn("hold-window-ls", "")
	before := len(e.commands())
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCalls(before + 1)

	e.removed(removeChange, "claude-1")
	e.removeStandIn("hold-window-ls")
	e.received(land)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.pollAt(time.Now().Add(time.Hour))
	commands := e.newCommands(before)
	e.asks("claude-1", "Which port?")
	back := e.bareSessions("/api/board")
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	calls := len(e.commands())
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)

	require.Equal(t, []string{"window ls"}, commands, "nothing typed, opened or closed")
	require.Equal(t, bare(e.linkedSession("claude-1")), back, "back and not landing")
	require.Equal(t, slices.Concat(typingCommands, restartCommands), e.newCommands(calls), "a later land typed and followed")
}

func TestServer_a_poll_step_under_way_when_its_session_is_removed_goes_no_further(t *testing.T) {
	t.Parallel()
	handedOver := func(e *rexEnv, logDir string) { e.writeHandOff(logDir, "claude-1", handOffFile) }
	nothingYet := func(*rexEnv, string) {}
	tests := []struct {
		name string
		// given readies the typed land of claude-1 for the poll.
		given func(e *rexEnv, logDir string)
		// The poll, after the land by after, is held in the rex call of the
		// stand-in file hold, the last of want.
		hold  string
		after time.Duration
		want  []string
		// actions are the lines logged from the remove on.
		actions []string
	}{
		{"a restart looking for the docket session", handedOver, "hold-ls", 0, []string{"ls --json"}, []string{"session.removed"}},
		{"a restart opening the new tab", handedOver, "hold", 0, []string{"ls --json", "window new"}, []string{"session.removed", "session.started"}},
		{"a restart listing the blocks of the old tab", handedOver, "hold-block-ls", 0, []string{"ls --json", "window new", "block ls"}, []string{"session.removed"}},
		{"a request for the hand-off looking for the tab", nothingYet, "hold-window-ls", 10 * time.Minute, []string{"window ls"}, []string{"session.removed"}},
		{"a request for the hand-off pasted and not submitted", nothingYet, "hold-send", 10 * time.Minute, []string{"window ls", "send -s"}, []string{"session.removed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			e.standIn(tt.hold, "")
			before, rexCalls := len(e.commands()), len(e.rexCalls())
			wait := e.pollInBackground(tt.after)
			e.awaitCalls(rexCalls + len(tt.want))
			lines := len(e.lines())

			e.removed(removeChange, "claude-1")
			e.removeStandIn(tt.hold)
			wait()
			e.poll(time.Hour)
			e.restarted()
			e.poll(2 * time.Hour)
			commands, actions := e.newCommands(before), e.newActions(lines)
			gone := e.bareSessions("/api/board")
			e.asks("claude-1", "Which port?")

			require.Equal(t, tt.want, commands, "the rex calls up to the held one and none after it")
			require.Equal(t, tt.actions, actions, "the lines from the remove on")
			require.Equal(t, []map[string]any{}, gone, "claude-1 not on the board")
			require.Equal(t, bare(e.linkedSession("claude-1")), e.bareSessions("/api/board"), "back with no label of the land")
		})
	}
}

// The close cannot be recalled: the tab closes, and docket refuses to log that
// of a session no longer landing.
func TestServer_a_remove_while_rex_closes_the_old_tab_of_a_restart_leaves_the_close_unlogged(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.standIn("hold-close", "")
	calls, lines := len(e.commands()), len(e.lines())
	wait := e.pollInBackground(0)
	e.awaitCommand("window close")

	e.removed(removeChange, "claude-1")
	e.removeStandIn("hold-close")
	wait()
	e.poll(time.Hour)
	e.restarted()
	e.poll(2 * time.Hour)
	commands, actions := e.newCommands(calls), e.newActions(lines)
	e.asks("claude-1", "Which port?")

	require.Equal(t, restartCommands, commands, "the close under way and no rex call after it")
	require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.removed"}, actions,
		"neither session.closed nor session.replaced")
	require.Equal(t, "cannot go on with the landing of session claude-1: session claude-1 is not landing\n", stderr.String(), "the refusal on stderr")
	require.Equal(t, bare(e.linkedSession("claude-1")), e.bareSessions("/api/board"), "back with no label of the land")
}

func TestServer_a_removed_landed_session_keeps_its_tab_and_is_closable_once_back(t *testing.T) {
	t.Parallel()
	e := closableEnv(t)
	calls := e.rexCalls()

	e.removed(removeChange, "claude-1")
	removeCalls := e.rexCalls()
	e.asks("claude-1", "Which port?")
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	back := e.bareSessions("/api/board")
	closed := e.close("p1:3", "claude-1")

	require.Equal(t, calls, removeCalls, "no rex call by the remove")
	require.Equal(t, bare(e.closableSession("claude-1")), back, "landed and closable as before")
	e.requireJSON(`{}`, closed, 200)
	require.Equal(t, [][]string{closeArgs("window:w1")}, e.rexCallsAfter(len(calls)), "its tab closed when asked")
}
