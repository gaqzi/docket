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

func TestState_News_reports_a_state_that_is_worth_a_line(t *testing.T) {
	held := stateLine(1, "s1", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"Done.","lastPrompt":"Build it","project":"/work/shop"}`)
	off := plain(2, "s1", logline.ActionDocketOff)
	tests := []struct {
		name   string
		lines  []log.Line
		change func(*logline.SessionState)
		want   bool
	}{
		{name: "a session that has said nothing yet", lines: nil, change: func(*logline.SessionState) {}, want: true},
		{name: "another status", lines: []log.Line{held},
			change: func(s *logline.SessionState) { s.Status = logline.StatusBusy }, want: true},
		{name: "another waitingFor", lines: []log.Line{held},
			change: func(s *logline.SessionState) { s.WaitingFor = "plan approval" }, want: true},
		{name: "another lastMessage", lines: []log.Line{held},
			change: func(s *logline.SessionState) { s.LastMessage = "Pushed." }, want: true},
		{name: "another lastPrompt", lines: []log.Line{held},
			change: func(s *logline.SessionState) { s.LastPrompt = "Ship it" }, want: true},
		{name: "the same one after docket was turned off", lines: []log.Line{held, off},
			change: func(*logline.SessionState) {}, want: true},
		{name: "nothing differs", lines: []log.Line{held}, change: func(*logline.SessionState) {}, want: false},
		{name: "only another project", lines: []log.Line{held},
			change: func(s *logline.SessionState) { s.Project = "/work/docs" }, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)
			state := logline.SessionState{Status: logline.StatusWaiting, WaitingFor: "permission prompt",
				LastMessage: "Done.", LastPrompt: "Build it", Project: "/work/shop"}
			tt.change(&state)

			got := s.News("s1", state)

			require.Equal(t, tt.want, got, "expected whether the state of s1 is news")
		})
	}
}
