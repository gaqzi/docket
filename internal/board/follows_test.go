// What a follow-up quotes of the card it follows. The lines of a follow-up and
// its refusals are in internal/server/follows_test.go.

package board_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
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

func TestState_FinalQuote_refuses_a_card_the_board_does_not_hold_as_a_withdrawal_of_it_is(t *testing.T) {
	cases := []struct {
		name string
		card string
		want *board.RefusalError
	}{
		{"a number given before", "c3", &board.RefusalError{Kind: board.Conflict, Text: "thread c3 was already sent or withdrawn"}},
		{"a number never given", "c99", &board.RefusalError{Kind: board.NotFound, Text: "unknown thread c99"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, startedAt41(lastIDs))

			_, err := s.FinalQuote("s1", c.card)

			require.Equal(t, c.want, err, "expected the refusal of a follow-up of %s", c.card)
		})
	}
}
