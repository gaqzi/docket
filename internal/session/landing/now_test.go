// Which sessions are landing now.

package landing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session/landing"
)

// landable is a state in which s1 may land, in the tab docket opened for it, by
// lines 1 and 2.
func landable(t *testing.T) *state {
	t.Helper()
	s := newStateAsking(func(string) string { return "" })
	applyTo(t, s, opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"))
	return s
}

func applyTo(t *testing.T, s *state, lines ...log.Line) {
	t.Helper()
	for _, l := range lines {
		require.NoError(t, s.Apply(l), "expected line %d to apply", l.Seq)
	}
}

// begin begins a land of s1.
func begin(t *testing.T, now *landing.Now, s *state) {
	t.Helper()
	_, err := now.Begin(s.Landings, "s1")
	require.NoError(t, err, "expected a land of s1 to begin")
}

func TestNow_Begin_marks_the_session_and_refuses_a_second_land(t *testing.T) {
	s := landable(t)
	var now landing.Now

	tab, err := now.Begin(s.Landings, "s1")

	require.NoError(t, err, "expected the first land of s1 to begin")
	require.Equal(t, "window:w1", tab, "expected the tab of s1")
	require.True(t, now.Is("s1"), "expected s1 to be landing now")

	_, err = now.Begin(s.Landings, "s1")

	require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: "Already landing."}, err, "expected the second land of s1 to be refused")
}

// A typed land keeps the mark, with its land.typed line written or not.
func TestNow_Finish_keeps_the_mark_only_of_a_typed_land(t *testing.T) {
	cases := []struct {
		name string
		// then is written between the Begin and the Finish.
		then  []log.Line
		typed bool
		want  bool
	}{
		{"the message was not typed", nil, false, false},
		{"the message was typed and no land.typed line written", nil, true, true},
		{"the message was typed and its land.typed line written", []log.Line{requested(3, "s1"), typed(4, "s1")}, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := landable(t)
			var now landing.Now
			begin(t, &now, s)
			applyTo(t, s, c.then...)

			now.Finish(s.Landings, "s1", 2, c.typed)

			require.Equal(t, c.want, now.Is("s1"), "expected whether s1 is still landing now")
		})
	}
}

func TestNow_Finish_of_a_stopped_land_leaves_the_mark_of_a_later_one(t *testing.T) {
	s := landable(t)
	var now landing.Now
	begin(t, &now, s)
	applyTo(t, s, plain(3, "s1", logline.ActionEnded))
	now.Ended(s.Landings, "s1", 2)
	applyTo(t, s, linked(4, "s1", "dk-1"))
	begin(t, &now, s)

	now.Finish(s.Landings, "s1", 2, false)

	require.True(t, now.Is("s1"), "expected the later land of s1 to stay marked")
}

func TestNow_Ended_frees_the_mark_only_when_the_end_stopped_the_landing(t *testing.T) {
	cases := []struct {
		name string
		// then follows the Begin, its last line the end of s1.
		then   []log.Line
		before int
		want   bool
	}{
		{"no finished hand-off", []log.Line{requested(3, "s1"), typed(4, "s1"), plain(5, "s1", logline.ActionEnded)}, 4, false},
		{"a finished hand-off", []log.Line{requested(3, "s1"), typed(4, "s1"), complete(5, "s1", "go on"), plain(6, "s1", logline.ActionEnded)}, 5, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := landable(t)
			var now landing.Now
			begin(t, &now, s)
			applyTo(t, s, c.then...)

			now.Ended(s.Landings, "s1", c.before)

			require.Equal(t, c.want, now.Is("s1"), "expected whether s1 is still landing now")
		})
	}
}

func TestNow_Release_frees_the_mark(t *testing.T) {
	s := landable(t)
	var now landing.Now
	begin(t, &now, s)

	now.Release("s1")

	require.False(t, now.Is("s1"), "expected s1 to be landing no more")
}

func TestLandings_MayLand_refuses_a_session_with_a_branch_that_waits_after_one_with_outstanding_threads(t *testing.T) {
	const notLanded = "fonts has not landed yet; its outcome arrives as a message"
	for _, tc := range []struct {
		name, outstanding, want string
	}{
		{name: "a branch that waits", want: notLanded},
		{name: "threads outstanding too", outstanding: "c1", want: "Not landing: threads c1 are still outstanding on the docket."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStateNotLanded(func(string) string { return tc.outstanding }, func(string) string { return notLanded })
			applyTo(t, s, opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"))

			_, err := s.MayLand("s1", false)

			require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: tc.want}, err, "expected why s1 may not land")
		})
	}
}
