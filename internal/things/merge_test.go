package things_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/session"
)

// What a session is told of its branch is given as answers are, with no
// kind, whatever became of the session meanwhile.
func TestState_what_came_of_a_branch_queues_its_text_for_the_session(t *testing.T) {
	t.Parallel()
	asking := []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), handingIn(3, "s1", "fonts")}
	finished := func(seq int) log.Line { return finishing(seq, "s1", "fonts", "b1", "fonts landed") }
	tests := []struct {
		name  string
		lines []log.Line
	}{
		{"one that has posted no ask", []log.Line{handingIn(1, "s1", "fonts"), finished(2)}},
		{"one whose branch came back", []log.Line{handingIn(1, "s1", "fonts"), returning(2, "s1", "fonts", "b1", "fonts landed")}},
		{"one the owner removed before", append(append([]log.Line{}, asking...), removed(4, "s1"), finished(5))},
		{"one the owner removed after", append(append([]log.Line{}, asking...), finished(4), removed(5, "s1"))},
		{"one that ended and was resumed", append(append([]log.Line{}, asking...), ended(4, "s1"), finished(5), said(6, "s1", `{"status":"idle"}`))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			got, waiting := s.Prompts.Next("s1")

			require.True(t, waiting, "expected a prompt for s1")
			require.Equal(t, session.Prompt{ID: "b1", Text: "fonts landed", Kind: ""}, got, "expected the line's batch and text, with no kind")
		})
	}
}

// A branch being landed waits too, so this covers it.
func TestState_Leaving_keeps_an_ended_session_of_a_docket_tab_while_its_branch_waits(t *testing.T) {
	t.Parallel()
	s := apply(t, opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), handingIn(3, "s1", "fonts"), ended(4, "s1"))

	file := newLogFile(t, s, outside{})

	require.Equal(t, []string{}, leftData(file), "expected s1 not to leave")
	require.True(t, s.Session.Started("s1"), "expected s1 still known as started by docket")
}
