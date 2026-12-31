// What a change may come from: the kinds of work of the two groups compared,
// the epic many of the last are of, and the roles that rose.

package trend_test

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// work is n stories that were alike: of a type, of a parent, and with the
// output tokens of each role.
type work struct {
	n      int
	kind   string
	parent string
	roles  []roleTook
}

type roleTook struct {
	name   string
	tokens int64
}

func ofType(n int, kind string) work { return work{n: n, kind: kind} }

// workedInTurn are the bead.cost lines of the stories, closed an hour apart in
// the order given, all before today. A parent is titled "Title of" its id.
func workedInTurn(groups ...work) []string {
	var lines []string
	at := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	for _, g := range groups {
		for range g.n {
			at = at.Add(time.Hour)
			var roles []string
			for _, r := range g.roles {
				roles = append(roles, agent(r.name, 1, r.tokens))
			}
			rest := fmt.Sprintf(`,"type":%q,"roles":[%s]`, g.kind, strings.Join(roles, ","))
			if g.parent != "" {
				rest += fmt.Sprintf(`,"parent":{"id":%q,"title":"Title of %s"}`, g.parent, g.parent)
			}
			lines = append(lines, spent("/work/shop", fmt.Sprintf("al-%03d", len(lines)), at.Format(time.RFC3339), rest))
		}
	}
	return lines
}

func TestTrends_Overview_says_what_kinds_of_work_were_compared(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  *trend.Behind
	}{
		{
			name: "features are types feature and story, and tasks all but those and bugs",
			lines: workedInTurn(
				ofType(30, "feature"), ofType(20, "story"), ofType(20, "bug"), ofType(10, "task"), ofType(10, "chore"),
				ofType(2, "feature"), ofType(3, "story"), ofType(3, "bug"), ofType(20, "task"), ofType(2, "spike")),
			want: &trend.Behind{
				Last:   trend.Work{Features: 5, Bugs: 3, Tasks: 22},
				Before: trend.Work{Features: 50, Bugs: 20, Tasks: 20},
			},
		},
		{
			name:  "with fewer than 120 the last quarter against the three before",
			lines: workedInTurn(ofType(1, "bug"), ofType(30, "task"), ofType(10, "feature")),
			want: &trend.Behind{
				Last:   trend.Work{Features: 10},
				Before: trend.Work{Tasks: 30},
			},
		},
		{name: "with under 30 stories nothing", lines: workedInTurn(ofType(29, "task"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.Equal(t, tt.want, got.Behind, "expected what is behind it")
		})
	}
}

// of is n tasks of the parent.
func of(n int, parent string) work { return work{n: n, kind: "task", parent: parent} }

func TestTrends_Overview_names_the_epic_many_of_the_last_are_of(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  *trend.Epic
	}{
		{
			name:  "a third of the last group",
			lines: workedInTurn(of(90, ""), of(20, ""), of(10, "al-900")),
			want:  &trend.Epic{ID: "al-900", Title: "Title of al-900", Stories: 10},
		},
		{name: "under a third none", lines: workedInTurn(of(90, ""), of(21, ""), of(9, "al-900"))},
		{name: "those of the group before do not count", lines: workedInTurn(of(90, "al-900"), of(21, ""), of(9, "al-900"))},
		{
			name:  "of two the larger",
			lines: workedInTurn(of(90, ""), of(19, "al-900"), of(11, "al-800")),
			want:  &trend.Epic{ID: "al-900", Title: "Title of al-900", Stories: 19},
		},
		{
			name:  "of two as large the one whose story closed last",
			lines: workedInTurn(of(90, ""), of(1, "al-800"), of(15, "al-900"), of(14, "al-800")),
			want:  &trend.Epic{ID: "al-800", Title: "Title of al-800", Stories: 15},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.NotNil(t, got.Behind, "expected what is behind it")
			require.Equal(t, tt.want, got.Behind.Epic, "expected the epic")
		})
	}
}

// did is n tasks on which each role took so many tokens.
func did(n int, roles ...roleTook) work { return work{n: n, kind: "task", roles: roles} }

func TestTrends_Overview_names_the_roles_that_rose_most(t *testing.T) {
	green := func(tokens int64) roleTook { return roleTook{"green", tokens} }
	tests := []struct {
		name  string
		lines []string
		want  []trend.Rise
	}{
		{
			name: "the three whose tokens a story rose most, the most first",
			lines: workedInTurn(
				did(90, green(100), roleTook{"reviewer-spec", 10}, roleTook{"red", 50}, roleTook{"scout", 40}),
				did(30, green(400), roleTook{"reviewer-spec", 510}, roleTook{"red", 150}, roleTook{"scout", 60})),
			want: []trend.Rise{
				{Role: "reviewer-spec", Was: 10, Mean: 510},
				{Role: "green", Was: 100, Mean: 400},
				{Role: "red", Was: 50, Mean: 150},
			},
		},
		{
			name: "one that did not rise is not named, and main is no role",
			lines: workedInTurn(
				did(90, green(100), roleTook{"red", 50}, roleTook{"scout", 40}, roleTook{"main", 10}),
				did(30, green(400), roleTook{"red", 50}, roleTook{"scout", 30}, roleTook{"main", 900})),
			want: []trend.Rise{{Role: "green", Was: 100, Mean: 400}},
		},
		{
			name:  "one new in the last group rose from 0",
			lines: workedInTurn(did(90, green(100)), did(30, green(100), roleTook{"red", 200})),
			want:  []trend.Rise{{Role: "red", Was: 0, Mean: 200}},
		},
		{
			name:  "a role's tokens are divided by the stories of the group, ran it or not",
			lines: workedInTurn(did(90, green(100)), did(15, green(100)), did(15, green(100), roleTook{"red", 300})),
			want:  []trend.Rise{{Role: "red", Was: 0, Mean: 150}},
		},
		{
			name: "over the groups of the stories that have agents",
			lines: workedInTurn(did(30, green(100)), did(60, green(100)), did(30, green(400)),
				did(30, roleTook{"main", 10})),
			want: []trend.Rise{{Role: "green", Was: 100, Mean: 400}},
		},
		{
			name: "one role under two names before its colon is one",
			lines: workedInTurn(did(90, roleTook{"old:red", 100}),
				did(30, roleTook{"new:red", 300})),
			want: []trend.Rise{{Role: "red", Was: 100, Mean: 300}},
		},
		{
			name: "of two that rose as much by name",
			lines: workedInTurn(did(90, green(100), roleTook{"red", 100}),
				did(30, green(300), roleTook{"red", 300})),
			want: []trend.Rise{{Role: "green", Was: 100, Mean: 300}, {Role: "red", Was: 100, Mean: 300}},
		},
		{
			name:  "none when agents' tokens did not get worse",
			lines: workedInTurn(did(90, green(100), roleTook{"red", 50}), did(30, green(100), roleTook{"red", 70})),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.NotNil(t, got.Behind, "expected what is behind it")
			require.Equal(t, tt.want, got.Behind.Rose, "expected the roles")
		})
	}
}

// replyField is the field of that name in the reply's JSON.
func replyField(t *testing.T, got trend.Overview, name string) string {
	t.Helper()
	var reply map[string]any
	require.NoError(t, json.Unmarshal([]byte(encoded(t, got)), &reply), "expected the reply to read back")
	require.Contains(t, reply, name, "expected the reply to have the field")
	return encoded(t, reply[name])
}

func TestTrends_Overview_sends_what_is_behind_it_under_the_names_the_page_reads(t *testing.T) {
	got := overview(t, "", time.UTC, workedInTurn(
		did(90, roleTook{"green", 100}),
		work{n: 30, kind: "bug", parent: "al-900", roles: []roleTook{{"green", 400}}})...)

	require.JSONEq(t, `{"last":{"features":0,"bugs":30,"tasks":0},"before":{"features":0,"bugs":0,"tasks":90},
		"epic":{"id":"al-900","title":"Title of al-900","stories":30},
		"rose":[{"role":"green","was":100,"mean":400}]}`, replyField(t, got, "behind"), "expected the field")
}
