// Which stories stand out: who is listed, in what order, and what of each.

package trend_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// stoodOut are the stories that stand out, in order, each with what by.
func stoodOut(got trend.Overview) []string {
	var listed []string
	for _, s := range got.StandOut {
		listed = append(listed, fmt.Sprintf("%s %g times the usual %s", s.ID, s.Times, s.By))
	}
	return listed
}

// took is a story that took those working minutes and agents' tokens.
func took(minutes, agents int) taken {
	return but(func(s *taken) { s.minutes, s.agents.read = minutes, agents })
}

func TestTrends_Overview_lists_the_stories_that_stand_out(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{
			name:  "of the last group one over twice the typical one before, in working time",
			lines: closedInTurn(some{119, usual}, some{1, took(100, 8_000_000)}),
			want:  []string{"al-119 2.5 times the usual Working time"},
		},
		{
			name:  "in agents' tokens",
			lines: closedInTurn(some{119, usual}, some{1, took(40, 20_000_000)}),
			want:  []string{"al-119 2.5 times the usual Agents' tokens"},
		},
		{
			name:  "none at exactly twice",
			lines: closedInTurn(some{119, usual}, some{1, took(80, 16_000_000)}),
		},
		{
			name:  "none of the group before, whatever it took",
			lines: closedInTurn(some{89, usual}, some{1, took(100, 8_000_000)}, some{30, usual}),
		},
		{
			name:  "none with under 30 stories",
			lines: closedInTurn(some{28, usual}, some{1, took(100, 20_000_000)}),
		},
		{
			name: "none by a metric whose median before is 0",
			lines: closedInTurn(some{90, but(func(s *taken) { s.minutes = 0 })}, some{29, usual},
				some{1, took(100, 8_000_000)}),
		},
		{
			name: "the one that took the most times over first",
			lines: closedInTurn(some{117, usual}, some{1, took(100, 8_000_000)}, some{1, took(40, 40_000_000)},
				some{1, took(120, 8_000_000)}),
			want: []string{"al-118 5 times the usual Agents' tokens", "al-119 3 times the usual Working time",
				"al-117 2.5 times the usual Working time"},
		},
		{
			name:  "of two that took as many times over the later closed first",
			lines: closedInTurn(some{118, usual}, some{1, took(100, 8_000_000)}, some{1, took(40, 20_000_000)}),
			want:  []string{"al-119 2.5 times the usual Agents' tokens", "al-118 2.5 times the usual Working time"},
		},
		{
			name:  "none for its delivery time alone",
			lines: closedInTurn(some{119, usual}, some{1, but(func(s *taken) { s.delivery = 6000 })}),
		},
		{
			name: "one of the last with agents, though later stories without push it out of the project's last",
			lines: closedInTurn(some{100, usual}, some{1, took(40, 20_000_000)},
				some{30, but(func(s *taken) { s.agents = kinds{} })}),
			want: []string{"al-100 2.5 times the usual Agents' tokens"},
		},
		{
			name: "none before the last with agents, of which there are fewer than of the project's last",
			lines: closedInTurn(some{29, usual}, some{1, took(40, 20_000_000)}, some{10, usual},
				some{80, but(func(s *taken) { s.agents = kinds{} })}),
		},
		{
			name:  "once when it stands out in both, by the larger",
			lines: closedInTurn(some{118, usual}, some{1, took(100, 32_000_000)}, some{1, took(200, 20_000_000)}),
			want:  []string{"al-119 5 times the usual Working time", "al-118 4 times the usual Agents' tokens"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.Equal(t, tt.want, stoodOut(got), "expected the stories that stand out")
		})
	}
}

func TestTrends_Overview_tells_what_a_story_that_stands_out_took(t *testing.T) {
	noAgents := but(func(s *taken) { s.agents = kinds{} })
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{
			name:  "beside what was usual, by each metric it can stand out by, with its roles",
			lines: closedInTurn(some{119, usual}, some{1, took(100, 8_000_000)}),
			want: `{"id":"al-119","title":"Title of al-119","by":"Working time","times":2.5,"numbers":[
				{"name":"Working time","unit":"minutes","value":100,"usual":40,"over":true},
				{"name":"Agents' tokens","unit":"tokens","value":8000000,"usual":8000000}],
				"roles":[{"role":"green","runs":1,"tokens":8000000}]}`,
		},
		{
			name:  "nothing of a metric the story has none of",
			lines: closedInTurn(some{119, usual}, some{1, but(func(s *taken) { s.minutes, s.agents = 100, kinds{} })}),
			want: `{"id":"al-119","title":"Title of al-119","by":"Working time","times":2.5,"numbers":[
				{"name":"Working time","unit":"minutes","value":100,"usual":40,"over":true}]}`,
		},
		{
			name:  "nothing of a metric that was not compared",
			lines: closedInTurn(some{119, noAgents}, some{1, took(100, 8_000_000)}),
			want: `{"id":"al-119","title":"Title of al-119","by":"Working time","times":2.5,"numbers":[
				{"name":"Working time","unit":"minutes","value":100,"usual":40,"over":true}],
				"roles":[{"role":"green","runs":1,"tokens":8000000}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.Len(t, got.StandOut, 1, "expected one story to stand out")
			require.JSONEq(t, tt.want, encoded(t, got.StandOut[0]), "expected what it took")
		})
	}
}
