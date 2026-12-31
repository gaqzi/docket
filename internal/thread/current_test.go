// Answering, parking, undoing and withdrawing the threads of the current log
// file, when a new one is held back, and the trees of their texts.

package thread_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/richtext"
)

func TestState_Apply_of_a_log_of_asks_from_before_and_after_kinds_gives_a_kind_to_the_newer_card_only(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "q1")+`,`+ask("c2", "q2")+`]`),
		askPosted(2, "c3", `"format":"kind","kind":"bug"`, ""),
	)

	cards := s.ChangedSince("s1", 0)

	require.Len(t, cards, 3, "expected the three cards")
	require.Equal(t, [][2]string{{"c1", ""}, {"c2", ""}, {"c3", "bug"}},
		[][2]string{{cards[0].ID, cards[0].Kind}, {cards[1].ID, cards[1].Kind}, {cards[2].ID, cards[2].Kind}},
		"expected no kind on the older cards and bug on the new one")
}

func TestState_Check_and_Apply_refuse_an_undo_that_does_not_match_the_last_pick_and_change_nothing(t *testing.T) {
	two := posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`)
	cases := []struct {
		name  string
		lines []log.Line
		undo  log.Line
		text  string
	}{
		{"nothing was picked", []log.Line{two}, undone(2, "c1"), "nothing to undo"},
		{"the card is not the last one picked", []log.Line{two, answered(2, "c1", "8080"), answered(3, "c2", "9090")}, undone(4, "c1"), "thread c1 is not the last change; c2 is"},
		{"the last pick was already undone", []log.Line{two, answered(2, "c1", "8080"), undone(3, "c1")}, undone(4, "c1"), "nothing to undo"},
		{"the pick was sent", []log.Line{two, answered(2, "c1", "8080"), sent(3, "s1", "b1")}, undone(4, "c1"), "nothing to undo"},
		{"an earlier pick was sent and the later one is gone with it", []log.Line{two, answered(2, "c2", "9090"), answered(3, "c1", "8080"), sent(4, "s1", "b1")}, undone(5, "c2"), "nothing to undo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)
			before := s.view()

			checked := s.Check(c.undo)
			applied := s.Apply(c.undo)

			var gotChecked, gotApplied *log.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, log.Conflict, gotChecked.Kind, "expected Check's refusal kind")
			require.Equal(t, log.Conflict, gotApplied.Kind, "expected Apply's refusal kind")
			require.Equal(t, c.text, gotChecked.Text, "expected Check's refusal text")
			require.Equal(t, c.text, gotApplied.Text, "expected Apply's refusal text")
			require.Equal(t, before, s.view(), "expected the board unchanged, seq included")
		})
	}
}

func TestState_LastChange_names_the_card_an_undo_would_take_back(t *testing.T) {
	two := posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`)
	cases := []struct {
		name  string
		lines []log.Line
		card  string
		ok    bool
	}{
		{"a card set aside", []log.Line{two, later(2, "c1")}, "c1", true},
		{"the newest pick, made under another page", []log.Line{two, answered(2, "c1", "8080"),
			line(3, "p2", logline.ActionAnswered, `{"card":"c2","answer":"8080"}`)}, "c2", true},
		{"a pick taken back", []log.Line{two, answered(2, "c1", "8080"), undone(3, "c1")}, "", false},
		{"a pick that was sent", []log.Line{two, answered(2, "c1", "8080"), sent(3, "s1", "b1")}, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			card, ok := s.LastChange()

			require.Equal(t, []any{c.card, c.ok}, []any{card, ok}, "expected the card an undo would take back")
		})
	}
}

func TestState_ToUndo_gives_the_named_thread_or_else_the_last_change_and_refuses_with_nothing_to_undo(t *testing.T) {
	two := posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`)
	picked := []log.Line{two, answered(2, "c1", "8080"), answered(3, "c2", "9090")}
	nothing := &log.RefusalError{Kind: log.Conflict, Text: "nothing to undo"}
	cases := []struct {
		name  string
		lines []log.Line
		named string
		want  string
		err   error
	}{
		{"no thread named", picked, "", "c2", nil},
		{"a thread named that is not the last change", picked, "c1", "c1", nil},
		{"no thread named and nothing to undo", []log.Line{two}, "", "", nothing},
		{"a thread named and nothing to undo", []log.Line{two}, "c1", "", nothing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got, err := s.ToUndo(c.named)

			require.Equal(t, []any{c.want, c.err}, []any{got, err}, "expected the thread to undo, or the refusal")
		})
	}
}

func TestState_NextCardIDs_counts_a_withdrawn_card_so_its_id_is_not_reused(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
		withdrawn(2, "s1", `["c1"]`),
	)

	require.Equal(t, []string{"c2", "c3"}, s.NextIDs(2), "expected ids after the withdrawn c1")
}

func TestState_Apply_a_withdrawal_drops_the_undo_entries_of_the_cards_it_withdrew(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
		later(2, "c1"),
		withdrawn(3, "s1", `["c1"]`),
	)
	before := s.view()

	checked := s.Check(undone(4, "c1"))
	applied := s.Apply(undone(4, "c1"))

	var gotChecked, gotApplied *log.RefusalError
	require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
	require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
	require.Equal(t, log.Conflict, gotApplied.Kind, "expected the refusal kind of undoing a withdrawn card's pick")
	require.Equal(t, "nothing to undo", gotChecked.Text, "expected Check's refusal text")
	require.Equal(t, "nothing to undo", gotApplied.Text, "expected Apply's refusal text")
	require.Equal(t, before, s.view(), "expected the board unchanged, seq included")
}

func TestState_Apply_a_withdrawal_drops_the_undo_entries_of_every_card_it_withdrew(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		later(2, "c1"),
		later(3, "c2"),
		withdrawn(4, "s1", `["c1","c2"]`),
	)
	before := s.view()

	checked := s.Check(undone(5, "c2"))
	applied := s.Apply(undone(5, "c2"))

	var gotChecked, gotApplied *log.RefusalError
	require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
	require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
	require.Equal(t, log.Conflict, gotApplied.Kind, "expected the refusal kind of undoing a withdrawn card's pick")
	require.Equal(t, "nothing to undo", gotChecked.Text, "expected Check's refusal text")
	require.Equal(t, "nothing to undo", gotApplied.Text, "expected Apply's refusal text")
	require.Equal(t, before, s.view(), "expected both cards still withdrawn, seq included")
}

func TestState_Check_and_Apply_refuse_a_withdrawal_that_does_not_fit_and_change_nothing(t *testing.T) {
	prior := []log.Line{
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`,`+ask("c3", "Q3")+`]`),
		posted(2, "s2", "story-2", `[`+ask("c4", "Q4")+`]`),
		answered(3, "c1", "8080"),
		sent(4, "s1", "b1"),
		withdrawn(5, "s1", `["c3"]`),
	}
	cases := []struct {
		name string
		line log.Line
		kind log.RefusalKind
		text string
	}{
		{"a card of another session", withdrawn(6, "s1", `["c4"]`), log.Conflict, "thread c4 was posted by another session"},
		{"a sent card", withdrawn(6, "s1", `["c1"]`), log.Conflict, "thread c1 was already answered: a"},
		{"a sent card of another session", withdrawn(6, "s2", `["c1"]`), log.Conflict, "thread c1 was posted by another session"},
		{"a sent card after one that could be withdrawn", withdrawn(6, "s1", `["c2","c1"]`), log.Conflict, "thread c1 was already answered: a"},
		{"a card already withdrawn", withdrawn(6, "s1", `["c3"]`), log.Conflict, "thread c3 was already withdrawn"},
		{"an unknown card", withdrawn(6, "s1", `["c9"]`), log.NotFound, "unknown thread c9"},
		{"a card named twice", withdrawn(6, "s1", `["c2","c2"]`), log.Invalid, "thread c2 is named twice"},
		{"no cards", withdrawn(6, "s1", `[]`), log.Invalid, "withdraw needs at least one thread"},
		{"one refused card among cards that could be withdrawn", withdrawn(6, "s1", `["c2","c4"]`), log.Conflict, "thread c4 was posted by another session"},
		{"the first refused card in the order named", withdrawn(6, "s1", `["c2","c9","c4"]`), log.NotFound, "unknown thread c9"},
		{"the first refused card in the order named, reversed", withdrawn(6, "s1", `["c4","c9"]`), log.Conflict, "thread c4 was posted by another session"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, prior...)
			before := s.view()

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			var gotChecked, gotApplied *log.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, c.kind, gotChecked.Kind, "expected Check's refusal kind")
			require.Equal(t, c.kind, gotApplied.Kind, "expected Apply's refusal kind")
			require.Equal(t, c.text, gotChecked.Text, "expected Check's refusal text")
			require.Equal(t, c.text, gotApplied.Text, "expected Apply's refusal text")
			require.Equal(t, before, s.view(), "expected the board unchanged, seq included")
		})
	}
}

func TestState_Apply_refuses_to_withdraw_several_sent_cards_with_the_answer_of_the_first_named(t *testing.T) {
	hosts := `{"id":"c2","question":"Which host?","options":["db1","db2"],` +
		`"recommendation":"db1","why":"It is near.","details":[]}`
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`,`+hosts+`]`),
		answered(2, "c1", "9090"),
		answered(3, "c2", "db1"),
		sent(4, "s1", "b1"),
	)

	err := s.Apply(withdrawn(5, "s1", `["c2","c1"]`))

	var got *log.RefusalError
	require.ErrorAs(t, err, &got, "expected Apply to refuse with a RefusalError")
	require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: "thread c2 was already answered: a"}, got, "expected the refusal to give the answer of c2 alone")
}

func TestState_Apply_an_answer_or_a_parking_of_a_withdrawn_card_is_refused_and_changes_nothing(t *testing.T) {
	cases := []struct {
		name  string
		setup []log.Line
		next  log.Line
	}{
		{"an answer", nil, answered(3, "c1", "8080")},
		{"a parking", nil, later(3, "c1")},
		{"an answer to a card that was answered before it was withdrawn", []log.Line{answered(2, "c1", "8080")}, answered(4, "c1", "9090")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := append([]log.Line{posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`)}, c.setup...)
			lines = append(lines, withdrawn(len(lines)+1, "s1", `["c1"]`))
			s := apply(t, lines...)
			before := s.view()

			checked := s.Check(c.next)
			applied := s.Apply(c.next)

			var gotChecked, gotApplied *log.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, log.Conflict, gotApplied.Kind, "expected the refusal kind")
			require.Equal(t, "thread c1 was withdrawn", gotChecked.Text, "expected Check's refusal text")
			require.Equal(t, "thread c1 was withdrawn", gotApplied.Text, "expected Apply's refusal text")
			require.Equal(t, before, s.view(), "expected the board unchanged, seq included")
		})
	}
}

func TestState_ChangedSince_renders_the_briefing_of_a_call_once_for_all_its_cards(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "One?")+`,`+ask("c2", "Two?")+`,`+ask("c3", "Three?")+`]`)

	cards := apply(t, post).ChangedSince("s1", 0)

	require.Len(t, cards, 3, "expected three cards from the one call")
	require.Same(t, &cards[0].BriefingDoc[0], &cards[1].BriefingDoc[0], "expected the cards of one call to share the one briefing tree rendered for the call")
	require.Same(t, &cards[0].BriefingDoc[0], &cards[2].BriefingDoc[0], "expected the cards of one call to share the one briefing tree rendered for the call")
}

// postedLine is an asks.posted line of one briefing and two asks, each with a
// why and one detail body, all five texts distinct by tag.
func postedLine(t *testing.T, seq int, tag string) log.Line {
	t.Helper()
	data, err := json.Marshal(logline.Posted{
		Project:  "docket",
		Source:   "epic",
		Briefing: "briefing " + tag,
		Asks: []logline.Ask{
			{ID: "c" + tag + "1", Question: "q1", Options: []string{"a", "b"}, Why: "why one " + tag,
				Details: []logline.Detail{{Title: "t", Body: "body one " + tag}}},
			{ID: "c" + tag + "2", Question: "q2", Options: []string{"a", "b"}, Why: "why two " + tag,
				Details: []logline.Detail{{Title: "t", Body: "body two " + tag}}},
		},
	}, logjson.Writing)
	require.NoError(t, err, "expected the posted data of line %s to encode", tag)
	return log.Line{Seq: seq, Session: "s1", Action: logline.ActionPosted, Data: data}
}

// wantTrees asserts that the two cards of the line tagged tag show the trees
// of that tag's texts.
func wantTrees(t *testing.T, s *state, tag string) {
	t.Helper()
	cards := s.ChangedSince("s1", 0)
	require.Len(t, cards, 2, "expected the two asks of line %s as cards", tag)
	md := richtext.Markdown
	require.Equal(t, md("briefing "+tag), cards[0].BriefingDoc, "expected the briefing tree of line %s on card 1", tag)
	require.Equal(t, md("briefing "+tag), cards[1].BriefingDoc, "expected the briefing tree of line %s on card 2", tag)
	require.Equal(t, md("why one "+tag), cards[0].WhyDoc, "expected the why tree of line %s on card 1", tag)
	require.Equal(t, md("why two "+tag), cards[1].WhyDoc, "expected the why tree of line %s on card 2", tag)
	require.Equal(t, md("body one "+tag), cards[0].Details[0].BodyDoc, "expected the body tree of line %s on card 1", tag)
	require.Equal(t, md("body two "+tag), cards[1].Details[0].BodyDoc, "expected the body tree of line %s on card 2", tag)
}

func TestState_Apply_after_two_checks_shows_the_trees_of_the_line(t *testing.T) {
	s := newState()
	l := postedLine(t, 1, "x")

	require.NoError(t, s.Check(l), "expected the first Check to accept the line")
	require.NoError(t, s.Check(l), "expected the second Check to accept the line")
	require.NoError(t, s.Apply(l), "expected the line to apply")

	wantTrees(t, s, "x")
}

func TestState_Apply_shows_its_own_trees_after_a_check_of_another_line(t *testing.T) {
	s := newState()

	require.NoError(t, s.Check(postedLine(t, 1, "x")), "expected Check to accept the other line")
	require.NoError(t, s.Apply(postedLine(t, 1, "y")), "expected the line to apply")

	wantTrees(t, s, "y")
}

func TestState_IsEmpty(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		lines []log.Line
		want  bool
	}{
		{"no card", nil, true},
		{"an open card", []log.Line{asked(1, "s1", "c1")}, false},
		{"a parked card", []log.Line{asked(1, "s1", "c1"), later(2, "c1")}, false},
		{"an answered card not sent", []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080")}, false},
		{"a sent card not picked up", []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1")}, true},
		{"a withdrawn card", []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`)}, true},
		{"one card withdrawn and one open", []log.Line{asked(1, "s1", "c1", "c2"), withdrawn(2, "s1", `["c1"]`)}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got := s.IsEmpty()

			require.Equal(t, c.want, got, "expected IsEmpty")
		})
	}
}

func TestState_an_open_card_holds_the_new_log_file_back(t *testing.T) {
	t.Parallel()
	s := apply(t, asked(1, "s1", "c1"))

	got := s.Set().Open()

	require.True(t, got, "expected Open to hold the new file back")
}

func TestState_Check_and_Apply_refuse_a_new_log_file_while_a_thread_is_open(t *testing.T) {
	s := apply(t, asked(1, "s1", "c1"))
	newFile := line(2, "", log.ActionOpened, `{}`)

	checked := s.Check(newFile)
	applied := s.Apply(newFile)

	want := &log.RefusalError{Kind: log.Conflict, Text: "log.opened with a thread neither sent nor withdrawn"}
	require.Equal(t, []error{want, want}, []error{checked, applied}, "expected Check and Apply to refuse the line")
	require.Equal(t, []stack{{session: "s1", cards: []string{"c1:open"}}}, stacks(s), "expected c1 still there")
}
