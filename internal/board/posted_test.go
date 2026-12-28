// What an asks.posted line of long or hostile texts gives the board: it is
// applied in good time, and what a page is shown of it stays small and shallow.

package board_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"
)

const promptly = 10 * time.Second

// okAsk is an ask under the id with the why and the detail bodies.
func okAsk(id, why string, bodies ...string) logline.Ask {
	a := logline.Ask{ID: id, Question: "Q?", Options: []string{"8080", "9090"}, Recommendation: "Use 8080", Why: why}
	for _, body := range bodies {
		a.Details = append(a.Details, logline.Detail{Title: "Deep", Body: body})
	}
	return a
}

// postedCall is the asks.posted line of one call of the asks.
func postedCall(t *testing.T, briefingText string, asks ...logline.Ask) log.Line {
	t.Helper()
	data, err := json.Marshal(logline.Posted{Mark: logline.PostedMarkOf("", asks), Project: "/work/shop", Source: "story-1", Kind: "story", Briefing: briefingText, Asks: asks})
	require.NoError(t, err, "expected the data of the call to encode")
	return line(1, "s1", logline.ActionPosted, string(data))
}

// applyPromptly is the board after the line, which must apply within promptly.
func applyPromptly(t *testing.T, l log.Line) *board.State {
	t.Helper()
	began := time.Now()
	s := apply(t, l)
	require.Less(t, time.Since(began), promptly, "expected the line to apply in good time")
	return s
}

// restartPromptly is the board a start gives on the state files of s and the
// line, which must take less than promptly.
func restartPromptly(t *testing.T, s *board.State, l log.Line) *board.State {
	t.Helper()
	files := texts(t, s)
	began := time.Now()
	again := begun(t, files, []log.Line{l})
	require.Less(t, time.Since(began), promptly, "expected the start to take little time")
	return again
}

type treeCard struct {
	BriefingDoc any `json:"briefingDoc"`
	WhyDoc      any `json:"whyDoc"`
	Details     []struct {
		BodyDoc any `json:"bodyDoc"`
	} `json:"details"`
}

type whyBlock struct {
	Kind   string `json:"kind"`
	Tokens []struct {
		Text string `json:"text"`
	} `json:"tokens"`
}

// firstWhyBlock is the first block of the card's why.
func firstWhyBlock(t *testing.T, c treeCard) whyBlock {
	t.Helper()
	raw, err := json.Marshal(c.WhyDoc)
	require.NoError(t, err, "expected the why's tree to encode")
	var blocks []whyBlock
	require.NoError(t, json.Unmarshal(raw, &blocks), "expected the why's tree to be a list of blocks")
	require.NotEmpty(t, blocks, "expected the why to have a tree")
	return blocks[0]
}

// treeCards is the trees of each card of the view, as it is encoded for the page.
func treeCards(t *testing.T, s *board.State) []treeCard {
	t.Helper()
	raw, err := json.Marshal(s.ChangedSince(0))
	require.NoError(t, err, "expected the view to encode")
	var view struct {
		Sessions []struct {
			Cards []treeCard `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal(raw, &view), "expected the encoded view to be JSON")
	var cards []treeCard
	for _, sess := range view.Sessions {
		cards = append(cards, sess.Cards...)
	}
	return cards
}

// joinedWhy is the text of the tokens of the only card's why.
func joinedWhy(t *testing.T, s *board.State) string {
	t.Helper()
	cards := treeCards(t, s)
	require.Len(t, cards, 1, "expected the card to be on the board")
	var joined strings.Builder
	for _, token := range firstWhyBlock(t, cards[0]).Tokens {
		joined.WriteString(token.Text)
	}
	return joined.String()
}

// jsonDepth is how deep the arrays and objects of a decoded tree nest.
func jsonDepth(v any) int {
	deepest := 0
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			deepest = max(deepest, jsonDepth(x))
		}
	case map[string]any:
		for _, x := range v {
			deepest = max(deepest, jsonDepth(x))
		}
	default:
		return 0
	}
	return deepest + 1
}

// requireShallowCard requires one card whose three trees are under 200 levels
// deep.
func requireShallowCard(t *testing.T, s *board.State) {
	t.Helper()
	cards := treeCards(t, s)
	require.Len(t, cards, 1, "expected the card to be on the board")
	require.Less(t, jsonDepth(cards[0].BriefingDoc), 200, "expected the briefing's tree to be shallower than 200 levels")
	require.Less(t, jsonDepth(cards[0].WhyDoc), 200, "expected the why's tree to be shallower than 200 levels")
	require.Less(t, jsonDepth(cards[0].Details[0].BodyDoc), 200, "expected the detail body's tree to be shallower than 200 levels")
}

func TestState_Apply_of_a_why_with_a_yang_code_fence_shows_the_code_whole_before_and_after_a_restart(t *testing.T) {
	code := "/* matches /etc/*.conf */\nleaf x { type string; }"
	l := postedCall(t, briefing, okAsk("c1", "```yang\n"+code+"\n```"))

	s := applyPromptly(t, l)
	again := restartPromptly(t, s, l)

	require.Equal(t, code, joinedWhy(t, s), "expected the card's code tokens to join to the code")
	require.Equal(t, code, joinedWhy(t, again), "expected the card's code tokens to join to the code after a restart")
}

func TestState_Apply_of_deeply_nested_quotes_keeps_every_tree_shallow(t *testing.T) {
	deep := func(n int) string { return strings.Repeat(">", n) + "a" }
	l := postedCall(t, deep(5200), okAsk("c1", deep(2000), deep(5200)))

	s := applyPromptly(t, l)

	requireShallowCard(t, s)
	requireShallowCard(t, restartPromptly(t, s, l))
}

func TestState_ChangedSince_of_a_table_of_many_columns_and_rows_is_small_and_fast(t *testing.T) {
	body := "a" + strings.Repeat("|a", 2499) + "\n" + "-" + strings.Repeat("|-", 2499) + "\n" + strings.Repeat("a\n", 4999)
	s := applyPromptly(t, postedCall(t, briefing, okAsk("c1", "w", body)))
	began := time.Now()

	raw, err := json.Marshal(s.ChangedSince(0))

	require.NoError(t, err, "expected the view to encode")
	require.Less(t, len(raw), 1<<20, "expected the view to be under 1 MB (cells bounded before parsing)")
	require.Less(t, time.Since(began), 3*time.Second, "expected the view in under 3 seconds")
}

// numberedAsks is n asks, c1 on, each with the why.
func numberedAsks(n int, why string) []logline.Ask {
	var asks []logline.Ask
	for i := range n {
		asks = append(asks, okAsk(fmt.Sprintf("c%d", i+1), why))
	}
	return asks
}

// requireTablesOnFirst checks that the why is a table on the first n cards and
// on no other.
func requireTablesOnFirst(t *testing.T, cards []treeCard, n int) {
	t.Helper()
	for i, c := range cards {
		require.Equal(t, i < n, firstWhyBlock(t, c).Kind == "table", "expected the why of card %d to be a table exactly when it is one of the first %d (each costs 100 of 4,096 after the briefing's 1)", i+1, n)
	}
}

func TestState_Apply_of_a_call_of_many_small_tables_shows_the_first_as_tables_within_the_cell_budget_of_the_call(t *testing.T) {
	table := "|a|b|\n|-|-|" + strings.Repeat("\n|1|2|", 23)

	s := applyPromptly(t, postedCall(t, briefing, numberedAsks(60, table)...))

	cards := treeCards(t, s)
	require.Len(t, cards, 60, "expected sixty cards on the board")
	requireTablesOnFirst(t, cards, 40)
}
