// The topic of an ask call: how it is logged and shown. The calls refused for
// their topic are rows of
// TestServer_refuses_a_call_with_its_first_failure_only_and_adds_nothing; which
// asks.posted lines the board refuses is in internal/things/board_test.go.

package server_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_an_ask_call_s_topic_is_logged_and_shown_on_its_card_and_a_blank_one_is_none(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 200)
	cases := []struct {
		name   string
		topic  string
		format string
		want   any
	}{
		{"a bead id", "dk-mt7", "kind-topic", "dk-mt7"},
		{"200 characters", long, "kind-topic", long},
		{"no topic", "", "kind", nil},
		{"only spaces", "   ", "kind", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			posted := e.postCall(okCall(okAsk("Which port?")).with(func(x *call) { x.Topic = c.topic }))

			e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, posted, 200)
			data := decodeMap(t, string(e.logged()[0].Data))
			require.Equal(t, []any{c.format, c.want}, []any{data["format"], data["topic"]}, "expected the format and topic of the asks.posted line")
			require.Equal(t, c.want, e.boardCard("c1")["topic"], "expected the topic of the card")
		})
	}
}

func TestServer_starts_on_a_log_of_lines_with_and_without_a_topic(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+
		kindLine("2", "c3", `"format":"kind-topic","kind":"story","topic":"dk-mt7"`)+
		kindLine("3", "c4", `"format":"kind","kind":"story"`)+
		kindLine("4", "c5", `"format":"kind-change-topic","kind":"story","change":"k1","topic":"dk-mt7"`))

	e := start(t, path)

	want := [][2]any{{"c1", nil}, {"c2", nil}, {"c3", "dk-mt7"}, {"c4", nil}, {"c5", "dk-mt7"}}
	require.Equal(t, want, e.cardFields("topic"), "expected the id and topic of each card")
}
