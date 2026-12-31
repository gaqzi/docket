package thread_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread"
)

// askedInFormat is an asks.posted line of one ask, given as it is written in JSON.
func askedInFormat(seq int, format, ask string) log.Line {
	return log.Line{Seq: seq, Session: "s1", Action: logline.ActionPosted,
		Data: jsontext.Value(`{"format":"` + format + `","kind":"story","project":"/work/shop","source":"story-1","asks":[` + ask + `]}`)}
}

func TestFromLines_gives_a_follow_up_the_quote_its_line_holds_over_the_card_among_the_lines(t *testing.T) {
	lines := []log.Line{
		askedInFormat(1, "kind", `{"id":"c1","question":"Which port?"}`),
		askedInFormat(2, "kind-follows", `{"id":"c2","question":"Which host?","follows":"c1","quoted":{"question":"Which port?","answer":"8080"}}`),
	}

	got, found, err := thread.FromLines(lines, "c2")

	require.NoError(t, err, "expected the lines to be read")
	require.True(t, found, "expected c2 to be found")
	want := &thread.Quote{Thread: "c1", Question: "Which port?", Answer: "8080"}
	require.Equal(t, want, got.Follows, "expected the quote with its answer")
}
