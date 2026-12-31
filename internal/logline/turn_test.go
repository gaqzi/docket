package logline_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logjson"
	"docket/internal/logline"
)

func TestTurn_returns_the_data_of_an_older_line_without_its_format(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, action, data, want string
	}{
		{"a change's", logline.ActionAnswered, `{"format":"change","change":"k1","card":"c1"}`, `{"card":"c1","change":"k1"}`},
		{"one with no format, as it was", logline.ActionAnswered, `{"card":"c1", "answer":"a"}`, `{"card":"c1", "answer":"a"}`},
		{"asks of every part", logline.ActionPosted,
			`{"format":"kind-change-follows-topic","kind":"bug","change":"k1","topic":"t","asks":[{"follows":"c1"}]}`,
			`{"asks":[{"follows":"c1"}],"change":"k1","kind":"bug","topic":"t"}`},
		{"a send of answers that holds none", logline.ActionSent, `{"format":"answers","session":"s1"}`, `{"answers":[],"session":"s1"}`},
		{"a send of answers with a change that holds null", logline.ActionSent, `{"format":"answers-change","change":"k1","answers":null}`,
			`{"answers":[],"change":"k1"}`},
		{"a send of answers that holds them", logline.ActionSent, `{"format":"answers","answers":[{"card":"c1"}]}`, `{"answers":[{"card":"c1"}]}`},
		{"a send of another format, whose cards give the answers", logline.ActionSent, `{"format":"change","change":"k1","answers":[]}`, `{"change":"k1"}`},
		{"a send of no format", logline.ActionSent, `{"session":"s1","answers":[{"card":"c1"}]}`, `{"session":"s1"}`},
		{"a land called off for a branch", logline.ActionLandCalledOff, `{"format":"branch","branch":"fonts"}`, `{"branch":"fonts"}`},
		{"a land called off with no format, for a thread", logline.ActionLandCalledOff, `{"card":"c1","branch":"fonts"}`, `{"card":"c1"}`},
		{"a state with the owner's message, which has no change", logline.ActionSessionState,
			`{"format":"prompt","change":"k1","status":"idle"}`, `{"status":"idle"}`},
		{"a state with a change", logline.ActionSessionState, `{"format":"change","change":"k1","status":"idle"}`, `{"change":"k1","status":"idle"}`},
		{"a claimed message", logline.ActionClaimed, `{"format":"kind","kind":"message","batch":"b1"}`, `{"batch":"b1","kind":"message"}`},
		{"a session that left removed", logline.ActionSessionLeft, `{"format":"removed","removed":true}`, `{"removed":true}`},
		{"a review's outcome", logline.ActionReviewed, `{"format":"outcome","id":"r1"}`, `{"id":"r1"}`},
		{"a filed report's, its numbers kept", logline.ActionReportFiled,
			`{"format":"page-commit","pageCommit":"abc","model":{"n":9007199254740993}}`, `{"model":{"n":9007199254740993},"pageCommit":"abc"}`},
		{"data that is no object, as it was", logline.ActionAnswered, `"format"`, `"format"`},
		{"data of null, as it was", logline.ActionSent, `null`, `null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := logline.Turn(tt.action, jsontext.Value(tt.data))

			require.NoError(t, err, "expected Turn to take the data")
			require.Equal(t, tt.want, string(got), "expected the data of version 2")
		})
	}
}

func TestTurn_refuses_an_older_line_of_a_format_it_cannot_read(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, action, data, want string
	}{
		{"asks of an unknown format", logline.ActionPosted, `{"format":"change"}`, `unknown asks.posted format "change"`},
		{"asks with a kind format and no kind", logline.ActionPosted, `{"format":"kind"}`, `has the format "kind" and no kind`},
		{"asks with a change format and no change", logline.ActionPosted, `{"format":"kind-change","kind":"bug"}`, `has the format "kind-change" and no change`},
		{"asks with a follows format and no follows", logline.ActionPosted, `{"format":"kind-follows","kind":"bug"}`, `has the format "kind-follows" and no follows`},
		{"asks with a topic format and no topic", logline.ActionPosted, `{"format":"kind-topic","kind":"bug"}`, `has the format "kind-topic" and no topic`},
		{"a send of an unknown format", logline.ActionSent, `{"format":"nope"}`, `data of session.sent has an unknown format "nope"`},
		{"a send with a change format and no change", logline.ActionSent, `{"format":"answers-change"}`, `has the format "answers-change" and no change`},
		{"a report of an unknown format", logline.ActionReportFiled, `{"format":"nope"}`, `data of report.filed has an unknown format "nope"`},
		{"a report with no page commit", logline.ActionReportFiled, `{"format":"page-commit"}`, `has the format "page-commit" and no page commit`},
		{"a report with a change and no page commit", logline.ActionReportFiled, `{"format":"page-commit-change","change":"k1"}`,
			`has the format "page-commit-change" and no page commit`},
		{"a report with a change format and no change", logline.ActionReportFiled, `{"format":"page-commit-change","pageCommit":"a"}`,
			`has the format "page-commit-change" and no change`},
		{"a review of an unknown format", logline.ActionReviewed, `{"format":"change"}`, `data of report.reviewed has an unknown format "change"`},
		{"a claim of an unknown format", logline.ActionClaimed, `{"format":"change"}`, `data of batch.claimed has an unknown format "change"`},
		{"a claimed kind that is no message", logline.ActionClaimed, `{"format":"kind","kind":"answers"}`, `has the format "kind" and the kind "answers", not "message"`},
		{"a state of an unknown format", logline.ActionSessionState, `{"format":"nope"}`, `data of session.state has an unknown format "nope"`},
		{"a settled rename with a format", logline.ActionRenameSettled, `{"format":"change"}`, `data of session.rename-settled has an unknown format "change"`},
		{"a session left of an unknown format", logline.ActionSessionLeft, `{"format":"change"}`, `data of session.left has an unknown format "change"`},
		{"a session left removed with no removed", logline.ActionSessionLeft, `{"format":"removed","removed":false}`, `has the format "removed" and no removed`},
		{"a called off land of an unknown format", logline.ActionLandCalledOff, `{"format":"change"}`, `data of land.called-off has an unknown format "change"`},
		{"a called off land with no branch", logline.ActionLandCalledOff, `{"format":"branch"}`, `has the format "branch" and no branch`},
		{"any other line of an unknown format", logline.ActionAnswered, `{"format":"answers"}`, `data of card.answered has an unknown format "answers"`},
		{"a send whose answers are no list", logline.ActionSent, `{"format":"answers","answers":1}`, `data of session.sent is not valid`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := logline.Turn(tt.action, jsontext.Value(tt.data))

			require.ErrorContains(t, err, tt.want, "expected the line refused")
		})
	}
}

func TestRemoved_keeps_no_cards_and_an_empty_list_of_them_apart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, written string
		cards         []string
	}{
		{"one that names every card", `{"session":"s1"}`, nil},
		{"one that names none", `{"session":"s1","cards":[]}`, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			older, err := logline.Turn(logline.ActionRemoved, jsontext.Value(tt.written))
			require.NoError(t, err, "expected the older line to be turned")
			var read logline.Removed
			require.NoError(t, json.Unmarshal(older, &read), "expected the line to be read")

			got, err := json.Marshal(read, logjson.Writing)

			require.NoError(t, err, "expected the line to be written")
			require.Equal(t, tt.cards, read.Threads, "expected the cards read")
			require.Equal(t, tt.written, string(got), "expected it written as it was")
		})
	}
}
