// The stories a session that discusses Trends is told of: which of them, in
// what order, and what of each.

package trend_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// agent is one role of a bead.cost line that ran so often and took those
// output tokens.
func agent(name string, runs int, tokens int64) string {
	return fmt.Sprintf(`{"role":%q,"runs":%d,"workingMinutes":1,"purposes":[],"models":{"opus":{"outputTokens":%d,`+
		`"freshInputTokens":0,"cachedInputTokens":0,"writtenInputTokens":0}}}`, name, runs, tokens)
}

// stories are n bead.cost lines of the shop, al-001 first, closed an hour apart
// before today. agents is the output tokens of the one agent of the i-th.
func stories(n int, agents func(i int) int64) []string {
	var lines []string
	at := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= n; i++ {
		at = at.Add(time.Hour)
		lines = append(lines, spent("/work/shop", fmt.Sprintf("al-%03d", i), at.Format(time.RFC3339),
			`,"workingMinutes":`+strconv.Itoa(i)+`,"roles":[`+agent("green", 1, agents(i))+`]`))
	}
	return lines
}

func rising(i int) int64 { return int64(i) * 1000 }

// discussedIDs are the ids of the stories to discuss, in order.
func discussedIDs(got trend.Overview) []string {
	var ids []string
	for _, s := range got.Discuss.Stories {
		ids = append(ids, s.ID)
	}
	return ids
}

func TestTrends_Overview_lists_the_stories_to_discuss(t *testing.T) {
	tests := []struct {
		name   string
		lines  []string
		latest bool
		of     int
		ids    []string
	}{
		{name: "the ten of the last group whose agents took most, the most first", lines: stories(120, rising), of: 30,
			ids: []string{"al-120", "al-119", "al-118", "al-117", "al-116", "al-115", "al-114", "al-113", "al-112", "al-111"}},
		{name: "none of the group before, however much it took", of: 7,
			lines: stories(30, func(i int) int64 { return int64(100 - i) }),
			ids:   []string{"al-024", "al-025", "al-026", "al-027", "al-028", "al-029", "al-030"}},
		{name: "of two that took the same the later closed first", of: 7,
			lines: stories(30, func(int) int64 { return 5 }),
			ids:   []string{"al-030", "al-029", "al-028", "al-027", "al-026", "al-025", "al-024"}},
		{name: "too early to tell, the last ten that closed", lines: stories(12, func(i int) int64 { return int64(100 - i) }),
			latest: true,
			ids:    []string{"al-012", "al-011", "al-010", "al-009", "al-008", "al-007", "al-006", "al-005", "al-004", "al-003"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.NotNil(t, got.Discuss, "expected what to discuss")
			require.Equal(t, tt.latest, got.Discuss.Latest, "expected whether they are the latest")
			require.Equal(t, tt.of, got.Discuss.Of, "expected how many the last group has")
			require.Equal(t, tt.ids, discussedIDs(got), "expected the stories in order")
		})
	}
}

func TestTrends_Overview_tells_what_each_story_to_discuss_took(t *testing.T) {
	const closed = "2026-03-02T10:00:00Z"
	tests := []struct {
		name, rest, want string
	}{
		{
			name: "its agents' tokens of all kinds, and its roles without main, the most tokens first",
			rest: `,"roles":[` + role("main", 100) + `,` + agent("red", 2, 5) + `,` + role("workflow:green", 2) + `]`,
			want: `{"id":"al-1","title":"Title of al-1","workingMinutes":10,"agentsTokens":23,"mainTokens":900,
				"roles":[{"role":"green","runs":1,"tokens":18},{"role":"red","runs":2,"tokens":5}]}`,
		},
		{
			name: "roles that took the same by name",
			rest: `,"roles":[` + agent("red", 1, 5) + `,` + agent("green", 1, 5) + `]`,
			want: `{"id":"al-1","title":"Title of al-1","workingMinutes":10,"agentsTokens":10,
				"roles":[{"role":"green","runs":1,"tokens":5},{"role":"red","runs":1,"tokens":5}]}`,
		},
		{
			name: "no agent",
			rest: `,"roles":[` + role("main", 1) + `]`,
			want: `{"id":"al-1","title":"Title of al-1","workingMinutes":10,"mainTokens":9}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, spent("/work/shop", "al-1", closed, tt.rest))

			require.NotNil(t, got.Discuss, "expected what to discuss")
			require.Len(t, got.Discuss.Stories, 1, "expected the story")
			require.JSONEq(t, tt.want, encoded(t, got.Discuss.Stories[0]), "expected what it took")
		})
	}
}

func TestTrends_Overview_has_nothing_to_discuss_with_no_story(t *testing.T) {
	got := overview(t, "gone", time.UTC)

	require.Nil(t, got.Discuss, "expected nothing to discuss")
}
