package board_test

import (
	"encoding/json"
	"slices"
	"testing"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"

	"github.com/stretchr/testify/require"
)

func stateLine(seq int, session, data string) log.Line {
	return line(seq, session, logline.ActionSessionState, data)
}

func TestState_SessionState(t *testing.T) {
	waiting := stateLine(1, "s1", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"I'll run the migration now.","project":"/work/shop"}`)
	again := waiting
	again.Seq = 3
	held := logline.SessionState{Status: "waiting", WaitingFor: "permission prompt", LastMessage: "I'll run the migration now.", Project: "/work/shop"}
	cases := []struct {
		name   string
		lines  []log.Line
		id     string
		want   logline.SessionState
		wantOK bool
		// wantOff says that docket was turned off since the state.
		wantOff bool
	}{
		{"holds every field of the session's line", []log.Line{waiting}, "s1", held, true, false},
		{"is replaced whole, message and all, by a later line with no mark", []log.Line{waiting, stateLine(2, "s1", `{"status":"busy","project":"/work/shop"}`)}, "s1",
			logline.SessionState{Status: "busy", Project: "/work/shop"}, true, false},
		{"keeps its message through later lines marked sameMessage", []log.Line{waiting,
			stateLine(2, "s1", `{"status":"busy","sameMessage":true,"project":"/work/shop"}`),
			stateLine(3, "s1", `{"status":"idle","sameMessage":true,"project":"/work/shop"}`)}, "s1",
			logline.SessionState{Status: "idle", LastMessage: "I'll run the migration now.", Project: "/work/shop"}, true, false},
		{"is not found for a session with no line of its own", []log.Line{waiting}, "s2",
			logline.SessionState{}, false, false},
		{"is kept, marked off, once docket is turned off in the session", []log.Line{waiting, turnedOff(2, "s1")}, "s1", held, true, true},
		{"is not marked off once said again after docket was turned off", []log.Line{waiting, turnedOff(2, "s1"), again}, "s1", held, true, false},
		{"is not marked off by docket turned off in another session", []log.Line{waiting, turnedOff(2, "s2")}, "s1", held, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, back := apply(t, c.lines...), restarted(t, c.lines...)

			got, ok := s.SessionState(c.id)
			kept, keptOK := back.SessionState(c.id)

			require.Equal(t, c.want, got, "expected the state of "+c.id)
			require.Equal(t, c.wantOK, ok, "expected whether a state of "+c.id+" is held")
			require.Equal(t, c.wantOff, s.StateOff(c.id), "expected whether docket was turned off since")
			require.Equal(t, c.want, kept, "expected the state of "+c.id+" after a restart")
			require.Equal(t, c.wantOK, keptOK, "expected whether a state of "+c.id+" is held after a restart")
			require.Equal(t, c.wantOff, back.StateOff(c.id), "expected whether docket was turned off since, after a restart")
		})
	}
}

func requireRefusalsNaming(t *testing.T, session string, checked, applied error) {
	t.Helper()
	var gotChecked, gotApplied *log.RefusalError
	require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
	require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
	require.Contains(t, gotChecked.Text, session, "expected the refusal of Check to name the session")
	require.Contains(t, gotApplied.Text, session, "expected the refusal of Apply to name the session")
}

func TestState_Check_and_Apply_refuse_a_sameMessage_line_of_a_session_that_holds_no_message(t *testing.T) {
	cases := []struct {
		name  string
		lines []log.Line
	}{
		{"the session has no previous line", nil},
		{"the session's previous line left no message", []log.Line{stateLine(1, "s1", `{"status":"busy","project":"/work/shop"}`)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)
			before, heldBefore := s.SessionState("s1")
			marked := stateLine(2, "s1", `{"status":"waiting","waitingFor":"permission prompt","sameMessage":true,"project":"/work/shop"}`)

			checked := s.Check(marked)
			applied := s.Apply(marked)

			requireRefusalsNaming(t, "s1", checked, applied)
			after, heldAfter := s.SessionState("s1")
			require.Equal(t, before, after, "expected the state of s1 unchanged")
			require.Equal(t, heldBefore, heldAfter, "expected whether a state of s1 is held unchanged")
		})
	}
}

func TestState_Apply_of_a_state_line_of_a_session_that_never_asked_creates_no_session_on_the_board(t *testing.T) {
	s := apply(t, stateLine(1, "s1", `{"status":"waiting","waitingFor":"permission prompt","project":"/work/shop"}`))

	got := s.Shown()

	require.Equal(t, board.View{Seq: 1, Sessions: []board.SessionView{}}, got, "expected a board with no session")
	require.False(t, s.Knows("s1"), "expected s1 to stay unknown, having asked nothing")
}

func TestState_Check_and_Apply_refuse_a_state_line_with_no_status(t *testing.T) {
	s := apply(t)
	l := stateLine(1, "s1", `{"project":"/work/shop"}`)

	checked := s.Check(l)
	applied := s.Apply(l)

	want := &log.RefusalError{Kind: log.Invalid, Text: `status "" is not busy, idle or waiting`}
	require.Equal(t, want, checked, "expected Check to refuse the line")
	require.Equal(t, want, applied, "expected Apply to refuse the line")
	_, held := s.SessionState("s1")
	require.False(t, held, "expected no state of s1 held")
}

func TestState_Shown_flags_a_stack_as_its_sessions_last_state_says(t *testing.T) {
	ask, prompted := asked(0, "s1", "c1"), said(0, "s1", waitingState)
	inputNeeded := said(0, "s1", `{"status":"waiting","waitingFor":"input needed","project":"/work/shop"}`)
	cases := []struct {
		name  string
		lines []log.Line
		want  *board.Waiting
		ended bool
	}{
		{"busy", []log.Line{ask, prompted, said(0, "s1", busyState)}, nil, false},
		{"idle", []log.Line{ask, prompted, said(0, "s1", idleState)}, nil, false},
		{"waiting for something else", []log.Line{ask, prompted, inputNeeded}, &board.Waiting{WaitingFor: "input needed"}, false},
		{"waiting, said after its end", []log.Line{ask, ended(0, "s1"), prompted}, promptedFlag(), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(slices.Clone(c.lines)...)...)

			got := stacks(s.Shown())

			require.Equal(t, []stack{{session: "s1", waiting: c.want, cards: []string{"c1:open"}}}, got, "expected the flag of s1")
			require.Equal(t, c.ended, idleMarksOf(t, s, "s1").ended, "expected whether s1 is ended")
		})
	}
}

func TestState_ChangedSince_carries_the_waiting_flag_of_each_session_changed_after_the_seq(t *testing.T) {
	waits := []log.Line{said(0, "s1", waitingState)}
	cases := []struct {
		name string
		// before follows the asks of s1 and s2, and act follows the seq asked from.
		before []log.Line
		act    log.Line
		want   []stack
	}{
		{"a session starting to wait", nil, said(0, "s1", waitingState),
			[]stack{{session: "s1", waiting: promptedFlag(), cards: []string{}}}},
		{"a session no longer waiting", waits, said(0, "s1", busyState),
			[]stack{{session: "s1", cards: []string{}}}},
		{"a card of a waiting session", waits, answered(0, "c1", "8080"),
			[]stack{{session: "s1", waiting: promptedFlag(), cards: []string{"c1:answered"}}}},
		{"nothing of the waiting session", waits, answered(0, "c2", "8080"),
			[]stack{{session: "s2", cards: []string{"c2:answered"}}}},
		{"a state of a session with no stack", nil, said(0, "s3", waitingState), []stack{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(append([]log.Line{asked(0, "s1", "c1"), asked(0, "s2", "c2")}, c.before...)...)...)
			since := s.Seq()
			applyNext(t, s, c.act)

			got := stacks(s.ChangedSince(since))

			require.Equal(t, c.want, got, "expected the sessions changed since the seq")
		})
	}
}

// requireWaiting compares the flag of the only stack, as it is encoded for the
// page, with the JSON wanted.
func requireWaiting(t *testing.T, want string, s *board.State) {
	t.Helper()
	got := s.Shown().Sessions
	require.Len(t, got, 1, "expected the stack of one session")
	raw, err := json.Marshal(got[0].Waiting)
	require.NoError(t, err, "expected the flag to encode")
	require.JSONEq(t, want, string(raw), "expected the flag of the last state with the message of the first")
}

func TestState_Shown_keeps_the_whole_message_through_states_marked_sameMessage(t *testing.T) {
	lines := numbered(asked(0, "s1", "c1"),
		said(0, "s1", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"I'll run the migration now.","project":"/work/shop"}`),
		said(0, "s1", `{"status":"busy","waitingFor":"permission prompt","sameMessage":true,"project":"/work/shop"}`),
		said(0, "s1", `{"status":"waiting","waitingFor":"input needed","sameMessage":true,"project":"/work/shop"}`))

	live, back := apply(t, lines...), restarted(t, lines...)

	want := `{"waitingFor":"input needed","message":"I'll run the migration now.","messageDoc":` + para("I'll run the migration now.") + `}`
	requireWaiting(t, want, live)
	requireWaiting(t, want, back)
}

func TestState_Removable_is_false_once_the_end_has_forgotten_the_only_state_of_a_session(t *testing.T) {
	lines := numbered(asked(0, "s1", "c1"), said(0, "s9", waitingState), ended(0, "s9"))
	s := apply(t, lines[:2]...)
	was := s.Removable("s9")

	applyNext(t, s, lines[2])
	back := restarted(t, lines...)

	require.True(t, was, "expected s9 removable while its state is held")
	require.Equal(t, []bool{false, false}, []bool{s.Removable("s9"), back.Removable("s9")},
		"expected nothing of s9 to remove, also after a restart")
}
