// What a follow-up quotes of the card it follows, and which cards it may
// follow. What the server logs for a follow-up is in
// internal/server/follows_test.go.

package board_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"
)

type quote struct {
	Card     string `json:"card"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type shownCard struct {
	ID      string `json:"id"`
	Follows *quote `json:"follows"`
}

// changedCards is the id and quote of each card changed after seq, as the view
// is encoded for the page.
func changedCards(t *testing.T, s *board.State, seq int) []shownCard {
	t.Helper()
	raw, err := json.Marshal(s.ChangedSince(seq))
	require.NoError(t, err, "expected the view to encode")
	var view struct {
		Sessions []struct {
			Cards []shownCard `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal(raw, &view), "expected the encoded view to be JSON")
	var cards []shownCard
	for _, sess := range view.Sessions {
		cards = append(cards, sess.Cards...)
	}
	return cards
}

// quotedFollowUp is a followUp whose line holds the quote of "Which port?" with
// the answer, given as it is written in JSON.
func quotedFollowUp(seq int, id, question, follows, answer string) log.Line {
	l := followUp(seq, id, question, follows)
	l.Data = json.RawMessage(strings.Replace(string(l.Data), `}]}`, `,"quoted":{"question":"Which port?","answer":"`+answer+`"}}]}`, 1))
	return l
}

// followUp is an asks.posted line of one card that follows another of s1.
func followUp(seq int, id, question, follows string) log.Line {
	return line(seq, "s1", "asks.posted", `{"format":"kind-follows","kind":"story","project":"/work/shop","source":"story-1","briefing":"`+briefing+`","asks":[`+
		strings.TrimSuffix(ask(id, question), "}")+`,"follows":"`+follows+`"}]}`)
}

func TestState_ChangedSince_lists_a_follow_up_with_the_current_answer_of_the_card_it_follows(t *testing.T) {
	follow := followUp(2, "c2", "Which host?", "c1")
	followLast := followUp(3, "c2", "Which host?", "c1")
	quoting := func(answer string) *quote { return &quote{Card: "c1", Question: "Which port?", Answer: answer} }
	both := func(answer string) []shownCard {
		return []shownCard{{ID: "c1"}, {ID: "c2", Follows: quoting(answer)}}
	}
	long := strings.Repeat("x", 5000)
	cases := []struct {
		name  string
		lines []log.Line
		since int
		want  []shownCard
	}{
		{"posted while the card is open", []log.Line{follow}, 1,
			[]shownCard{{ID: "c2", Follows: quoting("")}}},
		{"the card is answered", []log.Line{follow, answered(3, "c1", "8080")}, 2, both("8080")},
		{"the card is answered in typed words of two lines", []log.Line{follow, answered(3, "c1", `no, drop it\nkeep 9090`)}, 2,
			both("no, drop it\nkeep 9090")},
		{"the card is answered at length", []log.Line{follow, answered(3, "c1", long)}, 2, both(long)},
		{"the card is set aside after a pick", []log.Line{follow, answered(3, "c1", "8080"), later(4, "c1")}, 3, both("")},
		{"a pick made after the follow-up is undone", []log.Line{follow, answered(3, "c1", "8080"), undone(4, "c1")}, 3, both("")},
		{"a pick made before the follow-up is undone", []log.Line{answered(2, "c1", "8080"), followLast, undone(4, "c1")}, 3, both("")},
		{"the card is sent", []log.Line{follow, answered(3, "c1", "8080"), sent(4, "s1", "b1")}, 3, both("8080")},
		{"the card is withdrawn after a pick", []log.Line{follow, answered(3, "c1", "8080"), line(4, "s1", "cards.withdrawn", `{"cards":["c1"]}`)}, 3, both("")},
		{"posted after the card was answered", []log.Line{answered(2, "c1", "8080"), followLast}, 1, both("8080")},
		{"posted after the card was set aside", []log.Line{later(2, "c1"), followLast}, 1, both("")},
		{"posted after the card was withdrawn, its line holding the quote",
			[]log.Line{answered(2, "c1", "8080"), withdrawn(3, "s1", `["c1"]`), quotedFollowUp(4, "c2", "Which host?", "c1", "")}, 2, both("")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
			s := apply(t, append([]log.Line{post}, c.lines...)...)

			got := changedCards(t, s, c.since)

			require.Equal(t, c.want, got, "expected the cards changed after seq %d with their quotes", c.since)
		})
	}
}

func TestState_ChangedSince_quotes_only_the_card_a_follow_up_names(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		answered(2, "c1", "8080"),
		followUp(3, "c2", "Which host?", "c1"),
		answered(4, "c2", "9090"),
		followUp(5, "c3", "Which disk?", "c2"),
	)

	got := changedCards(t, s, 4)

	want := []shownCard{{ID: "c3", Follows: &quote{Card: "c2", Question: "Which host?", Answer: "9090"}}}
	require.Equal(t, want, got, "expected c3 to quote c2 and nothing of c1")
}

func TestState_FinalQuote_refuses_a_card_that_is_not_one_of_the_session_s(t *testing.T) {
	started := []log.Line{startedAt41(lastIDs)}
	others := []log.Line{
		posted(1, "s2", "story-9", `[`+ask("c1", "q1")+`,`+ask("c2", "q2")+`,`+ask("c3", "q3")+`]`),
		answered(2, "c2", "8080"),
		sent(3, "s2", "b1"),
		withdrawn(4, "s2", `["c3"]`),
		posted(5, "s1", "story-1", `[`+ask("c4", "Which port?")+`]`),
	}
	unknown := func(card string) *log.RefusalError {
		return &log.RefusalError{Kind: log.NotFound, Text: "unknown thread " + card}
	}
	anothers := func(card string) *log.RefusalError {
		return &log.RefusalError{Kind: log.Conflict, Text: "thread " + card + " was posted by another session"}
	}
	cases := []struct {
		name  string
		lines []log.Line
		card  string
		want  *log.RefusalError
	}{
		{"a number given before", started, "c3", &log.RefusalError{Kind: log.Conflict, Text: "thread c3 was already sent or withdrawn"}},
		{"a number never given", started, "c99", unknown("c99")},
		{"a card docket does not know", others, "c9", unknown("c9")},
		{"another session's waiting card", others, "c1", anothers("c1")},
		{"another session's sent card", others, "c2", anothers("c2")},
		{"another session's withdrawn card", others, "c3", anothers("c3")},
		{"a card of the same call, not on the board yet", others, "c5", unknown("c5")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			_, err := s.FinalQuote("s1", c.card)

			require.Equal(t, c.want, err, "expected the refusal of a follow-up of %s", c.card)
		})
	}
}

func TestState_FinalQuote_quotes_only_a_card_that_is_sent_or_withdrawn(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
	picked := answered(2, "c1", "8080")
	cases := []struct {
		name  string
		lines []log.Line
		want  *logline.Quote
	}{
		{"an open card", []log.Line{post}, nil},
		{"an answered card", []log.Line{post, picked}, nil},
		{"a card set aside", []log.Line{post, later(2, "c1")}, nil},
		{"a sent card", []log.Line{post, picked, sent(3, "s1", "b1")}, &logline.Quote{Question: "Which port?", Answer: "8080"}},
		{"a card withdrawn after a pick", []log.Line{post, picked, withdrawn(3, "s1", `["c1"]`)}, &logline.Quote{Question: "Which port?", Answer: ""}},
		{"a sent answer of two lines", []log.Line{post, answered(2, "c1", `on 8080\nand on 9090`), sent(3, "s1", "b1")},
			&logline.Quote{Question: "Which port?", Answer: "on 8080\nand on 9090"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got, err := s.FinalQuote("s1", "c1")

			require.NoError(t, err, "expected a follow-up of c1 to be allowed")
			require.Equal(t, c.want, got, "expected the quote the line of the follow-up holds")
		})
	}
}

func TestPostedMarkOf_gives_the_format_of_the_change_id_and_of_an_ask_that_follows(t *testing.T) {
	cases := []struct {
		name string
		id   string
		asks []logline.Ask
		want logline.Mark
	}{
		{"no id and no follows", "", []logline.Ask{{ID: "c2"}}, logline.Mark{Format: "kind"}},
		{"no id and a follows", "", []logline.Ask{{ID: "c2", Follows: "c1"}}, logline.Mark{Format: "kind-follows"}},
		{"an id and no follows", "k1", []logline.Ask{{ID: "c2"}}, logline.Mark{Change: "k1", Format: "kind-change"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, logline.PostedMarkOf(c.id, c.asks), "expected the mark of the line")
		})
	}
}

func TestPostedMarkOf_a_call_with_a_change_id_and_one_follow_up_gives_a_line_that_quotes_on_that_card(t *testing.T) {
	asks := []logline.Ask{
		{ID: "c2", Question: "Which disk?", Options: []string{"8080", "9090"}, Recommendation: "Use 8080", Why: "It is free on every machine.",
			Details: []logline.Detail{{Title: "Today", Body: "We log everything at info."}}},
		{ID: "c3", Question: "Which host?", Options: []string{"8080", "9090"}, Recommendation: "Use 8080", Why: "It is free on every machine.",
			Details: []logline.Detail{{Title: "Today", Body: "We log everything at info."}}, Follows: "c1"},
	}
	data, err := json.Marshal(logline.Posted{Mark: logline.PostedMarkOf("k1", asks), Project: "/work/shop", Source: "story-1", Kind: "story", Briefing: briefing, Asks: asks})
	require.NoError(t, err, "expected the data of the line to encode")
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`), answered(2, "c1", "8080"))

	require.NoError(t, s.Apply(line(3, "s1", logline.ActionPosted, string(data))), "expected the line to apply")

	want := `{"format":"kind-change-follows","change":"k1","project":"/work/shop","source":"story-1","kind":"story","briefing":"` + briefing + `","asks":[` +
		ask("c2", "Which disk?") + `,` + strings.TrimSuffix(ask("c3", "Which host?"), "}") + `,"follows":"c1"}]}`
	require.JSONEq(t, want, string(data), "expected the data of the call's line, with no quote in it")
	require.Equal(t, []shownCard{{ID: "c1"}, {ID: "c2"}, {ID: "c3", Follows: &quote{Card: "c1", Question: "Which port?", Answer: "8080"}}},
		changedCards(t, s, 0), "expected c3 alone to quote c1")
}

func TestState_ChangedSince_shows_both_lines_of_a_sent_answer_a_follow_up_quotes_before_and_after_a_restart(t *testing.T) {
	lines := []log.Line{
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		answered(2, "c1", `on 8080\nand on 9090`),
		sent(3, "s1", "b1"),
		quotedFollowUp(4, "c2", "Which host?", "c1", `on 8080\nand on 9090`),
	}
	want := []shownCard{{ID: "c1"}, {ID: "c2", Follows: &quote{Card: "c1", Question: "Which port?", Answer: "on 8080\nand on 9090"}}}

	s := apply(t, lines...)
	before := changedCards(t, s, 0)
	after := changedCards(t, begun(t, texts(t, s), lines), 0)

	require.Equal(t, want, before, "expected both lines quoted")
	require.Equal(t, want, after, "expected both lines quoted after a restart")
}

// The cards c8 and c9 are in no line: a quoted line needs no row of the card it
// follows.
func TestState_Apply_of_a_log_of_asks_from_before_and_after_follow_ups_quotes_those_of_the_follow_ups(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "q1")+`,`+ask("c2", "q2")+`]`),
		answered(2, "c1", "yes"),
		askPosted(3, "c3", `"format":"kind","kind":"bug"`, ""),
		askPosted(4, "c4", `"format":"kind-follows","kind":"bug"`, `,"follows":"c1"`),
		askPosted(5, "c5", `"format":"kind-change-follows","kind":"bug","change":"k1"`, `,"follows":"c9","quoted":{"question":"q9","answer":"one\ntwo"}`),
		askPosted(6, "c6", `"format":"kind-follows","kind":"bug"`, `,"follows":"c8","quoted":{"question":"q8","answer":""}`),
	)

	got := changedCards(t, s, 0)

	want := []shownCard{
		{ID: "c1"}, {ID: "c2"}, {ID: "c3"},
		{ID: "c4", Follows: &quote{Card: "c1", Question: "q1", Answer: "yes"}},
		{ID: "c5", Follows: &quote{Card: "c9", Question: "q9", Answer: "one\ntwo"}},
		{ID: "c6", Follows: &quote{Card: "c8", Question: "q8", Answer: ""}},
	}
	require.Equal(t, want, got, "expected the quotes of the follow-ups and none on the older cards")
}
