// What is asked about a landing that needs no more than the sessions and their
// landings.

package landing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session/landing"
)

func TestState_RestartPending_holds_until_the_successor_s_tab_is_logged(t *testing.T) {
	restarting := []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2")}
	cases := []struct {
		name string
		// then follows the typed land of s1.
		then []log.Line
		want bool
	}{
		{"the tab label is logged", restarting, true},
		{"the tab is logged under the session", append(restarting[:2:2], opened(0, "s1", "dk-2")), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(append(typedLanding("s1"), c.then...)...)...)

			got := s.RestartPending("dk-2")

			require.Equal(t, c.want, got, "expected whether the restart of dk-2 is pending")
		})
	}
}

func TestState_CheckClosing(t *testing.T) {
	t.Parallel()
	notStarted := &log.RefusalError{Kind: log.Conflict, Text: "Docket did not start this session, so it cannot land it."}
	tab := []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1")}
	cases := []struct {
		name  string
		lines []log.Line
		want  error
	}{
		{"an unknown session", nil, notStarted},
		{"a session docket did not start", []log.Line{asked(1, "s1", "c1")}, notStarted},
		{"a session with no typed land", tab, &log.RefusalError{Kind: log.Conflict, Text: "session s1 is not landing"}},
		{"a session whose land was typed", append(tab, requested(3, "s1"), typed(4, "s1")), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			err := s.CheckClosing("s1")

			require.Equal(t, c.want, err, "expected the answer to closing s1")
		})
	}
}

func TestState_Landings_names_a_successor_s_tab_only_of_a_session_with_a_hand_off(t *testing.T) {
	started := logline.Started{TabLabel: "dk-1", Tab: "window:w1", Project: "shop", Dir: "/work/shop", Mode: "auto", Prompt: "Build it"}
	successor := opened(0, "s1", "dk-2")
	cases := []struct {
		name string
		// then follows the typed land of s1.
		then []log.Line
		want []landing.InProgress
	}{
		{"no hand-off yet", []log.Line{successor},
			[]landing.InProgress{{Session: "s1", Seq: 4, Started: started}}},
		{"a hand-off", []log.Line{complete(0, "s1", "go on"), successor},
			[]landing.InProgress{{Session: "s1", Seq: 4, Started: started, HandOff: "go on", Next: "dk-2"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(append(typedLanding("s1"), c.then...)...)...)

			got := s.Open()

			require.Equal(t, c.want, got, "expected the landing of s1")
		})
	}
}

func TestLandings_Unfinished_is_of_a_landing_with_no_finished_hand_off(t *testing.T) {
	cases := []struct {
		name string
		// then follows the link of s1 to the tab of dk-1.
		then []log.Line
		want bool
	}{
		{"before any land", nil, false},
		{"a land asked for and not typed yet", []log.Line{requested(3, "s1")}, false},
		{"a typed land", []log.Line{requested(3, "s1"), typed(4, "s1")}, true},
		{"a hand-off that is complete", []log.Line{requested(3, "s1"), typed(4, "s1"), complete(5, "s1", "go on")}, false},
		{"a land with nothing to hand over", []log.Line{requested(3, "s1"), typed(4, "s1"), complete(5, "s1", "")}, false},
		{"a landing the owner's remove stopped", []log.Line{requested(3, "s1"), typed(4, "s1"), line(5, "p1", logline.ActionRemoved, `{"session":"s1"}`)}, false},
		{"a typed land after an end stopped one", []log.Line{requested(3, "s1"), typed(4, "s1"), line(5, "s1", logline.ActionEnded, `{}`), requested(6, "s1"), typed(7, "s1")}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := landable(t)
			applyTo(t, s, c.then...)

			got := s.Unfinished("s1")

			require.Equal(t, c.want, got, "expected whether the landing of s1 is unfinished")
		})
	}
}
