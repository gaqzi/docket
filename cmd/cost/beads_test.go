package main

import (
	"testing"
	"time"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

// december is a time of December 2026, in UTC.
func december(day, hour int) time.Time {
	return time.Date(2026, time.December, day, hour, 0, 0, 0, time.UTC)
}

func TestPickBeads_picks_the_closed_beads_asked_for_by_when_they_closed(t *testing.T) {
	since := december(10, 0)
	beads := []cost.Bead{
		{ID: "al-1", Created: december(5, 0), Closed: december(12, 0)},
		{ID: "al-2", Created: december(1, 0), Closed: since.Add(-time.Second)},
		{ID: "al-3", Created: december(3, 0), Closed: since},
		{ID: "al-4", Created: december(2, 0)},
	}
	tests := []struct {
		name  string
		asked command
		want  selection
	}{
		{
			name:  "all of them, then the work of no bead",
			asked: command{},
			want:  selection{ids: []string{"al-2", "al-3", "al-1", ""}},
		},
		{
			name:  "since a time, those closed then or later, reading from when the first of them was created",
			asked: command{since: since},
			want:  selection{ids: []string{"al-3", "al-1"}, changedAfter: december(3, 0)},
		},
		{
			name:  "none closed since a time",
			asked: command{since: december(20, 0)},
			want:  selection{},
		},
		{
			name:  "by id, without the work of no bead",
			asked: command{ids: []string{"al-1", "al-2"}},
			want:  selection{ids: []string{"al-2", "al-1"}},
		},
		{
			name:  "an id given twice, once",
			asked: command{ids: []string{"al-1", "al-2", "al-1"}},
			want:  selection{ids: []string{"al-2", "al-1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, missing := pickBeads(beads, tt.asked)

			require.NoError(t, missing, "expected no id to be missing")
			require.Equal(t, tt.want, got, "expected the beads picked")
		})
	}
}

func TestPickBeads_picks_a_bead_asked_for_twice_once_when_another_closed_in_the_same_second(t *testing.T) {
	beads := []cost.Bead{{ID: "al-1", Closed: december(12, 0)}, {ID: "al-2", Closed: december(12, 0)}}

	got, missing := pickBeads(beads, command{ids: []string{"al-1", "al-2", "al-1"}})

	require.NoError(t, missing, "expected no id to be missing")
	require.Equal(t, selection{ids: []string{"al-1", "al-2"}}, got, "expected each bead once, ordered by id")
}
