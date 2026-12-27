package board_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/richtext"
)

func line(seq int, session, action, data string) log.Line {
	return log.Line{Seq: seq, Session: session, Action: action, Data: json.RawMessage(data)}
}

func apply(t *testing.T, lines ...log.Line) *board.State {
	t.Helper()
	s := board.New()
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d to apply", l.Seq)
	}
	return s
}

const briefing = "the server story; the docs carry on"

func posted(seq int, session, source, asks string) log.Line {
	return line(seq, session, "asks.posted", `{"project":"/work/shop","source":"`+source+`","briefing":"`+briefing+`","asks":`+asks+`}`)
}

func answered(seq int, card, answer string) log.Line {
	return line(seq, "p1", "card.answered", `{"card":"`+card+`","answer":"`+answer+`"}`)
}

func later(seq int, card string) log.Line {
	return line(seq, "p1", "card.later", `{"card":"`+card+`"}`)
}

func sent(seq int, session, batch string) log.Line {
	return line(seq, "p1", "session.sent", `{"session":"`+session+`","batch":"`+batch+`"}`)
}

func claimed(seq int, session, batch string) log.Line {
	return line(seq, session, "batch.claimed", `{"batch":"`+batch+`"}`)
}

// claimedMessage is the claim of a message, claimed that of answers.
func claimedMessage(seq int, session, batch string) log.Line {
	return line(seq, session, "batch.claimed", `{"batch":"`+batch+`","format":"kind","kind":"message"}`)
}

func ask(id, question string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Today","body":"We log everything at info."}]}`
}

// para is the tree of a text of one plain line.
func para(text string) string {
	return `[{"kind":"paragraph","inlines":[{"kind":"text","text":"` + text + `"}]}]`
}

// cardJSON is a card as GET /api/board shows it, with the default ask's fields.
func cardJSON(id, source, question, status, answer string) string {
	return `{"id":"` + id + `","source":"` + source + `","briefing":"` + briefing + `","briefingDoc":` + para(briefing) + `,"kind":"","question":"` + question + `",` +
		`"options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":` + para("It is free on every machine.") + `,` +
		`"details":[{"title":"Today","body":"We log everything at info.","bodyDoc":` + para("We log everything at info.") + `}],"status":"` + status + `","answer":"` + answer + `"}`
}

// ofKind is the card of cardJSON with the kind.
func ofKind(kind, card string) string {
	return strings.Replace(card, `"kind":""`, `"kind":"`+kind+`"`, 1)
}

func sessionJSON(seq int, cards ...string) string {
	return `{"seq":` + strconv.Itoa(seq) + `,"sessions":[{"session":"s1","project":"/work/shop","cards":[` + strings.Join(cards, ",") + `]}]}`
}

// requireView compares the view, as it is encoded for the page, with the JSON wanted.
func requireView(t *testing.T, want string, s *board.State, msg string) {
	t.Helper()
	var w, g any
	require.NoError(t, json.Unmarshal([]byte(want), &w), "expected the wanted view to be JSON")
	raw, err := json.Marshal(s.ChangedSince(0))
	require.NoError(t, err, "expected the view to encode")
	require.NoError(t, json.Unmarshal(raw, &g), "expected the encoded view to be JSON")
	require.Equal(t, w, g, "expected %s", msg)
}

func TestState_ChangedSince_shows_a_card_in_full_and_follows_its_status(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
	cases := []struct {
		name  string
		lines []log.Line
		want  string
	}{
		{"a posted card is open with an empty answer", []log.Line{post},
			sessionJSON(1, cardJSON("c1", "story-1", "Which port?", "open", ""))},
		{"an answered card shows its answer", []log.Line{post, answered(2, "c1", "8080")},
			sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "answered", "8080"))},
		{"a typed answer that is no option is held as it was typed", []log.Line{post, answered(2, "c1", "no, drop it")},
			sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "answered", "no, drop it"))},
		{"a later answer replaces an earlier one", []log.Line{post, answered(2, "c1", "8080"), answered(3, "c1", "9090")},
			sessionJSON(3, cardJSON("c1", "story-1", "Which port?", "answered", "9090"))},
		{"later drops the answer the card had", []log.Line{post, answered(2, "c1", "8080"), later(3, "c1")},
			sessionJSON(3, cardJSON("c1", "story-1", "Which port?", "later", ""))},
		{"an answer after later makes the card answered", []log.Line{post, later(2, "c1"), answered(3, "c1", "9090")},
			sessionJSON(3, cardJSON("c1", "story-1", "Which port?", "answered", "9090"))},
		{"later on an open card marks it later", []log.Line{post, later(2, "c1")},
			sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "later", ""))},
		{"a sent card is sent and keeps its answer", []log.Line{post, answered(2, "c1", "8080"), sent(3, "s1", "b1")},
			sessionJSON(3, cardJSON("c1", "story-1", "Which port?", "sent", "8080"))},
		{"each card of a call of the kind format shows its kind as written", []log.Line{line(1, "s1", "asks.posted",
			`{"format":"kind","kind":"Spike","project":"/work/shop","source":"story-1","briefing":"`+briefing+`","asks":[`+ask("c1", "Which port?")+`,`+ask("c2", "Which host?")+`]}`)},
			sessionJSON(1, ofKind("Spike", cardJSON("c1", "story-1", "Which port?", "open", "")), ofKind("Spike", cardJSON("c2", "story-1", "Which host?", "open", "")))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requireView(t, c.want, apply(t, c.lines...), c.name)
		})
	}
}

func TestState_Apply_of_a_log_of_asks_from_before_and_after_kinds_gives_a_kind_to_the_newer_card_only(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "q1")+`,`+ask("c2", "q2")+`]`),
		askPosted(2, "c3", `"format":"kind","kind":"bug"`, ""),
	)

	cards := s.ChangedSince(0).Sessions[0].Cards

	require.Len(t, cards, 3, "expected the three cards")
	require.Equal(t, [][2]string{{"c1", ""}, {"c2", ""}, {"c3", "bug"}},
		[][2]string{{cards[0].ID, cards[0].Kind}, {cards[1].ID, cards[1].Kind}, {cards[2].ID, cards[2].Kind}},
		"expected no kind on the older cards and bug on the new one")
}

func TestState_ChangedSince_shows_a_detail_s_option_and_omits_it_from_a_detail_without_one(t *testing.T) {
	asks := `[{"id":"c1","question":"Which port?","options":["8080","9090","7070"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Why 7070","body":"Nothing else listens there.","option":"7070"},{"title":"Today","body":"We log everything at info."}]}]`
	want := `{"seq":1,"sessions":[{"session":"s1","project":"/work/shop","cards":[` +
		`{"id":"c1","source":"story-1","briefing":"` + briefing + `","briefingDoc":` + para(briefing) + `,"kind":"","question":"Which port?","options":["8080","9090","7070"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":` + para("It is free on every machine.") + `,"details":[` +
		`{"title":"Why 7070","body":"Nothing else listens there.","bodyDoc":` + para("Nothing else listens there.") + `,"option":"7070"},` +
		`{"title":"Today","body":"We log everything at info.","bodyDoc":` + para("We log everything at info.") + `}],"status":"open","answer":""}]}]}`

	lines := []log.Line{posted(1, "s1", "story-1", asks)}

	s := apply(t, lines...)

	requireView(t, want, s, "a detail's option shown only on the detail that has one")
	requireView(t, want, begun(t, texts(t, s), lines), "the same after a restart")
}

func TestState_Apply_reads_the_blocks_of_a_log_line_written_before_the_rename_as_briefing(t *testing.T) {
	legacy := line(1, "s1", "asks.posted", `{"project":"/work/shop","source":"story-1","blocks":"`+briefing+`","asks":[`+ask("c1", "Which port?")+`]}`)

	requireView(t, sessionJSON(1, cardJSON("c1", "story-1", "Which port?", "open", "")), apply(t, legacy), "a card posted with blocks shows it as briefing")
}

func TestState_ChangedSince_of_an_empty_state_is_seq_0_with_no_sessions(t *testing.T) {
	require.Equal(t, board.View{Sessions: []board.SessionView{}}, board.New().ChangedSince(0), "expected an empty view")
}

func TestState_Apply_a_send_takes_the_answered_cards_and_leaves_the_rest(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`,`+ask("c3", "Q3")+`,`+ask("c4", "Q4")+`]`),
		answered(2, "c1", "8080"),
		answered(3, "c2", "9090"),
		later(4, "c2"),
		answered(5, "c4", "typed"),
		sent(6, "s1", "b1"),
	)

	requireView(t, sessionJSON(6,
		cardJSON("c1", "story-1", "Q1", "sent", "8080"),
		cardJSON("c2", "story-1", "Q2", "later", ""),
		cardJSON("c3", "story-1", "Q3", "open", ""),
		cardJSON("c4", "story-1", "Q4", "sent", "typed"),
	), s, "answered cards sent, later and open cards unchanged, all kept in id order")
}

func TestState_NextBatch_carries_every_answer_in_the_order_the_asks_arrived(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`,`+ask("c2", "Which host?")+`]`),
		posted(2, "s1", "story-2", `[`+ask("c3", "Keep the old flag?")+`,`+ask("c4", "Rename the package?")+`]`),
		answered(3, "c1", "8080"),
		answered(4, "c3", "no, drop it"),
		later(5, "c4"),
		sent(6, "s1", "b1"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after Send")
	want := board.Batch{
		ID:   "b1",
		Text: "c1: a\nc3: no, drop it\n",
	}
	require.Equal(t, want, got, "expected one id: answer line per answered card, none for the later or open cards")
}

func TestState_NextBatch_indents_the_continuation_lines_of_a_multi_line_answer(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		want   string
	}{
		{name: "a forged id line is indented", answer: `x\nc3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a carriage return and line feed is one line break", answer: `x\r\nc3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a lone carriage return is a line break", answer: `x\rc3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a vertical tab is a line break", answer: `x\u000bc3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a form feed is a line break", answer: `x\fc3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a next line character is a line break", answer: `x\u0085c3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a line separator is a line break", answer: `x\u2028c3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "a paragraph separator is a line break", answer: `x\u2029c3: forged`, want: "c1: x\n  c3: forged\n"},
		{name: "every continuation line is indented", answer: `x\ny\nz`, want: "c1: x\n  y\n  z\n"},
		{name: "a single line is left as it is", answer: `c3: not forged`, want: "c1: c3: not forged\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t,
				posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
				answered(2, "c1", tt.answer),
				sent(3, "s1", "b1"),
			)

			got, ok := s.NextBatch("s1")

			require.True(t, ok, "expected a batch for s1 after Send")
			require.Equal(t, board.Batch{ID: "b1", Text: tt.want}, got, "expected only the first line of the answer opening a line with the card id")
		})
	}
}

func TestState_NextBatch_carries_the_latest_answer_of_a_card_answered_twice(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		answered(2, "c1", "8080"),
		answered(3, "c1", "9090"),
		sent(4, "s1", "b1"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after Send")
	want := board.Batch{ID: "b1", Text: "c1: b\n"}
	require.Equal(t, want, got, "expected b1 holding the second answer of c1 only")
}

func TestState_NextBatch_lists_answers_in_the_order_the_asks_arrived_across_posts(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-2", `[`+ask("c1", "Which db?")+`]`),
		posted(2, "s1", "story-1", `[`+ask("c2", "Which port?")+`,`+ask("c3", "Which host?")+`]`),
		answered(3, "c3", "local"),
		answered(4, "c2", "8080"),
		answered(5, "c1", "pg"),
		sent(6, "s1", "b1"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after Send")
	want := board.Batch{ID: "b1", Text: "c1: pg\nc2: a\nc3: local\n"}
	require.Equal(t, want, got, "expected answer lines in the order the asks arrived, whatever the order answered")
}

func TestState_NextBatch_leaves_out_the_open_and_later_cards(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
		posted(2, "s1", "story-2", `[`+ask("c2", "Q2")+`]`),
		posted(3, "s1", "story-1", `[`+ask("c3", "Q3")+`]`),
		posted(4, "s1", "story-2", `[`+ask("c4", "Q4")+`]`),
		answered(5, "c4", "8080"),
		later(6, "c3"),
		sent(7, "s1", "b1"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after Send")
	want := board.Batch{ID: "b1", Text: "c4: a\n"}
	require.Equal(t, want, got, "expected only the answered card c4, nothing for the open c1, c2 or the later c3")
}

func TestState_NextBatch_after_a_second_send_carries_only_the_cards_answered_since(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		answered(2, "c1", "8080"),
		sent(3, "s1", "b1"),
		claimed(4, "s1", "b1"),
		answered(5, "c2", "9090"),
		sent(6, "s1", "b2"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after the second Send")
	want := board.Batch{ID: "b2", Text: "c2: b\n"}
	require.Equal(t, want, got, "expected b2 holding only c2")
}

func TestState_NextBatch_is_per_session_and_a_claimed_batch_is_gone(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		posted(2, "s2", "story-9", `[`+ask("c2", "Which host?")+`]`),
		answered(3, "c1", "8080"),
		answered(4, "c2", "9090"),
		sent(5, "s1", "b1"),
		sent(6, "s2", "b2"),
	)

	s2, s2ok := s.NextBatch("s2")
	require.NoError(t, s.Apply(claimed(7, "s2", "b2")), "expected the claim of b2 to apply")
	_, s2again := s.NextBatch("s2")
	s1, s1ok := s.NextBatch("s1")

	require.True(t, s2ok, "expected a batch for s2 before its claim")
	require.Equal(t, board.Batch{ID: "b2", Text: "c2: b\n"}, s2, "expected s2 to be given its own answer only")
	require.False(t, s2again, "expected no batch for s2 once b2 is claimed")
	require.True(t, s1ok, "expected s1 still to hold b1")
	require.Equal(t, board.Batch{ID: "b1", Text: "c1: a\n"}, s1, "expected s1 still to hold its own answer only")
}

func TestState_Apply_a_send_leaves_another_session_s_answered_card_answered_and_gives_it_no_batch(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		posted(2, "s3", "story-4", `[`+ask("c2", "Which host?")+`]`),
		answered(3, "c1", "8080"),
		answered(4, "c2", "9090"),
		sent(5, "s1", "b1"),
	)

	_, ok := s.NextBatch("s3")

	require.False(t, ok, "expected no batch for s3, which was never sent")
	want := `{"seq":5,"sessions":[` +
		`{"session":"s1","project":"/work/shop","cards":[` + cardJSON("c1", "story-1", "Which port?", "sent", "8080") + `]},` +
		`{"session":"s3","project":"/work/shop","cards":[` + cardJSON("c2", "story-4", "Which host?", "answered", "9090") + `]}]}`
	requireView(t, want, s, "s1's card sent and s3's card still answered")
}

func TestState_Apply_refuses_a_line_that_does_not_fit_the_state(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
	sentCard := []log.Line{answered(2, "c1", "8080"), sent(3, "s1", "b1")}
	askedSinceLand := []log.Line{
		line(2, "p1", board.ActionStarted, `{"token":"dk-0000000a","window":"window:w1","dir":"/work/shop"}`),
		line(3, "s1", board.ActionLinked, `{"tab":"dk-0000000a"}`),
		line(4, "s1", board.ActionLandRequested, `{}`),
		line(5, "s1", board.ActionLandTyped, `{}`),
		posted(6, "s1", "story-1", `[`+ask("c2", "Which host?")+`]`),
	}
	const follows = `,"follows":"c1"`
	// lacking is a line that lacks what its format says.
	lacking := func(name, fields, extra, format, missing string) refusedLine {
		return refusedLine{name, nil, askPosted(2, "c4", fields, extra), board.Invalid,
			`data of asks.posted has the format "` + format + `" and no ` + missing}
	}
	cases := []refusedLine{
		{"unknown action", nil, line(4, "s1", "card.exploded", `{}`), board.Invalid, `unknown action "card.exploded"`},
		{"a report reviewed in an unknown format", []log.Line{reportFiled(2, "r1")}, line(4, "", board.ActionReviewed, `{"id":"r1","format":"later","bead":"dk-7"}`),
			board.Invalid, `data of report.reviewed has an unknown format "later"`},
		{"data of the wrong shape", nil, line(4, "s1", "card.answered", `[1]`),
			board.Invalid, wrongShape(t, "card.answered")},
		{"answer for an unknown card", nil, answered(4, "c9", "8080"), board.NotFound, "unknown thread c9"},
		{"later for an unknown card", nil, later(4, "c9"), board.NotFound, "unknown thread c9"},
		{"later with data of the wrong shape", nil, line(4, "s1", "card.later", `[1]`),
			board.Invalid, wrongShape(t, "card.later")},
		{"later for a card already sent", sentCard, later(4, "c1"), board.Conflict, "thread c1 already sent"},
		{"answer for a card already sent", sentCard, answered(4, "c1", "9090"), board.Conflict, "thread c1 already sent"},
		{"batch for an unknown session", nil, sent(4, "s9", "b1"), board.NotFound, "unknown session s9"},
		{"a send with nothing ever answered", nil, sent(4, "s1", "b1"), board.Conflict, "nothing to send"},
		{"a second send with nothing answered", sentCard, sent(4, "s1", "b2"), board.Conflict, "nothing to send"},
		{"a complete hand-off after a card posted since the land", askedSinceLand, line(7, "s1", board.ActionHandOffComplete, `{"handoff":"carry on"}`),
			board.Conflict, "session s1 posted thread c2 since its land"},
		{"asks of a format of a later docket", nil, askPosted(2, "c3", `"format":"kind-v9","kind":"bug"`, ""),
			board.Invalid, `unknown asks.posted format "kind-v9"`},
		{"asks of a null format", nil, askPosted(2, "c3", `"format":null,"kind":"bug"`, ""),
			board.Invalid, "unknown asks.posted format null"},
		{"asks of the format of a page's change", nil, askPosted(2, "c3", `"format":"change","kind":"bug"`, ""),
			board.Invalid, `unknown asks.posted format "change"`},
		lacking("the kind format with no kind", `"format":"kind"`, "", "kind", "kind"),
		lacking("the kind-change format with no kind", `"format":"kind-change","change":"k1"`, "", "kind-change", "kind"),
		lacking("the kind-change format with no change", `"format":"kind-change","kind":"bug"`, "", "kind-change", "change"),
		lacking("the kind-follows format with no kind", `"format":"kind-follows"`, follows, "kind-follows", "kind"),
		lacking("the kind-change-follows format with no kind", `"format":"kind-change-follows","change":"k1"`, follows, "kind-change-follows", "kind"),
		lacking("the kind-change-follows format with no change", `"format":"kind-change-follows","kind":"bug"`, follows, "kind-change-follows", "change"),
		lacking("the kind-follows format with no ask that follows", `"format":"kind-follows","kind":"bug"`, "", "kind-follows", "follows"),
		lacking("the kind-change-follows format with no ask that follows", `"format":"kind-change-follows","kind":"bug","change":"k1"`, "", "kind-change-follows", "follows"),
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, append([]log.Line{post}, c.prior...)...)
			before := s.ChangedSince(0)

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			want := &board.RefusalError{Kind: c.kind, Text: c.text}
			require.Equal(t, want, checked, "expected Check's refusal of %s", c.name)
			require.Equal(t, want, applied, "expected Apply's refusal of %s", c.name)
			require.Equal(t, before, s.ChangedSince(0), "expected the board unchanged, seq included")
		})
	}
}

// wrongShape is the refusal text for data of the action that is `[1]`, with the
// error in the words of the toolchain's JSON package.
func wrongShape(t *testing.T, action string) string {
	t.Helper()
	var keys map[string]json.RawMessage
	err := json.Unmarshal([]byte(`[1]`), &keys)
	require.Error(t, err, "expected a list not to decode into an object")
	return "data of " + action + " is not valid: " + err.Error()
}

// refusedLine is a line the board refuses after the prior ones.
type refusedLine struct {
	name  string
	prior []log.Line
	line  log.Line
	kind  board.Kind
	text  string
}

// askPosted is an asks.posted line of one card: fields are the members of its
// data that say its format and kind, extra more members of its ask.
func askPosted(seq int, card, fields, extra string) log.Line {
	return line(seq, "s1", board.ActionPosted, `{`+fields+`,"project":"/work/shop","source":"story-1","briefing":"b","asks":[`+
		`{"id":"`+card+`","question":"q","options":["8080","9090"],"recommendation":"r","why":"w","details":[]`+extra+`}]}`)
}

func reportFiled(seq int, id string) log.Line {
	return line(seq, "p1", "report.filed", `{"id":"`+id+`","text":"look","build":"abc123","attachments":["card.png"],`+
		`"model":{"page":"p1"},"messages":[{"type":"Started"}],"scroll":{"x":0,"y":120}}`)
}

func TestState_NextReportID_counts_the_reports_held_plus_one(t *testing.T) {
	empty := board.New()
	one := apply(t, reportFiled(1, "r1"))
	two := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"))

	require.Equal(t, []string{"r1", "r2", "r3"}, []string{empty.NextReportID(), one.NextReportID(), two.NextReportID()}, "expected ids r1, r2 and r3")
}

func TestState_Report_returns_the_data_of_the_line_that_filed_it(t *testing.T) {
	s := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"))

	got, ok := s.Report("r2")

	require.True(t, ok, "expected r2 to be held")
	var want, have any
	require.NoError(t, json.Unmarshal([]byte(reportFiled(2, "r2").Data), &want), "expected the line's data to be JSON")
	require.NoError(t, json.Unmarshal(got, &have), "expected report data to be JSON")
	require.Equal(t, want, have, "expected the data of r2's line")
}

func TestState_Report_of_an_id_not_filed_is_not_found(t *testing.T) {
	s := apply(t, reportFiled(1, "r1"))

	_, ok := s.Report("r9")

	require.False(t, ok, "expected r9 not to be held")
}

func TestState_Apply_of_a_report_leaves_the_board_as_it_was_except_for_seq(t *testing.T) {
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`), reportFiled(2, "r1"))

	requireView(t, sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "open", "")), s, "the card unchanged and seq at the report line")
}

func TestState_Check_and_Apply_refuse_a_report_that_cannot_be_held(t *testing.T) {
	cases := []struct {
		name string
		line log.Line
		kind board.Kind
	}{
		{"an id already held", reportFiled(2, "r1"), board.Conflict},
		{"an empty id", line(2, "p1", "report.filed", `{"id":"","text":"look"}`), board.Invalid},
		{"no id", line(2, "p1", "report.filed", `{"text":"look"}`), board.Invalid},
		{"data of the wrong shape", line(2, "p1", "report.filed", `[1]`), board.Invalid},
		{"a tarball page", line(2, "p1", "report.filed", `{"id":"r2","page":"tarball"}`), board.Invalid},
		{"an empty page", line(2, "p1", "report.filed", `{"id":"r2","page":""}`), board.Invalid},
		{"a null page", line(2, "p1", "report.filed", `{"id":"r2","page":null}`), board.Invalid},
		{"the page-commit format with no page commit", line(2, "p1", "report.filed", `{"id":"r2","page":"folder","format":"page-commit"}`), board.Invalid},
		{"the page-commit-change format with no page commit", line(2, "p1", "report.filed", `{"id":"r2","page":"folder","change":"p1:4","format":"page-commit-change"}`), board.Invalid},
		{"the page-commit-change format with no change", line(2, "p1", "report.filed", `{"id":"r2","page":"folder","pageCommit":"abc123","format":"page-commit-change"}`), board.Invalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, reportFiled(1, "r1"))

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			var gotChecked, gotApplied *board.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, c.kind, gotChecked.Kind, "expected Check's refusal kind")
			require.Equal(t, c.kind, gotApplied.Kind, "expected Apply's refusal kind")
			require.Equal(t, "r2", s.NextReportID(), "expected the refused line not to be held")
		})
	}
}

func TestState_Apply_of_a_status_line_leaves_the_board_as_it_was_except_for_seq(t *testing.T) {
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		line(2, "s-live", "status", `{"unit":"dk-9","project":"/p/docket","standing":"working","state":"running"}`))

	requireView(t, sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "open", "")), s, "the card unchanged and seq at the status line")
}

func TestState_Apply_of_a_file_opened_line_leaves_the_board_as_it_was_except_for_seq(t *testing.T) {
	opened := line(2, "p1", board.ActionFileOpened, `{"session":"s1","project":"/work/shop","path":"web/cart.go","status":200}`)
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`))

	checked := s.Check(opened)
	applied := s.Apply(opened)

	require.NoError(t, checked, "expected Check to accept the file.opened line")
	require.NoError(t, applied, "expected Apply to accept the file.opened line")
	requireView(t, sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "open", "")), s, "the card unchanged and seq at the file.opened line")
}

func TestState_Apply_still_refuses_an_unknown_action_beside_file_opened(t *testing.T) {
	s := board.New()
	unknown := line(1, "p1", "file.closed", `{"session":"s1","project":"/work/shop","path":"web/cart.go","status":200}`)

	checked := s.Check(unknown)
	applied := s.Apply(unknown)

	var gotChecked, gotApplied *board.RefusalError
	require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
	require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
	require.Equal(t, board.Invalid, gotApplied.Kind, "expected the unknown action to be Invalid")
}

func undone(seq int, card string) log.Line {
	return line(seq, "p1", board.ActionUndone, `{"card":"`+card+`"}`)
}

func prioritized(seq int) log.Line {
	return line(seq, "p1", "bead.prioritized", `{"id":"al-1","project":"/work/shop","priority":0,"change":"p1:5","format":"change"}`)
}

func TestState_Apply_an_undo_restores_the_status_and_answer_the_card_had_before_its_last_pick(t *testing.T) {
	two := posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`)
	cases := []struct {
		name  string
		lines []log.Line
		want  string
	}{
		{"undoing a pick on an open card reopens it", []log.Line{two, answered(2, "c1", "8080"), undone(3, "c1")},
			sessionJSON(3, cardJSON("c1", "story-1", "Q1", "open", ""), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"undoing a re-pick gives back the answer it replaced", []log.Line{two, answered(2, "c1", "8080"), answered(3, "c1", "9090"), undone(4, "c1")},
			sessionJSON(4, cardJSON("c1", "story-1", "Q1", "answered", "8080"), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"undoing twice walks back through the picks to open", []log.Line{two, answered(2, "c1", "8080"), answered(3, "c1", "9090"), undone(4, "c1"), undone(5, "c1")},
			sessionJSON(5, cardJSON("c1", "story-1", "Q1", "open", ""), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"undoing a park on an open card reopens it", []log.Line{two, later(2, "c1"), undone(3, "c1")},
			sessionJSON(3, cardJSON("c1", "story-1", "Q1", "open", ""), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"undoing a park on an answered card gives back its answer", []log.Line{two, answered(2, "c1", "8080"), later(3, "c1"), undone(4, "c1")},
			sessionJSON(4, cardJSON("c1", "story-1", "Q1", "answered", "8080"), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"undoing takes the latest pick across cards and leaves the earlier one", []log.Line{two, answered(2, "c1", "8080"), answered(3, "c2", "9090"), undone(4, "c2")},
			sessionJSON(4, cardJSON("c1", "story-1", "Q1", "answered", "8080"), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"a pick after a send can be undone and the sent card stays sent", []log.Line{two, answered(2, "c1", "8080"), sent(3, "s1", "b1"), answered(4, "c2", "9090"), undone(5, "c2")},
			sessionJSON(5, cardJSON("c1", "story-1", "Q1", "sent", "8080"), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"a bead's priority set after a pick leaves the pick to be undone", []log.Line{two, answered(2, "c1", "8080"), prioritized(3), undone(4, "c1")},
			sessionJSON(4, cardJSON("c1", "story-1", "Q1", "open", ""), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"an undo under another page id than the pick reopens the card", []log.Line{two,
			line(2, "picking-page", board.ActionAnswered, `{"card":"c1","answer":"8080"}`),
			line(3, "reloaded-page", board.ActionUndone, `{"card":"c1"}`),
		}, sessionJSON(3, cardJSON("c1", "story-1", "Q1", "open", ""), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"undoing a typed answer reopens the card", []log.Line{two, answered(2, "c1", "Ledger"), undone(3, "c1")},
			sessionJSON(3, cardJSON("c1", "story-1", "Q1", "open", ""), cardJSON("c2", "story-1", "Q2", "open", ""))},
		{"across two sources of one session the latest change is undone", []log.Line{
			posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
			posted(2, "s1", "story-2", `[`+ask("c2", "Q2")+`]`),
			answered(3, "c1", "8080"),
			answered(4, "c2", "9090"),
			undone(5, "c2"),
		}, sessionJSON(5, cardJSON("c1", "story-1", "Q1", "answered", "8080"), cardJSON("c2", "story-2", "Q2", "open", ""))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requireView(t, c.want, apply(t, c.lines...), c.name)
		})
	}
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
			before := s.ChangedSince(0)

			checked := s.Check(c.undo)
			applied := s.Apply(c.undo)

			var gotChecked, gotApplied *board.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, board.Conflict, gotChecked.Kind, "expected Check's refusal kind")
			require.Equal(t, board.Conflict, gotApplied.Kind, "expected Apply's refusal kind")
			require.Equal(t, c.text, gotChecked.Text, "expected Check's refusal text")
			require.Equal(t, c.text, gotApplied.Text, "expected Apply's refusal text")
			require.Equal(t, before, s.ChangedSince(0), "expected the board unchanged, seq included")
		})
	}
}

func TestState_Apply_a_refused_undo_leaves_the_last_pick_undoable(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		answered(2, "c1", "8080"),
		answered(3, "c2", "9090"),
	)
	require.Error(t, s.Apply(undone(4, "c1")), "expected undoing c1 to be refused while c2 is the last pick")

	require.NoError(t, s.Apply(undone(4, "c2")), "expected undoing c2 to apply after the refusal")

	requireView(t, sessionJSON(4, cardJSON("c1", "story-1", "Q1", "answered", "8080"), cardJSON("c2", "story-1", "Q2", "open", "")), s, "c2 undone and c1 still answered")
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
			line(3, "p2", board.ActionAnswered, `{"card":"c2","answer":"8080"}`)}, "c2", true},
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

func TestState_Apply_an_undo_after_a_restart_takes_back_the_last_pick_of_a_card_answered_twice(t *testing.T) {
	lines := []log.Line{
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		answered(2, "c1", "8080"),
		answered(3, "c1", "9090"),
	}
	s := begun(t, texts(t, apply(t, lines...)), lines)
	before, beforeOK := s.LastChange()

	require.NoError(t, s.Apply(undone(4, "c1")), "expected the undo to apply after the restart")

	left, leftOK := s.LastChange()
	require.Equal(t, []any{"c1", true}, []any{before, beforeOK}, "expected an undo after the restart to name c1")
	requireView(t, sessionJSON(4, cardJSON("c1", "story-1", "Which port?", "answered", "8080")), s, "c1 back to its first answer")
	require.Equal(t, []any{"c1", true}, []any{left, leftOK}, "expected the first pick of c1 still to be undone")
}

func TestState_Apply_a_send_drops_only_the_undo_entries_of_the_cards_it_sent(t *testing.T) {
	two := posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`)
	s := apply(t, two, answered(2, "c1", "8080"), later(3, "c2"), sent(4, "s1", "b1"))

	before, beforeOK := s.LastChange()

	require.NoError(t, s.Apply(undone(5, "c2")), "expected undoing the park of c2 to apply after the send")
	left, leftOK := s.LastChange()
	require.Equal(t, []any{"c2", true}, []any{before, beforeOK}, "expected an undo after the send to name c2")
	require.Equal(t, []any{"", false}, []any{left, leftOK}, "expected nothing left to undo")
	requireView(t, sessionJSON(5, cardJSON("c1", "story-1", "Q1", "sent", "8080"), cardJSON("c2", "story-1", "Q2", "open", "")), s, "c2 back to open and c1 still sent")

	view := s.ChangedSince(0)

	checked := s.Check(undone(6, "c1"))
	applied := s.Apply(undone(6, "c1"))

	wantRefusal := &board.RefusalError{Kind: board.Conflict, Text: "nothing to undo"}
	require.Equal(t, wantRefusal, checked, "expected Check's refusal of undoing the sent c1")
	require.Equal(t, wantRefusal, applied, "expected Apply's refusal of undoing the sent c1")
	require.Equal(t, view, s.ChangedSince(0), "expected the board unchanged by the refusal")
}

func TestState_Apply_a_send_leaves_the_undo_entries_of_other_sessions(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
		posted(2, "s2", "story-2", `[`+ask("c2", "Q2")+`]`),
		answered(3, "c1", "8080"),
		answered(4, "c2", "9090"),
		sent(5, "s1", "b1"),
	)

	before, beforeOK := s.LastChange()

	require.NoError(t, s.Apply(undone(6, "c2")), "expected undoing the pick of c2 in s2 to apply after s1 was sent")
	left, leftOK := s.LastChange()
	require.Equal(t, []any{"c2", true}, []any{before, beforeOK}, "expected an undo after the send to name c2")
	require.Equal(t, []any{"", false}, []any{left, leftOK}, "expected nothing left to undo")

	want := `{"seq":6,"sessions":[` +
		`{"session":"s1","project":"/work/shop","cards":[` + cardJSON("c1", "story-1", "Q1", "sent", "8080") + `]},` +
		`{"session":"s2","project":"/work/shop","cards":[` + cardJSON("c2", "story-2", "Q2", "open", "") + `]}]}`
	requireView(t, want, s, "c2 back to open in s2 and c1 still sent in s1")
	view := s.ChangedSince(0)

	checked := s.Check(undone(7, "c1"))
	applied := s.Apply(undone(7, "c1"))

	wantRefusal := &board.RefusalError{Kind: board.Conflict, Text: "nothing to undo"}
	require.Equal(t, wantRefusal, checked, "expected Check's refusal of undoing the sent c1")
	require.Equal(t, wantRefusal, applied, "expected Apply's refusal of undoing the sent c1")
	require.Equal(t, view, s.ChangedSince(0), "expected the board unchanged by the refusal")
}

func withdrawn(seq int, session, cards string) log.Line {
	return line(seq, session, board.ActionWithdrawn, `{"cards":`+cards+`}`)
}

func TestState_Apply_a_withdrawn_card_has_status_withdrawn_whatever_it_was_before(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
	cases := []struct {
		name  string
		lines []log.Line
		want  string
	}{
		{"an open card", []log.Line{post, withdrawn(2, "s1", `["c1"]`)},
			sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "withdrawn", ""))},
		{"a parked card", []log.Line{post, later(2, "c1"), withdrawn(3, "s1", `["c1"]`)},
			sessionJSON(3, cardJSON("c1", "story-1", "Which port?", "withdrawn", ""))},
		{"an answered card keeps its answer", []log.Line{post, answered(2, "c1", "8080"), withdrawn(3, "s1", `["c1"]`)},
			sessionJSON(3, cardJSON("c1", "story-1", "Which port?", "withdrawn", "8080"))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requireView(t, c.want, apply(t, c.lines...), c.name)
		})
	}
}

func TestState_Apply_a_withdrawal_names_several_cards_and_leaves_the_rest(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`,`+ask("c3", "Q3")+`]`),
		withdrawn(2, "s1", `["c3","c1"]`),
	)

	requireView(t, sessionJSON(2,
		cardJSON("c1", "story-1", "Q1", "withdrawn", ""),
		cardJSON("c2", "story-1", "Q2", "open", ""),
		cardJSON("c3", "story-1", "Q3", "withdrawn", ""),
	), s, "c1 and c3 withdrawn and c2 open")
}

func TestState_Apply_of_a_log_with_lines_before_and_after_withdrawal_replays_them_all(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		answered(2, "c1", "8080"),
		withdrawn(3, "s1", `["c2"]`),
	)

	requireView(t, sessionJSON(3,
		cardJSON("c1", "story-1", "Q1", "answered", "8080"),
		cardJSON("c2", "story-1", "Q2", "withdrawn", ""),
	), s, "c1 answered and c2 withdrawn")
}

func TestState_NextCardIDs_counts_a_withdrawn_card_so_its_id_is_not_reused(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
		withdrawn(2, "s1", `["c1"]`),
	)

	require.Equal(t, []string{"c2", "c3"}, s.NextCardIDs(2), "expected ids after the withdrawn c1")
}

func TestState_NextBatch_leaves_out_the_answer_of_a_withdrawn_card(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		answered(2, "c1", "8080"),
		answered(3, "c2", "db1"),
		withdrawn(4, "s1", `["c1"]`),
		sent(5, "s1", "b1"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after Send")
	require.Equal(t, board.Batch{ID: "b1", Text: "c2: db1\n"}, got, "expected only c2, nothing for the withdrawn c1")
}

func TestState_Apply_a_withdrawal_drops_the_undo_entries_of_the_cards_it_withdrew(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`]`),
		later(2, "c1"),
		withdrawn(3, "s1", `["c1"]`),
	)
	before := s.ChangedSince(0)

	checked := s.Check(undone(4, "c1"))
	applied := s.Apply(undone(4, "c1"))

	var gotChecked, gotApplied *board.RefusalError
	require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
	require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
	require.Equal(t, board.Conflict, gotApplied.Kind, "expected the refusal kind of undoing a withdrawn card's pick")
	require.Equal(t, "nothing to undo", gotChecked.Text, "expected Check's refusal text")
	require.Equal(t, "nothing to undo", gotApplied.Text, "expected Apply's refusal text")
	require.Equal(t, before, s.ChangedSince(0), "expected the board unchanged, seq included")
}

func TestState_Apply_a_withdrawal_drops_the_undo_entries_of_every_card_it_withdrew(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		later(2, "c1"),
		later(3, "c2"),
		withdrawn(4, "s1", `["c1","c2"]`),
	)
	before := s.ChangedSince(0)

	checked := s.Check(undone(5, "c2"))
	applied := s.Apply(undone(5, "c2"))

	var gotChecked, gotApplied *board.RefusalError
	require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
	require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
	require.Equal(t, board.Conflict, gotApplied.Kind, "expected the refusal kind of undoing a withdrawn card's pick")
	require.Equal(t, "nothing to undo", gotChecked.Text, "expected Check's refusal text")
	require.Equal(t, "nothing to undo", gotApplied.Text, "expected Apply's refusal text")
	require.Equal(t, before, s.ChangedSince(0), "expected both cards still withdrawn, seq included")
}

func TestState_Apply_a_withdrawal_leaves_the_undo_entries_of_the_cards_it_did_not_withdraw(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Q1")+`,`+ask("c2", "Q2")+`]`),
		answered(2, "c2", "9090"),
		later(3, "c1"),
		withdrawn(4, "s1", `["c1"]`),
	)

	require.NoError(t, s.Apply(undone(5, "c2")), "expected undoing the pick of c2 to apply after c1 was withdrawn")

	requireView(t, sessionJSON(5, cardJSON("c1", "story-1", "Q1", "withdrawn", ""), cardJSON("c2", "story-1", "Q2", "open", "")), s, "c2 back to open and c1 still withdrawn")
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
		kind board.Kind
		text string
	}{
		{"a card of another session", withdrawn(6, "s1", `["c4"]`), board.Conflict, "thread c4 was posted by another session"},
		{"a sent card", withdrawn(6, "s1", `["c1"]`), board.Conflict, "thread c1 was already answered: a"},
		{"a sent card of another session", withdrawn(6, "s2", `["c1"]`), board.Conflict, "thread c1 was posted by another session"},
		{"a sent card after one that could be withdrawn", withdrawn(6, "s1", `["c2","c1"]`), board.Conflict, "thread c1 was already answered: a"},
		{"a card already withdrawn", withdrawn(6, "s1", `["c3"]`), board.Conflict, "thread c3 was already withdrawn"},
		{"an unknown card", withdrawn(6, "s1", `["c9"]`), board.NotFound, "unknown thread c9"},
		{"a card named twice", withdrawn(6, "s1", `["c2","c2"]`), board.Invalid, "thread c2 is named twice"},
		{"no cards", withdrawn(6, "s1", `[]`), board.Invalid, "withdraw needs at least one thread"},
		{"one refused card among cards that could be withdrawn", withdrawn(6, "s1", `["c2","c4"]`), board.Conflict, "thread c4 was posted by another session"},
		{"the first refused card in the order named", withdrawn(6, "s1", `["c2","c9","c4"]`), board.NotFound, "unknown thread c9"},
		{"the first refused card in the order named, reversed", withdrawn(6, "s1", `["c4","c9"]`), board.Conflict, "thread c4 was posted by another session"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, prior...)
			before := s.ChangedSince(0)

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			var gotChecked, gotApplied *board.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, c.kind, gotChecked.Kind, "expected Check's refusal kind")
			require.Equal(t, c.kind, gotApplied.Kind, "expected Apply's refusal kind")
			require.Equal(t, c.text, gotChecked.Text, "expected Check's refusal text")
			require.Equal(t, c.text, gotApplied.Text, "expected Apply's refusal text")
			require.Equal(t, before, s.ChangedSince(0), "expected the board unchanged, seq included")
		})
	}
}

func TestState_Apply_refuses_to_withdraw_a_sent_card_with_its_answer_as_the_session_was_sent_it(t *testing.T) {
	long := strings.Repeat("x", 10000)
	cases := []struct {
		name   string
		answer string
		want   string
	}{
		{"typed words", "what is left?", "thread c1 was already answered: what is left?"},
		{"a typed letter is quoted", "b", `thread c1 was already answered: "b"`},
		{"later lines are indented", `wait\nc2: a`, "thread c1 was already answered: wait\n  c2: a"},
		{"a long answer is whole", long, "thread c1 was already answered: " + long},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t,
				posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
				answered(2, "c1", c.answer),
				sent(3, "s1", "b1"),
				claimed(4, "s1", "b1"),
			)

			err := s.Apply(withdrawn(5, "s1", `["c1"]`))

			var got *board.RefusalError
			require.ErrorAs(t, err, &got, "expected Apply to refuse with a RefusalError")
			require.Equal(t, &board.RefusalError{Kind: board.Conflict, Text: c.want}, got, "expected the refusal of withdrawing the sent c1")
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

	var got *board.RefusalError
	require.ErrorAs(t, err, &got, "expected Apply to refuse with a RefusalError")
	require.Equal(t, &board.RefusalError{Kind: board.Conflict, Text: "thread c2 was already answered: a"}, got, "expected the refusal to give the answer of c2 alone")
}

func TestWithdrawn_encodes_its_cards_as_the_data_of_a_cards_withdrawn_line(t *testing.T) {
	want := map[string]any{"cards": []any{"c1", "c2"}}

	raw, err := json.Marshal(board.Withdrawn{Cards: []string{"c1", "c2"}})
	require.NoError(t, err, "expected the Withdrawn data to encode")
	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got), "expected the data of the line to decode")

	require.Equal(t, want, got, "expected the data of the line")
	require.Equal(t, "cards.withdrawn", board.ActionWithdrawn, "expected the action of the line")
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
			before := s.ChangedSince(0)

			checked := s.Check(c.next)
			applied := s.Apply(c.next)

			var gotChecked, gotApplied *board.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, board.Conflict, gotApplied.Kind, "expected the refusal kind")
			require.Equal(t, "thread c1 was withdrawn", gotChecked.Text, "expected Check's refusal text")
			require.Equal(t, "thread c1 was withdrawn", gotApplied.Text, "expected Apply's refusal text")
			require.Equal(t, before, s.ChangedSince(0), "expected the board unchanged, seq included")
		})
	}
}

func TestState_NextBatch_sends_a_pick_as_its_letter_and_a_typed_answer_as_typed_quoting_a_lone_letter(t *testing.T) {
	cases := []struct {
		name   string
		answer string
		want   string
	}{
		{"the first option", "8080", "c1: a\n"},
		{"the second option", "9090", "c1: b\n"},
		{"the third option", "7070", "c1: c\n"},
		{"a typed answer holding an option's words", "8080 unless the proxy holds it", "c1: 8080 unless the proxy holds it\n"},
		{"a typed answer that is no option", "6060", "c1: 6060\n"},
		{"a typed answer that is an option's words", "9090", "c1: b\n"},
		{"a typed first letter", "a", "c1: \"a\"\n"},
		{"a typed second letter", "b", "c1: \"b\"\n"},
		{"a typed last letter", "c", "c1: \"c\"\n"},
		{"a typed letter past the last option", "d", "c1: d\n"},
	}
	ports := `{"id":"c1","question":"Which port?","options":["8080","9090","7070"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.","details":[]}`
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t,
				posted(1, "s1", "story-1", `[`+ports+`]`),
				answered(2, "c1", c.answer),
				sent(3, "s1", "b1"),
			)

			got, ok := s.NextBatch("s1")

			require.True(t, ok, "expected a batch for s1 after Send")
			require.Equal(t, board.Batch{ID: "b1", Text: c.want}, got, "expected a pick as its letter, a typed answer unchanged unless it is one of the letters")
		})
	}
}

func TestState_NextBatch_letters_a_pick_in_its_own_cards_options(t *testing.T) {
	hosts := `{"id":"c2","question":"Which host?","options":["db1","db2","db3"],` +
		`"recommendation":"db1","why":"It is near.","details":[]}`
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`,`+hosts+`]`),
		answered(2, "c1", "9090"),
		answered(3, "c2", "db3"),
		sent(4, "s1", "b1"),
	)

	got, ok := s.NextBatch("s1")

	require.True(t, ok, "expected a batch for s1 after Send")
	require.Equal(t, board.Batch{ID: "b1", Text: "c1: b\nc2: c\n"}, got, "expected each pick lettered among its own card's options")
}

func TestState_ChangedSince_gives_the_briefing_the_why_and_each_detail_body_a_tree_of_their_markdown(t *testing.T) {
	post := line(1, "s1", "asks.posted", `{"project":"/work/shop","source":"story-1","briefing":"one\ntwo","asks":[`+
		`{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"# Plan",`+
		`"details":[{"title":"Today","body":"a\nb"},{"title":"Later","body":"# Next"}]}]}`)
	want := `{"seq":1,"sessions":[{"session":"s1","project":"/work/shop","cards":[` +
		`{"id":"c1","source":"story-1","briefing":"one\ntwo","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"},{"kind":"break"},{"kind":"text","text":"two"}]}],` +
		`"kind":"","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080",` +
		`"why":"# Plan","whyDoc":[{"kind":"heading","level":1,"inlines":[{"kind":"text","text":"Plan"}]}],"details":[` +
		`{"title":"Today","body":"a\nb","bodyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"a"},{"kind":"break"},{"kind":"text","text":"b"}]}]},` +
		`{"title":"Later","body":"# Next","bodyDoc":[{"kind":"heading","level":1,"inlines":[{"kind":"text","text":"Next"}]}]}],` +
		`"status":"open","answer":""}]}]}`

	requireView(t, want, apply(t, post), "each longer text to come with the tree of its markdown, beside the text")
}

func TestState_ChangedSince_renders_the_briefing_of_a_call_once_for_all_its_cards(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "One?")+`,`+ask("c2", "Two?")+`,`+ask("c3", "Three?")+`]`)

	cards := apply(t, post).ChangedSince(0).Sessions[0].Cards

	require.Len(t, cards, 3, "expected three cards from the one call")
	require.Same(t, &cards[0].BriefingDoc[0], &cards[1].BriefingDoc[0], "expected the cards of one call to share the one briefing tree rendered for the call")
	require.Same(t, &cards[0].BriefingDoc[0], &cards[2].BriefingDoc[0], "expected the cards of one call to share the one briefing tree rendered for the call")
}

// postedLine is an asks.posted line of one briefing and two asks, each with a
// why and one detail body, all five texts distinct by tag.
func postedLine(t *testing.T, seq int, tag string) log.Line {
	t.Helper()
	data, err := json.Marshal(board.Posted{
		Project:  "docket",
		Source:   "epic",
		Briefing: "briefing " + tag,
		Asks: []board.Ask{
			{ID: "c" + tag + "1", Question: "q1", Options: []string{"a", "b"}, Why: "why one " + tag,
				Details: []board.Detail{{Title: "t", Body: "body one " + tag}}},
			{ID: "c" + tag + "2", Question: "q2", Options: []string{"a", "b"}, Why: "why two " + tag,
				Details: []board.Detail{{Title: "t", Body: "body two " + tag}}},
		},
	})
	require.NoError(t, err, "expected the posted data of line %s to encode", tag)
	return log.Line{Seq: seq, Session: "s1", Action: board.ActionPosted, Data: data}
}

// wantTrees asserts that the two cards of the line tagged tag show the trees
// of that tag's texts.
func wantTrees(t *testing.T, s *board.State, tag string) {
	t.Helper()
	cards := s.ChangedSince(0).Sessions[0].Cards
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
	s := board.New()
	l := postedLine(t, 1, "x")

	require.NoError(t, s.Check(l), "expected the first Check to accept the line")
	require.NoError(t, s.Check(l), "expected the second Check to accept the line")
	require.NoError(t, s.Apply(l), "expected the line to apply")

	wantTrees(t, s, "x")
}

func TestState_Apply_shows_its_own_trees_after_a_check_of_another_line(t *testing.T) {
	s := board.New()

	require.NoError(t, s.Check(postedLine(t, 1, "x")), "expected Check to accept the other line")
	require.NoError(t, s.Apply(postedLine(t, 1, "y")), "expected the line to apply")

	wantTrees(t, s, "y")
}

// heavyText takes far more allocations to render than its line takes to read,
// so the allocations of a call tell how often it was rendered. It is within the
// source limit and the cell budget.
var heavyText = strings.Repeat("*a* `b` ", 500)

// heavyLine is an asks.posted line of one ask whose briefing, why and detail
// body are all heavyText.
func heavyLine() log.Line {
	return line(1, "s1", board.ActionPosted, `{"project":"docket","source":"epic","briefing":"`+heavyText+`","asks":[`+
		`{"id":"c1","question":"q","options":["a","b"],"why":"`+heavyText+`","details":[{"title":"t","body":"`+heavyText+`"}]}]}`)
}

func TestState_Apply_after_a_check_of_the_line_renders_each_text_once(t *testing.T) {
	posted := heavyLine()

	alone := testing.AllocsPerRun(10, func() {
		assert.NoError(t, board.New().Apply(posted), "expected Apply to accept the line")
	})
	afterCheck := testing.AllocsPerRun(10, func() {
		s := board.New()
		assert.NoError(t, s.Check(posted), "expected Check to accept the line")
		assert.NoError(t, s.Apply(posted), "expected Apply to accept the checked line")
	})

	require.Less(t, afterCheck, alone*1.15, "expected Check then Apply to render each text once, as Apply alone does")
}

func TestState_Apply_renders_once_after_a_refused_check(t *testing.T) {
	s := board.New()
	refused := line(1, "s1", board.ActionPosted, `{"briefing":"`+heavyText+`","asks":5}`)
	posted := heavyLine()

	require.Error(t, s.Check(refused), "expected Check to refuse data whose asks is a number")
	require.NoError(t, s.Apply(postedLine(t, 1, "y")), "expected the next line to apply")

	wantTrees(t, s, "y")

	checked := testing.AllocsPerRun(10, func() {
		assert.NoError(t, board.New().Check(posted), "expected Check to accept the line")
	})
	refusedCheck := testing.AllocsPerRun(10, func() {
		assert.Error(t, board.New().Check(refused), "expected Check to refuse the line")
	})
	alone := testing.AllocsPerRun(10, func() {
		assert.NoError(t, board.New().Apply(posted), "expected Apply to accept the line")
	})
	var refusedErr error
	afterRefusal := testing.AllocsPerRun(10, func() {
		s := board.New()
		refusedErr = s.Check(refused)
		assert.NoError(t, s.Apply(posted), "expected Apply to accept the next line")
	})

	require.Error(t, refusedErr, "expected Check to refuse the line before Apply")
	require.Less(t, refusedCheck, checked/10, "expected the refused Check to render nothing")
	require.Less(t, afterRefusal, alone*1.15, "expected the Apply after a refused Check to render each text once and nothing else")
}

func TestState_ChangedSince_ignores_a_tree_the_posted_line_carries_and_serves_the_one_computed_from_the_text(t *testing.T) {
	fake := `[{"kind":"code","text":"forged"}]`
	post := line(1, "s1", "asks.posted", `{"project":"/work/shop","source":"story-1","briefing":"`+briefing+`","briefingDoc":`+fake+`,"asks":[`+
		`{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080",`+
		`"why":"It is free on every machine.","whyDoc":`+fake+`,`+
		`"details":[{"title":"Today","body":"We log everything at info.","bodyDoc":`+fake+`}]}]}`)

	requireView(t, sessionJSON(1, cardJSON("c1", "story-1", "Which port?", "open", "")), apply(t, post), "the trees computed from the texts, not the ones posted")
}

func TestState_Apply_of_a_bead_prioritized_line_leaves_the_board_as_it_was_and_remembers_its_change(t *testing.T) {
	l := prioritized(2)
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`))

	checked := s.Check(l)
	applied := s.Apply(l)
	marked, ok := s.Marked("p1:5")

	require.NoError(t, checked, "expected Check to accept the bead.prioritized line")
	require.NoError(t, applied, "expected Apply to accept the bead.prioritized line")
	requireView(t, sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "open", "")), s, "expected the card unchanged and seq at the bead.prioritized line")
	require.True(t, ok, "expected the line's change id to be remembered")
	l.Data = []byte(`{"id":"al-1"}`)
	require.Equal(t, l, marked, "expected the line, with what a resend is answered with, remembered for the change id")
}
