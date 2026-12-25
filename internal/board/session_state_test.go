package board_test

import (
	"testing"

	"docket/internal/board"
	"docket/internal/log"

	"github.com/stretchr/testify/require"
)

func stateLine(seq int, session, data string) log.Line {
	return line(seq, session, board.ActionSessionState, data)
}

func TestState_SessionState(t *testing.T) {
	waiting := stateLine(1, "s1", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"I'll run the migration now.","project":"/work/shop"}`)
	cases := []struct {
		name   string
		lines  []log.Line
		id     string
		want   board.SessionState
		wantOK bool
	}{
		{"holds every field of the session's line", []log.Line{waiting}, "s1",
			board.SessionState{Status: "waiting", WaitingFor: "permission prompt", LastMessage: "I'll run the migration now.", Project: "/work/shop"}, true},
		{"is replaced whole, message and all, by a later line with no mark", []log.Line{waiting, stateLine(2, "s1", `{"status":"busy","project":"/work/shop"}`)}, "s1",
			board.SessionState{Status: "busy", Project: "/work/shop"}, true},
		{"keeps its message through later lines marked sameMessage", []log.Line{waiting,
			stateLine(2, "s1", `{"status":"busy","sameMessage":true,"project":"/work/shop"}`),
			stateLine(3, "s1", `{"status":"idle","sameMessage":true,"project":"/work/shop"}`)}, "s1",
			board.SessionState{Status: "idle", LastMessage: "I'll run the migration now.", Project: "/work/shop"}, true},
		{"is not found for a session with no line of its own", []log.Line{waiting}, "s2",
			board.SessionState{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			got, ok := s.SessionState(c.id)

			require.Equal(t, c.want, got, "expected the state of "+c.id)
			require.Equal(t, c.wantOK, ok, "expected whether a state of "+c.id+" is held")
		})
	}
}

func requireRefusalsNaming(t *testing.T, session string, checked, applied error) {
	t.Helper()
	var gotChecked, gotApplied *board.RefusalError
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
