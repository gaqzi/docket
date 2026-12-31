// Which of the projects not shown got worse, by the day shown.

package trend_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// gotWorseIn are the lines of the project whose last 30 stories got worse.
func gotWorseIn(folder string) []string {
	return closedIn(folder, some{90, usual}, some{30, but(func(s *taken) { s.agents.read = 13_000_000 })})
}

func TestTrends_Overview_names_the_other_projects_that_got_worse(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  []string
	}{
		{
			name: "each by name, and none of the project shown",
			lines: slices.Concat(gotWorseIn("/work/shop"), gotWorseIn("/work/site"), gotWorseIn("/work/docs"),
				closedIn("/work/api", some{120, usual})),
			want: []string{"docs", "site"},
		},
		{
			name:  "none with too few stories",
			lines: slices.Concat(closedIn("/work/shop", some{120, usual}), closedIn("/work/site", some{29, usual})),
		},
		{
			name: "of two folders of one name the one whose story closed last",
			lines: slices.Concat(closedIn("/work/shop", some{120, usual}), gotWorseIn("/old/site"),
				[]string{spent("/work/site", "si-1", "2026-03-01T09:00:00Z", "")}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "shop", time.UTC, tt.lines...)

			require.Equal(t, tt.want, got.OthersWorse, "expected the other projects that got worse")
		})
	}
}

// longOn are n stories of the project that took long, all closed at once.
func longOn(folder, closed string, n int) []string {
	var lines []string
	for i := range n {
		lines = append(lines, spent(folder, fmt.Sprintf("long-%d", i), closed, `,"workingMinutes":100`))
	}
	return lines
}

func TestTrends_Overview_judges_the_other_projects_as_of_the_day_shown(t *testing.T) {
	// The site got worse only with the stories of 2 February.
	lines := closedIn("/work/shop", some{120, usual})
	lines = append(lines, closedIn("/work/site", some{90, usual})...)
	lines = append(lines, longOn("/work/site", "2026-02-02T09:00:00Z", 30)...)
	trends := trend.New()
	loggedAll(t, trends.Projection(), lines)

	before, errBefore := trends.Overview("shop", "2026-02-01", march, time.UTC)
	after, errAfter := trends.Overview("shop", "2026-02-02", march, time.UTC)

	require.NoError(t, errBefore, "expected 1 February to be a day there is")
	require.NoError(t, errAfter, "expected 2 February to be a day there is")
	require.Equal(t, [][]string{nil, {"site"}}, [][]string{before.OthersWorse, after.OthersWorse},
		"expected the site from the day it got worse")
}

func TestTrends_Overview_sends_the_other_projects_under_the_name_the_page_reads(t *testing.T) {
	got := overview(t, "shop", time.UTC, slices.Concat(closedIn("/work/shop", some{120, usual}), gotWorseIn("/work/site"))...)

	require.JSONEq(t, `["site"]`, replyField(t, got, "othersWorse"), "expected the field")
}
