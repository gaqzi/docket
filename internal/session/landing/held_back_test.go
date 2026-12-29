// Which sessions docket types no nudge into for now.

package landing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session/landing"
)

func TestLandings_HeldBack(t *testing.T) {
	cases := []struct {
		name string
		// then follows the link of s1 to the tab of dk-1.
		then []log.Line
		want bool
	}{
		{"nothing holds it back", nil, false},
		{"it waits on the owner", []log.Line{line(3, "s1", logline.ActionSessionState, `{"status":"waiting"}`)}, true},
		{"docket was turned off in it", []log.Line{line(3, "s1", logline.ActionSessionState, `{"status":"busy"}`), plain(4, "s1", logline.ActionDocketOff)}, true},
		// A land typed before docket started has no mark.
		{"its typed land is still open", []log.Line{requested(3, "s1"), typed(4, "s1")}, true},
		{"it is not the one in the tab", []log.Line{opened(3, "p2", "dk-2"), linked(4, "s1", "dk-2")}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := landable(t)
			var now landing.Now
			applyTo(t, s, c.then...)

			held := s.HeldBack("s1", "dk-1", &now)

			require.Equal(t, c.want, held, "expected whether s1 is held back in the tab of dk-1")
		})
	}
}

func TestLandings_HeldBack_while_the_session_is_landing_now(t *testing.T) {
	s := landable(t)
	var now landing.Now
	begin(t, &now, s)

	held := s.HeldBack("s1", "dk-1", &now)

	require.True(t, held, "expected s1 to be held back while it is landing now")
}
