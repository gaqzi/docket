// What is asked about a landing that needs no more than the sessions and their
// landings.

package landing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
)

func TestState_RestartPending_holds_until_the_successor_s_tab_is_logged(t *testing.T) {
	restarting := []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2")}
	cases := []struct {
		name string
		// then follows the typed land of s1.
		then []log.Line
		want bool
	}{
		{"the token is logged", restarting, true},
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
