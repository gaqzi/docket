package board_test

import (
	"encoding/json"
	"reflect"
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

func posted(seq int, session, source, asks string) log.Line {
	return line(seq, session, "asks.posted", `{"project":"/work/shop","source":"`+source+`","asks":`+asks+`}`)
}

func answered(seq int, card, answer string) log.Line {
	return line(seq, "p1", "card.answered", `{"card":"`+card+`","answer":"`+answer+`"}`)
}

func sent(seq int, session, batch string) log.Line {
	return line(seq, "p1", "session.sent", `{"session":"`+session+`","batch":"`+batch+`"}`)
}

func claimed(seq int, session, batch string) log.Line {
	return line(seq, session, "batch.claimed", `{"batch":"`+batch+`"}`)
}

func ask(id, question string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"]}`
}

func TestState_View_follows_a_card_from_open_to_answered_to_sent(t *testing.T) {
	post := posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`)
	card := func(status, answer string) board.View {
		return board.View{Seq: 0, Sessions: []board.SessionView{{
			Session: "s1", Project: "/work/shop",
			Cards: []board.Card{{ID: "c1", Source: "story-1", Question: "Which port?", Options: []string{"8080", "9090"}, Status: status, Answer: answer}},
		}}}
	}
	open := card("open", "")
	open.Seq = 1
	answeredView := card("answered", "8080")
	answeredView.Seq = 2
	sentView := card("sent", "8080")
	sentView.Seq = 3

	requireEqual(t, open, apply(t, post).View(), "a posted card is open with an empty answer")
	requireEqual(t, answeredView, apply(t, post, answered(2, "c1", "8080")).View(), "an answered card shows its answer")
	requireEqual(t, sentView, apply(t, post, answered(2, "c1", "8080"), sent(3, "s1", "b1")).View(), "a sent card is sent")
}

func TestState_View_of_an_empty_state_is_seq_0_with_no_sessions(t *testing.T) {
	requireEqual(t, board.View{}, board.New().View(), "an empty view")
}

func TestState_NextBatch_groups_answers_by_source_and_orders_by_card_id(t *testing.T) {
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
	want := board.Batch{
		ID: "b1",
		Text: "My answers to your asks, by card id:\n\n" +
			"From story-2:\n- c1 (Which db?): pg\n\n" +
			"From story-1:\n- c2 (Which port?): 8080\n- c3 (Which host?): local\n",
	}
	requireEqual(t, want, got, "one From group per source in order of first card id, lines by id")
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
	cases := []struct {
		name string
		line log.Line
	}{
		{"unknown action", line(2, "s1", "card.exploded", `{}`)},
		{"data of the wrong shape", line(2, "s1", "card.answered", `[1]`)},
		{"answer for an unknown card", answered(2, "c9", "8080")},
		{"batch for an unknown session", sent(2, "s9", "b1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, post)

			err := s.Apply(c.line)

			if err == nil || strings.TrimSpace(err.Error()) == "" {
				t.Fatalf("expected Apply to refuse %s", c.name)
			}
		})
	}
}
