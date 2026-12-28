package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

func stateLine(seq int, session, data string) log.Line {
	return line(seq, session, logline.ActionSessionState, data)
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
