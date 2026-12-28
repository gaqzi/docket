package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// startedAt41 is the first line of a file that follows one ending at seq 40;
// last holds the fields of the last ids given.
func startedAt41(last string) log.Line {
	return line(41, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":40,`+last+`"apply":[],"repeats":[]}`)
}

const lastIDs = `"card":"c12","batch":"b5","report":"r3",`

func TestState_the_next_ids_go_on_from_those_of_a_started_line(t *testing.T) {
	cases := []struct {
		name  string
		lines []log.Line
		want  []string
	}{
		{"none given before", []log.Line{startedAt41("")}, []string{"c1", "c2", "b1", "r1"}},
		{"the last ids given", []log.Line{startedAt41(lastIDs)}, []string{"c13", "c14", "b6", "r4"}},
		{"the rows applied before it are not counted again",
			[]log.Line{posted(29, "s1", "story-1", `[`+ask("c12", "Which port?")+`]`), reportFiled(30, "r3"), startedAt41(lastIDs)},
			[]string{"c13", "c14", "b6", "r4"}},
		{"what is added after it counts on",
			[]log.Line{startedAt41(lastIDs), posted(42, "s1", "story-1", `[`+ask("c13", "Which port?")+`]`), answered(43, "c13", "8080"), sent(44, "s1", "b6"), reportFiled(45, "r4")},
			[]string{"c14", "c15", "b7", "r5"}},
		{"a batch was sent and claimed",
			[]log.Line{posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`), answered(2, "c1", "8080"), sent(3, "s1", "b1"), claimed(4, "s1", "b1")},
			[]string{"c2", "c3", "b2", "r1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got := append(s.NextCardIDs(2), s.NextBatchID(), s.NextReportID())
			restarted := begun(t, texts(t, s), c.lines)
			again := append(restarted.NextCardIDs(2), restarted.NextBatchID(), restarted.NextReportID())

			require.Equal(t, c.want, got, "expected the next two card ids, the batch id and the report id")
			require.Equal(t, c.want, again, "expected the same ids after a restart")
		})
	}
}

func TestState_Projects_lists_those_of_a_started_line_each_once_before_the_sessions(t *testing.T) {
	s := apply(t,
		line(41, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":40,"apply":[],"repeats":[],"projects":["/work/docs","/work/blog","/work/docs"]}`),
		posted(42, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`))

	got := s.Projects()

	require.Equal(t, []string{"/work/docs", "/work/blog", "/work/shop"}, got, "expected the listed folders, then the session's")
}

func TestState_Apply_refuses_a_started_line_with_an_id_that_is_not_one(t *testing.T) {
	cases := []struct {
		name string
		last string
	}{
		{"a card with no letter", `"card":"12",`},
		{"a card that is a report", `"card":"r3",`},
		{"a batch that is a card", `"batch":"c5",`},
		{"a report with no number", `"report":"r",`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := board.New()

			err := s.Apply(startedAt41(c.last))

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected Apply to refuse the line")
			require.Equal(t, log.Invalid, refusal.Kind, "expected the line to be Invalid")
			require.NotContains(t, refusal.Text, "unknown action", "expected the refusal to be about the id")
		})
	}
}

func TestState_Check_of_a_thread_the_board_does_not_hold_tells_a_given_number_from_an_unknown_one(t *testing.T) {
	gone := func(id string) *log.RefusalError {
		return &log.RefusalError{Kind: log.Conflict, Text: "thread " + id + " was already sent or withdrawn"}
	}
	unknown := &log.RefusalError{Kind: log.NotFound, Text: "unknown thread c13"}
	cases := []struct {
		name string
		line log.Line
		want *log.RefusalError
	}{
		{"an answer of the last number given", answered(42, "c12", "8080"), gone("c12")},
		{"a park of an earlier number", later(42, "c3"), gone("c3")},
		{"a withdrawal of the last number given", withdrawn(42, "s1", `["c12"]`), gone("c12")},
		{"an answer above the last number", answered(42, "c13", "8080"), unknown},
		{"a park above the last number", later(42, "c13"), unknown},
		{"a withdrawal above the last number", withdrawn(42, "s1", `["c13"]`), unknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, startedAt41(lastIDs))

			err := s.Check(c.line)

			require.Equal(t, c.want, err, "expected the refusal of the line")
		})
	}
}

func TestState_Remember_keeps_a_line_for_its_change_id_and_changes_nothing_else(t *testing.T) {
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`))
	old := line(7, "p1", "card.answered", `{"card":"c1","answer":"8080","change":"k1","format":"change"}`)

	err := s.Remember(old)

	require.NoError(t, err, "expected Remember to take the line")
	got, ok := s.Marked("k1")
	require.True(t, ok, "expected the change id to be known")
	old.Data = []byte(`{"card":"c1"}`)
	require.Equal(t, old, got, "expected the line, with what a resend is answered with, remembered for the change id")
	requireView(t, sessionJSON(1, cardJSON("c1", "story-1", "Which port?", "open", "")), s, "the card and the seq unchanged")
}

func TestState_Remember_refuses_a_line_with_no_change_id(t *testing.T) {
	s := board.New()

	err := s.Remember(answered(7, "c1", "8080"))

	require.Error(t, err, "expected Remember to refuse a line with no change id")
}

func TestState_Remember_refuses_a_posted_line_with_no_change_id_as_invalid(t *testing.T) {
	s := board.New()

	err := s.Remember(asked(7, "s1", "c1"))

	want := &log.RefusalError{Kind: log.Invalid, Text: "data of asks.posted has no change"}
	require.Equal(t, want, err, "expected the refusal of the line")
}
