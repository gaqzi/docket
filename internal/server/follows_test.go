// An ask that follows an earlier card of its session: how it is logged, what
// its card quotes and that a refused call queues nothing. How the quote changes
// with the card followed, and each refusal of a card, is in
// internal/thread/follows_test.go, and the asks.posted lines the board refuses
// are in internal/things/board_test.go.

package server_test

import (
	"encoding/json/v2"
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
		{"a sent card", []request{picked, sendRequest("s1")}, `,"quoted":{"question":"Which port?","answer":"8080"}`, "8080"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := withPortAsked(t)
			e.given(c.state...)

			posted := e.postCall(okCall(okAsk("Which log?"), okAsk("Which host?").with(following("c1"))))

			e.requireJSON(`{"ids":["c2","c3"],"url":"`+docketURL+`"}`, posted, 200)
			want := askedData(`"format":"kind-follows"`, askData("c2", "Which log?", "")+","+askData("c3", "Which host?", `,"follows":"c1"`+c.quoted))
			require.Equal(t, decodeMap(t, want), e.lastData(), "expected the data of the call's line")
			require.Equal(t, map[string]*cardQuote{"c1": nil, "c2": nil, "c3": {Card: "c1", Question: "Which port?", Answer: c.answer}}, e.quotes(), "expected c3 alone to quote c1")
		})
	}
}

func TestServer_refuses_a_call_that_follows_a_card_not_its_own_and_queues_nothing(t *testing.T) {
	t.Parallel()
	follow := func(card string) ask { return okAsk("Which log?").with(following(card)) }
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	boardBefore, logBefore := e.board(), e.logged()

	got := e.postCall(okCall(follow("c1"), follow("c9")))

	e.requireJSON(`{"error":"unknown thread c9"}`, got, 404)
	e.requireUnchanged(boardBefore, logBefore)
}
