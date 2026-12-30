package things_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session"
	"docket/internal/session/landing"
	"docket/internal/things"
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

func TestState_a_session_may_not_land_while_its_branch_waits(t *testing.T) {
	t.Parallel()
	s := apply(t, opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), handingIn(3, "s1", "fonts"))

	_, waits := s.Landing.MayLand("s1", false)
	applyNext(t, s, returning(0, "s1", "fonts", "b1", "fonts did not land"))
	tab, left := s.Landing.MayLand("s1", false)

	require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: "fonts has not landed yet; its outcome arrives as a message"}, waits,
		"expected why s1 may not land while fonts waits")
	require.NoError(t, left, "expected s1 to land once fonts has left the queue")
	require.Equal(t, "window:w1", tab, "expected the tab of s1")
}

// landNotes is the note the board shows of the landing of each session.
func landNotes(v things.Snapshot) map[string]string {
	notes := map[string]string{}
	for _, s := range v.Sessions {
		notes[s.Session] = s.LandNote
	}
	return notes
}

// A log holds both forms of the line, the one with a thread from before a branch
// could call a landing off.
func TestState_Shown_says_what_called_each_landing_off_also_after_a_restart(t *testing.T) {
	t.Parallel()
	lines := numbered(opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"), opened(0, "p2", "dk-2"), linked(0, "s2", "dk-2"),
		requested(0, "s1"), typed(0, "s1"), asked(0, "s1", "c1"), calledOff(0, "s1", "c1"),
		requested(0, "s2"), typed(0, "s2"), handingIn(0, "s2", "fonts"),
		line(0, "s2", logline.ActionLandCalledOff, `{"format":"branch","branch":"fonts"}`))

	live, back := apply(t, lines...), restarted(t, lines...)

	want := map[string]string{"s1": "landing called off: new thread c1", "s2": "landing called off: fonts is to land first"}
	require.Equal(t, []map[string]string{want, want}, []map[string]string{landNotes(live.Shown()), landNotes(back.Shown())},
		"expected what called each landing off")
}

func TestState_Apply_refuses_a_called_off_line_of_a_format_it_does_not_know(t *testing.T) {
	t.Parallel()
	for _, data := range []string{
		`{"format":"bead","bead":"dk-1"}`,
		`{"format":"change","card":"c1"}`,
		`{"format":"branch","card":"c1"}`,
	} {
		t.Run(data, func(t *testing.T) {
			t.Parallel()
			s := apply(t, typedLanding("s1")...)

			err := s.Apply(line(s.Seq()+1, "s1", logline.ActionLandCalledOff, data))

			var refused *log.RefusalError
			require.ErrorAs(t, err, &refused, "expected the line refused, which stops a start")
			require.Equal(t, log.Invalid, refused.Kind, "expected it refused for its data")
		})
	}
}

// The land had nothing to hand over, so docket was to close the tab once the
// session said that it is idle.
func TestState_DueToClose_leaves_the_tab_of_a_landed_session_that_then_handed_in_a_branch(t *testing.T) {
	t.Parallel()
	over := append(typedLanding("s1"), complete(0, "s1", ""))
	idle := said(0, "s1", `{"status":"idle","lastPrompt":"`+landing.LandMessage("/var/docket", "s1")+`"}`)
	handedIn := []log.Line{handingIn(0, "s1", "fonts")}
	for _, tc := range []struct {
		name  string
		lines []log.Line
		want  []string
	}{
		{name: "with none handed in", want: []string{"s1"}},
		{name: "with a branch that waits", lines: handedIn, want: []string{}},
		{name: "with a branch that came back", lines: append(slices.Clone(handedIn), returning(0, "s1", "fonts", "b1", "back"), claimed(0, "s1", "b1")), want: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			lines := numbered(slices.Concat(over, tc.lines, []log.Line{idle})...)

			live, back := apply(t, lines...), restarted(t, lines...)

			require.Equal(t, [][]string{tc.want, tc.want}, [][]string{dueToClose(live), dueToClose(back)},
				"expected the sessions whose tab docket is to close, also after a restart")
		})
	}
}

func dueToClose(s *things.Things) []string {
	due := []string{}
	for _, c := range s.Landing.DueToClose() {
		due = append(due, c.Session)
	}
	return due
}
