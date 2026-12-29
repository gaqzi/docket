// How many runs at once, which beads can be started and which is next.

package scheduler_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/log"
)

// readyBead is a ready bead of /work/shop.
func readyBead(id string) scheduler.Bead {
	return scheduler.Bead{Project: "/work/shop", Bead: backlog.Bead{ID: id, Ready: true}}
}

func TestMaxRuns_is_half_the_CPUs_rounded_down_and_at_least_one(t *testing.T) {
	tests := []struct {
		name string
		cpus int
		want int
	}{
		{"one CPU", 1, 1},
		{"two CPUs", 2, 1},
		{"three CPUs", 3, 1},
		{"eight CPUs", 8, 4},
		{"thirteen CPUs", 13, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scheduler.MaxRuns(tt.cpus)

			require.Equal(t, tt.want, got, "expected this many runs at once on %d CPUs", tt.cpus)
		})
	}
}

func TestReadSlots_takes_a_whole_number_from_0_to_the_cores(t *testing.T) {
	const refused = "a whole number from 0 to 16"
	tests := []struct {
		name      string
		raw       string
		want      int
		violation string
	}{
		{"none at all is taken", `0`, 0, ""},
		{"as many as the cores are taken", `16`, 16, ""},
		{"one more than the cores is refused", `17`, 0, refused},
		{"a number below zero is refused", `-1`, 0, refused},
		{"a fraction is refused", `2.5`, 0, refused},
		{"a text is refused", `"3"`, 0, refused},
		{"no value is refused", "", 0, refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slots, violation := scheduler.ReadSlots(tt.raw, 16)

			require.Equal(t, []any{tt.want, tt.violation}, []any{slots, violation}, "expected this number and violation from ReadSlots(%q)", tt.raw)
		})
	}
}

func TestCandidates_leaves_out_a_child_of_an_epic(t *testing.T) {
	child := readyBead("dk-2.1")
	child.Bead.Parent = "dk-2"

	got := scheduler.Candidates([]scheduler.Bead{child, readyBead("dk-4")})

	require.Equal(t, []scheduler.Bead{readyBead("dk-4")}, got, "expected only the bead with no parent from Candidates()")
}

func TestRuns_Next(t *testing.T) {
	candidates := []scheduler.Bead{readyBead("dk-6"), readyBead("dk-4"), readyBead("dk-2")}
	tests := []struct {
		name      string
		lines     []log.Line
		slots     int
		taken     string
		wantNext  scheduler.Bead
		wantLater []scheduler.Bead
		wantOK    bool
	}{
		{
			name:      "gives none while no slot is free",
			lines:     []log.Line{runStarted(1, "dk-8", "dk-30", "s9")},
			slots:     1,
			taken:     "",
			wantNext:  scheduler.Bead{},
			wantLater: nil,
			wantOK:    false,
		},
		{
			name:      "skips a bead started before",
			lines:     []log.Line{runStarted(1, "dk-6", "dk-30", "s9"), runEnded(2, "dk-6", "tab gone")},
			slots:     1,
			taken:     "",
			wantNext:  readyBead("dk-4"),
			wantLater: []scheduler.Bead{readyBead("dk-2")},
			wantOK:    true,
		},
		{
			name:      "skips a taken bead",
			lines:     nil,
			slots:     1,
			taken:     "dk-6",
			wantNext:  readyBead("dk-4"),
			wantLater: []scheduler.Bead{readyBead("dk-2")},
			wantOK:    true,
		},
		{
			name:      "keeps the order of the candidates",
			lines:     nil,
			slots:     1,
			taken:     "",
			wantNext:  readyBead("dk-6"),
			wantLater: []scheduler.Bead{readyBead("dk-4"), readyBead("dk-2")},
			wantOK:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)
			worked := func(project, bead string) bool { return project == "/work/shop" && bead == tt.taken }

			next, later, ok := rs.Next(candidates, tt.slots, worked)

			require.Equal(t, tt.wantOK, ok, "expected this ok from Next()")
			require.Equal(t, tt.wantNext, next, "expected this next bead from Next()")
			require.Equal(t, tt.wantLater, later, "expected these later beads from Next()")
		})
	}
}

func TestRuns_Upcoming(t *testing.T) {
	candidates := []scheduler.Bead{readyBead("dk-6"), readyBead("dk-4")}
	full := []log.Line{runStarted(1, "dk-8", "dk-30", "s9")}
	tests := []struct {
		name   string
		lines  []log.Line
		slots  int
		taken  string
		want   scheduler.Bead
		wantOK bool
	}{
		{"gives the first candidate while no slot is free", full, 1, "", readyBead("dk-6"), true},
		{"gives the first candidate while a slot is free", nil, 1, "", readyBead("dk-6"), true},
		{"skips a bead started before", []log.Line{runStarted(1, "dk-6", "dk-30", "s9")}, 1, "", readyBead("dk-4"), true},
		{"skips a taken bead", full, 1, "dk-6", readyBead("dk-4"), true},
		{"gives none with no slots", nil, 0, "", scheduler.Bead{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)
			worked := func(project, bead string) bool { return project == "/work/shop" && bead == tt.taken }

			got, ok := rs.Upcoming(candidates, tt.slots, worked)

			require.Equal(t, tt.wantOK, ok, "expected this ok from Upcoming()")
			require.Equal(t, tt.want, got, "expected this bead from Upcoming()")
		})
	}
}
