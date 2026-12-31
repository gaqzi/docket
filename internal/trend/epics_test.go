// Which epics were built as one: those listed apart from the stories, in what
// order, and what of each.

package trend_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// epicClosed is the bead.cost line of an epic of the shop that took those
// working minutes, and as main and as agent nine tokens each times 1 and 10.
func epicClosed(id, closed string) string {
	return spent("/work/shop", id, closed, `,"type":"epic","workingMinutes":962,"roles":[`+role("main", 1)+`,`+role("green", 10)+`]`)
}

// childOf is the bead.cost line of a story of the shop with the parent.
func childOf(parent, id string) string {
	return spent("/work/shop", id, "2026-03-01T09:00:00Z", `,"parent":{"id":"`+parent+`","title":"Read the log"}`)
}

// asOne is what is listed of the epic of epicClosed.
func asOne(id string) trend.BuiltEpic {
	return trend.BuiltEpic{ID: id, Title: "Title of " + id, WorkingMinutes: 962, Tokens: 99}
}

func TestTrends_Overview_lists_the_epics_built_as_one(t *testing.T) {
	// A story long before, so that fourteen days are shown, 17 February to 2 March.
	old := worked("al-1", "2026-01-01T09:00:00Z", 1)
	tests := []struct {
		name  string
		lines []string
		want  []trend.BuiltEpic
	}{
		{
			name:  "one with no child, with the tokens of all its roles and kinds",
			lines: []string{old, epicClosed("al-20", "2026-03-02T09:00:00Z")},
			want:  []trend.BuiltEpic{asOne("al-20")},
		},
		{
			name:  "not one with a child that has a cost",
			lines: []string{old, epicClosed("al-20", "2026-03-02T09:00:00Z"), childOf("al-20", "al-20.1")},
		},
		{
			name: "one whose child has no transcript",
			lines: []string{old, epicClosed("al-20", "2026-03-02T09:00:00Z"),
				spent("/work/shop", "al-20.1", "2026-03-01T09:00:00Z", `,"none":true,"parent":{"id":"al-20","title":"Read the log"}`)},
			want: []trend.BuiltEpic{asOne("al-20")},
		},
		{
			name:  "not one without a transcript of its own",
			lines: []string{old, spent("/work/shop", "al-20", "2026-03-02T09:00:00Z", `,"type":"epic","none":true`)},
		},
		{
			name: "those closed on a day shown, the last closed first",
			lines: []string{old, epicClosed("al-10", "2026-02-16T23:00:00Z"), epicClosed("al-30", "2026-02-17T01:00:00Z"),
				epicClosed("al-20", "2026-03-02T23:00:00Z"), epicClosed("al-40", "2026-03-03T01:00:00Z")},
			want: []trend.BuiltEpic{asOne("al-20"), asOne("al-30")},
		},
		{
			name:  "none closed before the first story",
			lines: []string{worked("al-1", "2026-03-02T09:00:00Z", 1), epicClosed("al-20", "2026-03-01T09:00:00Z")},
		},
		{
			name: "none of another project",
			lines: []string{worked("al-1", "2026-03-02T09:00:00Z", 1),
				spent("/work/site", "si-20", "2026-03-02T08:00:00Z", `,"type":"epic"`)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "shop", time.UTC, tt.lines...)

			require.Equal(t, tt.want, got.BuiltAsOne, "expected the epics built as one")
		})
	}
}

func TestTrends_Overview_sends_the_epics_built_as_one_under_the_names_the_page_reads(t *testing.T) {
	got := overview(t, "", time.UTC, worked("al-1", "2026-01-01T09:00:00Z", 1), epicClosed("al-20", "2026-03-02T09:00:00Z"))

	require.JSONEq(t, `[{"id":"al-20","title":"Title of al-20","workingMinutes":962,"tokens":99}]`,
		replyField(t, got, "builtAsOne"), "expected the field")
}

func TestTrends_Overview_lists_no_epic_closed_after_the_day_in_the_zone(t *testing.T) {
	// 22:30 on 2 March in UTC is 3 March two hours east, after yesterday there.
	got := overview(t, "", time.FixedZone("east", 2*60*60),
		worked("al-1", "2026-01-01T09:00:00Z", 1), epicClosed("al-20", "2026-03-02T22:30:00Z"))

	require.Empty(t, got.BuiltAsOne, "expected none")
}
