// Which flagged sessions a scan ends, and which it has missed once.

package gone_test

import (
	"maps"
	"slices"
	"testing"

	"docket/internal/session/internal/gone"

	"github.com/stretchr/testify/require"
)

func TestSessions_ends_a_flagged_session_that_two_scans_in_a_row_find_held_by_none(t *testing.T) {
	type outcome struct {
		gone, stillMissed []string
	}
	cases := []struct {
		name    string
		flagged []string
		held    map[string]bool
		told    bool
		missed  map[string]bool
		want    outcome
	}{
		{name: "a first miss is only counted", flagged: []string{"a"}, held: map[string]bool{}, told: true,
			missed: map[string]bool{}, want: outcome{nil, []string{"a"}}},
		{name: "a second miss in a row ends the session", flagged: []string{"a"}, held: map[string]bool{}, told: true,
			missed: map[string]bool{"a": true}, want: outcome{[]string{"a"}, []string{"a"}}},
		{name: "a held session drops out of the count", flagged: []string{"a"}, held: map[string]bool{"a": true}, told: true,
			missed: map[string]bool{"a": true}, want: outcome{nil, nil}},
		{name: "a session no longer flagged drops out of the count", flagged: []string{}, held: map[string]bool{}, told: true,
			missed: map[string]bool{"a": true}, want: outcome{nil, nil}},
		{name: "the ended are in flagged order", flagged: []string{"c", "a", "b"}, held: map[string]bool{}, told: true,
			missed: map[string]bool{"b": true, "c": true}, want: outcome{[]string{"c", "b"}, []string{"a", "b", "c"}}},
		{name: "a scan that cannot tell neither counts nor restarts", flagged: []string{"a", "b"}, held: map[string]bool{"c": true}, told: false,
			missed: map[string]bool{"a": true, "c": true}, want: outcome{nil, []string{"a", "c"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ended, stillMissed := gone.Sessions(c.flagged, c.held, c.told, c.missed)

			got := outcome{ended, slices.Sorted(maps.Keys(stillMissed))}
			require.Equal(t, c.want, got, "expected the ended and the missed sessions of gone.Sessions")
		})
	}
}
