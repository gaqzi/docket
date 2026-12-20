package board_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"docket/internal/board"
	"docket/internal/log"
)

func requireEqual(t *testing.T, want, got any, msg string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected %s\nwant %+v\ngot  %+v", msg, want, got)
	}
}

func line(seq int, session, action, data string) log.Line {
	return log.Line{Seq: seq, Session: session, Action: action, Data: json.RawMessage(data)}
}

func apply(t *testing.T, lines ...log.Line) *board.State {
	t.Helper()
	s := board.New()
	for _, l := range lines {
		if err := s.Apply(l); err != nil {
			t.Fatalf("expected line %d to apply: %v", l.Seq, err)
		}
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

func ask(id, question string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Today","body":"We log everything at info."}]}`
}

// cardJSON is a card as GET /api/board shows it, with the default ask's fields.
func cardJSON(id, source, question, status, answer string) string {
	return `{"id":"` + id + `","source":"` + source + `","briefing":"` + briefing + `","question":"` + question + `",` +
		`"options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Today","body":"We log everything at info."}],"status":"` + status + `","answer":"` + answer + `"}`
}

func sessionJSON(seq int, cards ...string) string {
	return `{"seq":` + strconv.Itoa(seq) + `,"sessions":[{"session":"s1","project":"/work/shop","cards":[` + strings.Join(cards, ",") + `]}]}`
}

// requireView compares the view, as it is encoded for the page, with the JSON wanted.
func requireView(t *testing.T, want string, s *board.State, msg string) {
	t.Helper()
	var w, g any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("expected the wanted view to be JSON: %v", err)
	}
	raw, err := json.Marshal(s.View())
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, w, g, msg)
}

func TestState_View_shows_a_card_in_full_and_follows_its_status(t *testing.T) {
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
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			requireView(t, c.want, apply(t, c.lines...), c.name)
		})
	}
}

func TestState_View_reads_the_blocks_of_a_log_line_written_before_the_rename_as_briefing(t *testing.T) {
	legacy := line(1, "s1", "asks.posted", `{"project":"/work/shop","source":"story-1","blocks":"`+briefing+`","asks":[`+ask("c1", "Which port?")+`]}`)

	requireView(t, sessionJSON(1, cardJSON("c1", "story-1", "Which port?", "open", "")), apply(t, legacy), "a card posted with blocks shows it as briefing")
}

func TestState_View_of_an_empty_state_is_seq_0_with_no_sessions(t *testing.T) {
	requireEqual(t, board.View{}, board.New().View(), "an empty view")
}

func TestState_View_send_takes_the_answered_cards_and_leaves_the_rest(t *testing.T) {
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

	if !ok {
		t.Fatal("expected a batch for s1 after Send")
	}
	want := board.Batch{
		ID:   "b1",
		Text: "c1: 8080\nc3: no, drop it\n",
	}
	requireEqual(t, want, got, "one id: answer line per answered card, none for the later or open cards")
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

			if !ok {
				t.Fatal("expected a batch for s1 after Send")
			}
			requireEqual(t, board.Batch{ID: "b1", Text: tt.want}, got, "only the first line of the answer opening a line with the card id")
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

	if !ok {
		t.Fatal("expected a batch for s1 after Send")
	}
	want := board.Batch{ID: "b1", Text: "c1: 9090\n"}
	requireEqual(t, want, got, "b1 holding the second answer of c1 only")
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

	if !ok {
		t.Fatal("expected a batch for s1 after Send")
	}
	want := board.Batch{ID: "b1", Text: "c1: pg\nc2: 8080\nc3: local\n"}
	requireEqual(t, want, got, "answer lines in the order the asks arrived, whatever the order answered")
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

	if !ok {
		t.Fatal("expected a batch for s1 after Send")
	}
	want := board.Batch{ID: "b1", Text: "c4: 8080\n"}
	requireEqual(t, want, got, "only the answered card c4, nothing for the open c1, c2 or the later c3")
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

	if !ok {
		t.Fatal("expected a batch for s1 after the second Send")
	}
	want := board.Batch{ID: "b2", Text: "c2: 9090\n"}
	requireEqual(t, want, got, "b2 holding only c2")
}

func TestState_NextBatch_is_per_session_and_a_claimed_batch_is_gone(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		posted(2, "s2", "story-9", `[`+ask("c2", "Which host?")+`]`),
		answered(3, "c1", "8080"),
		answered(4, "c2", "local"),
		sent(5, "s1", "b1"),
		sent(6, "s2", "b2"),
		claimed(7, "s2", "b2"),
	)

	_, s2ok := s.NextBatch("s2")
	s1, s1ok := s.NextBatch("s1")

	if s2ok {
		t.Fatal("expected no batch for s2 once b2 is claimed")
	}
	if !s1ok || s1.ID != "b1" {
		t.Fatalf("expected s1 still to hold b1, got %+v ok=%v", s1, s1ok)
	}
}

func TestState_Apply_refuses_a_line_that_does_not_fit_the_state(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
	sentCard := []log.Line{answered(2, "c1", "8080"), sent(3, "s1", "b1")}
	cases := []struct {
		name  string
		prior []log.Line
		line  log.Line
	}{
		{"unknown action", nil, line(4, "s1", "card.exploded", `{}`)},
		{"data of the wrong shape", nil, line(4, "s1", "card.answered", `[1]`)},
		{"answer for an unknown card", nil, answered(4, "c9", "8080")},
		{"later for an unknown card", nil, later(4, "c9")},
		{"later with data of the wrong shape", nil, line(4, "s1", "card.later", `[1]`)},
		{"later for a card already sent", sentCard, later(4, "c1")},
		{"answer for a card already sent", sentCard, answered(4, "c1", "9090")},
		{"batch for an unknown session", nil, sent(4, "s9", "b1")},
		{"a second send with nothing answered", sentCard, sent(4, "s1", "b2")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, append([]log.Line{post}, c.prior...)...)

			err := s.Apply(c.line)

			if err == nil || strings.TrimSpace(err.Error()) == "" {
				t.Fatalf("expected Apply to refuse %s", c.name)
			}
		})
	}
}

func reportFiled(seq int, id string) log.Line {
	return line(seq, "p1", "report.filed", `{"id":"`+id+`","text":"look","build":"abc123","attachments":["card.png"],`+
		`"model":{"page":"p1"},"messages":[{"type":"Started"}],"scroll":{"x":0,"y":120}}`)
}

func TestState_NextReportID_counts_the_reports_held_plus_one(t *testing.T) {
	empty := board.New()
	one := apply(t, reportFiled(1, "r1"))
	two := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"))

	requireEqual(t, []string{"r1", "r2", "r3"}, []string{empty.NextReportID(), one.NextReportID(), two.NextReportID()}, "ids r1, r2 and r3")
}

func TestState_Report_returns_the_data_of_the_line_that_filed_it(t *testing.T) {
	s := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"))

	got, ok := s.Report("r2")

	requireEqual(t, true, ok, "r2 to be held")
	var want, have any
	if err := json.Unmarshal([]byte(reportFiled(2, "r2").Data), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &have); err != nil {
		t.Fatalf("expected report data to be JSON: %v", err)
	}
	requireEqual(t, want, have, "the data of r2's line")
}

func TestState_Report_of_an_id_not_filed_is_not_found(t *testing.T) {
	s := apply(t, reportFiled(1, "r1"))

	_, ok := s.Report("r9")

	requireEqual(t, false, ok, "r9 not to be held")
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
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, reportFiled(1, "r1"))

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			var gotChecked, gotApplied *board.Refusal
			if !errors.As(checked, &gotChecked) || !errors.As(applied, &gotApplied) {
				t.Fatalf("expected Check and Apply to refuse with a Refusal, got %v and %v", checked, applied)
			}
			requireEqual(t, c.kind, gotChecked.Kind, "Check's refusal kind")
			requireEqual(t, c.kind, gotApplied.Kind, "Apply's refusal kind")
			requireEqual(t, "r2", s.NextReportID(), "the refused line not to be held")
		})
	}
}

func TestState_Apply_of_a_status_line_leaves_the_board_as_it_was_except_for_seq(t *testing.T) {
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		line(2, "s-live", "status", `{"unit":"dk-9","project":"/p/docket","standing":"working","state":"running"}`))

	requireView(t, sessionJSON(2, cardJSON("c1", "story-1", "Which port?", "open", "")), s, "the card unchanged and seq at the status line")
}
