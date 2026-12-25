// An ask that follows an earlier card of its session: how it is logged, what
// its card quotes and which calls are refused. How the quote changes with the
// card followed is in internal/board/follows_test.go, and the lines the server
// refuses to start on are in kind_test.go.

package server_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type cardQuote struct {
	Card     string `json:"card"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// quotes is what each card on the board quotes, by id; nil for a card that
// follows none.
func (e *env) quotes() map[string]*cardQuote {
	e.t.Helper()
	var board struct {
		Sessions []struct {
			Cards []struct {
				ID      string     `json:"id"`
				Follows *cardQuote `json:"follows"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(e.board().body), &board), "expected a JSON board")
	found := map[string]*cardQuote{}
	for _, s := range board.Sessions {
		for _, c := range s.Cards {
			found[c.ID] = c.Follows
		}
	}
	return found
}

func following(card string) func(*ask) {
	return func(a *ask) { a.Follows = card }
}

// askData is the data of okAsk(question) as logged under the id, followed by
// the extra members.
func askData(id, question, extra string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"],"recommendation":"Use 8080",` +
		`"why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]` + extra + `}`
}

// askedData is the data of an asks.posted line of okCall, with the format
// members and the asks.
func askedData(format, asks string) string {
	return `{` + format + `,"project":"/work/shop","source":"story-1","kind":"story","briefing":"` + briefing + `","asks":[` + asks + `]}`
}

func TestServer_a_follow_up_is_logged_with_the_quote_only_when_the_card_it_follows_is_final(t *testing.T) {
	t.Parallel()
	picked := answerRequest("c1", "8080")
	cases := []struct {
		name   string
		state  []request
		quoted string
		answer string
	}{
		{"an open card", nil, "", ""},
		{"an answered card", []request{picked}, "", "8080"},
		{"a card set aside", []request{laterRequest("c1")}, "", ""},
		{"a sent card", []request{picked, sendRequest("s1")}, `,"quoted":{"question":"Which port?","answer":"8080"}`, "8080"},
		{"a card withdrawn after a pick", []request{picked, withdrawRequest(`{"cards":["c1"]}`)}, `,"quoted":{"question":"Which port?","answer":""}`, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := withPortAsked(t)
			e.given(c.state...)

			posted := e.postCall(okCall(okAsk("Which host?").with(following("c1"))))

			e.requireJSON(`{"ids":["c2"],"url":"`+docketURL+`"}`, posted, 200)
			want := askedData(`"format":"kind-follows"`, askData("c2", "Which host?", `,"follows":"c1"`+c.quoted))
			require.Equal(t, decodeMap(t, want), e.lastData(), "expected the data of the follow-up's line")
			require.Equal(t, map[string]*cardQuote{"c1": nil, "c2": {Card: "c1", Question: "Which port?", Answer: c.answer}}, e.quotes(), "expected c2 alone to quote c1")
		})
	}
}

func TestServer_a_call_with_a_change_id_and_one_follow_up_is_logged_in_the_kind_change_follows_format_and_quotes_on_that_card(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	e.answer("c1", "8080")

	e.given(changed("k1", asksRequest(okCall(okAsk("Which disk?"), okAsk("Which host?").with(following("c1"))))))

	want := askedData(`"format":"kind-change-follows","change":"k1"`,
		askData("c2", "Which disk?", "")+`,`+askData("c3", "Which host?", `,"follows":"c1"`))
	require.Equal(t, decodeMap(t, want), e.lastData(), "expected the data of the call's line")
	require.Equal(t, map[string]*cardQuote{"c1": nil, "c2": nil, "c3": {Card: "c1", Question: "Which port?", Answer: "8080"}}, e.quotes(), "expected c3 alone to quote c1")
}

func TestServer_a_follow_up_of_a_sent_two_line_answer_shows_both_lines_before_and_after_a_restart(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	e.answer("c1", `on 8080\nand on 9090`)
	e.send("s1")
	e.given(asksRequest(okCall(okAsk("Which host?").with(following("c1")))))
	want := map[string]*cardQuote{"c1": nil, "c2": {Card: "c1", Question: "Which port?", Answer: "on 8080\nand on 9090"}}

	before := e.quotes()
	after := e.restart().quotes()

	require.Equal(t, want, before, "expected both lines quoted")
	require.Equal(t, want, after, "expected both lines quoted after the restart")
}

// The cards c8 and c9 are in no line: a quoted line needs no row of the card it
// follows.
func TestServer_starts_on_a_log_of_asks_from_before_and_after_follow_ups(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+
		answeredLine("2", `{"card":"c1","answer":"yes"}`)+
		kindLine("3", "c3", `"format":"kind","kind":"bug"`)+
		askLine("4", "c4", `"format":"kind-follows","kind":"bug"`, `,"follows":"c1"`)+
		askLine("5", "c5", `"format":"kind-change-follows","kind":"bug","change":"k1"`, `,"follows":"c9","quoted":{"question":"q9","answer":"one\ntwo"}`)+
		askLine("6", "c6", `"format":"kind-follows","kind":"bug"`, `,"follows":"c8","quoted":{"question":"q8","answer":""}`))

	e := start(t, path)

	want := map[string]*cardQuote{
		"c1": nil, "c2": nil, "c3": nil,
		"c4": {Card: "c1", Question: "q1", Answer: "yes"},
		"c5": {Card: "c9", Question: "q9", Answer: "one\ntwo"},
		"c6": {Card: "c8", Question: "q8", Answer: ""},
	}
	require.Equal(t, want, e.quotes(), "expected the quotes of the follow-ups and none on the older cards")
}

func TestServer_refuses_a_call_that_follows_a_card_not_its_own_and_queues_nothing(t *testing.T) {
	t.Parallel()
	follow := func(card string) ask { return okAsk("Which log?").with(following(card)) }
	cases := []struct {
		name   string
		asks   []ask
		status int
		text   string
	}{
		{"a card docket does not know", []ask{follow("c9")}, 404, "unknown thread c9"},
		{"another session's waiting card", []ask{follow("c1")}, 409, "thread c1 was posted by another session"},
		{"another session's sent card", []ask{follow("c2")}, 409, "thread c2 was posted by another session"},
		{"another session's withdrawn card", []ask{follow("c3")}, 409, "thread c3 was posted by another session"},
		{"a card of the same call", []ask{okAsk("Which disk?"), follow("c5")}, 404, "unknown thread c5"},
		{"a bad follows after a good one", []ask{follow("c4"), follow("c9")}, 404, "unknown thread c9"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.postCall(okCall(okAsk("q1"), okAsk("q2"), okAsk("q3")).with(func(x *call) { x.Session = "s2" }))
			e.answer("c2", "8080")
			e.send("s2")
			e.withdraw("s2", `["c3"]`)
			e.post("s1", "story-1", "Which port?")
			boardBefore, logBefore := e.board(), e.logged()

			got := e.postCall(okCall(c.asks...))

			e.requireJSON(`{"error":"`+c.text+`"}`, got, c.status)
			e.requireUnchanged(boardBefore, logBefore)
		})
	}
}
