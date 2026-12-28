package change_test

import (
	"encoding/json"
	"testing"

	"docket/internal/change"

	"github.com/stretchr/testify/require"
)

// saying is an entry that answers with the word alone.
func saying(word string) func(change.Reply) map[string]any {
	return func(change.Reply) map[string]any { return map[string]any{"said": word} }
}

func TestAnswers_To_answers_what_the_entry_says_of_the_reply_of_the_line(t *testing.T) {
	answers := change.Answers{"asks.posted": func(r change.Reply) map[string]any { return map[string]any{"reply": r} }}

	got, err := answers.To(line(7, "asks.posted", `{"batch":"b1","asks":[{"id":"c4","title":"Which port?"}],"project":"/work/tides"}`))

	require.NoError(t, err, "expected To to read the line")
	want := map[string]any{"reply": change.Reply{Prompt: "b1", Asks: []change.AskID{{ID: "c4"}}}}
	require.Equal(t, want, got, "expected the entry's answer for the Reply of the line")
}

func TestAnswers_To_picks_the_entry_of_the_kind_of_the_line(t *testing.T) {
	answers := change.Answers{"asks.posted": saying("asked"), "report.filed": saying("filed"), "session.started": saying("started")}

	got, err := answers.To(line(7, "report.filed", `{}`))

	require.NoError(t, err, "expected To to read the line")
	require.Equal(t, map[string]any{"said": "filed"}, got, "expected the answer of report.filed")
}

func TestAnswers_To_answers_an_empty_map_for_a_kind_with_no_entry(t *testing.T) {
	answers := change.Answers{"asks.posted": saying("asked")}

	got, err := answers.To(line(7, "card.answered", `{"card":"c1"}`))

	require.NoError(t, err, "expected To to read the line")
	require.Equal(t, map[string]any{}, got, "expected an empty map that is not nil")
}

func TestAnswers_To_fails_on_data_that_is_no_Reply(t *testing.T) {
	cases := []struct {
		name   string
		action string
	}{
		{"of a kind with an entry", "asks.posted"},
		{"of a kind with no entry", "card.answered"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			answers := change.Answers{"asks.posted": saying("asked")}

			_, err := answers.To(line(7, c.action, `{"card":7}`))

			var cause *json.UnmarshalTypeError
			require.ErrorAs(t, err, &cause, "expected To to wrap the decoder's error")
			require.ErrorContains(t, err, "cannot read the data of logged line 7: ", "expected the error to name the line")
		})
	}
}
