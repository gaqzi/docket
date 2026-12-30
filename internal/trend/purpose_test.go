// What a session on no bead was for, from what it did.

package trend_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

func loaded(skills ...string) trend.Did { return trend.Did{Skills: skills} }

func TestPurposeOf_is_define_for_a_session_that_loaded_a_skill_that_defines(t *testing.T) {
	tests := []struct {
		name string
		did  trend.Did
		want string
	}{
		{name: "feature-design of a plugin", did: loaded("bjornstack:feature-design"), want: "define"},
		{name: "a typed command of a plugin", did: loaded("/bjornstack:feature-design"), want: "define"},
		{name: "a typed command of no plugin", did: loaded("/review-reports"), want: "define"},
		{name: "a skill named after story-definition", did: loaded("story-definition-v2"), want: "define"},
		{name: "another skill", did: loaded("workflow:commit-style"), want: "other"},
		{name: "a skill that only ends like one", did: loaded("my-feature-design"), want: "other"},
		{name: "nothing at all", did: trend.Did{}, want: "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := trend.PurposeOf("/work/shop", tt.did)

			require.Equal(t, tt.want, got, "expected the purpose")
		})
	}
}

// ran is a session that ran agents of the role, and committed if it says so.
func ran(role string, committed bool) trend.Did {
	return trend.Did{Roles: []string{role}, Committed: committed}
}

func TestPurposeOf_is_build_or_both_for_a_session_that_built(t *testing.T) {
	const root = "/work/shop"
	// changed is a session that changed the files, given from the root.
	changed := func(files ...string) trend.Did {
		for i, file := range files {
			files[i] = root + "/" + file
		}
		return trend.Did{Files: files}
	}
	tests := []struct {
		name string
		did  trend.Did
		want string
	}{
		{name: "ran an implementer", did: ran("bjornstack:implementer", false), want: "build"},
		{name: "ran a builder", did: ran("bjornstack:builder", false), want: "build"},
		{name: "ran a worker and committed", did: ran("workflow:worker", true), want: "build"},
		{name: "ran a worker", did: ran("workflow:worker", false), want: "other"},
		{name: "committed", did: trend.Did{Committed: true}, want: "build"},
		{name: "changed three files", did: changed("a.go", "b.go", "c.go"), want: "build"},
		{name: "changed two files", did: changed("a.go", "b.go"), want: "other"},
		{name: "changed one file three times", did: changed("a.go", "a.go", "./a.go"), want: "other"},
		{name: "changed three notes", did: changed("a.md", "b.md", "c.md"), want: "other"},
		{name: "changed three files outside the project", did: changed("../x/a.json", "../x/b.json", "../shop-2/c.json"), want: "other"},
		{name: "changed three files in tmp", did: changed("tmp/a.py", "tmp/b.py", "tmp/sub/c.py"), want: "other"},
		{name: "changed three files in a folder of tmp", did: changed("tmp/sub/a.py", "tmp/sub/b.py", "tmp/sub/c.py"), want: "other"},
		{name: "changed three files in a tmp below the top", did: changed("x/tmp/a.py", "x/tmp/b.py", "x/tmp/c.py"), want: "build"},
		{name: "changed three files in a worktree",
			did:  changed(".claude/worktrees/w/a.go", ".claude/worktrees/w/b.go", ".claude/worktrees/w/c.go"),
			want: "build"},
		{name: "changed three files in a worktree's tmp",
			did:  changed(".claude/worktrees/w/tmp/a.py", ".claude/worktrees/w/tmp/b.py", ".claude/worktrees/w/tmp/c.py"),
			want: "other"},
		{name: "loaded a skill that defines and ran an implementer",
			did:  trend.Did{Skills: []string{"review-reports"}, Roles: []string{"bjornstack:implementer"}},
			want: "both"},
		{name: "loaded a skill that defines and committed",
			did: trend.Did{Skills: []string{"story-definition-v2"}, Committed: true}, want: "define"},
		{name: "loaded a skill that defines, ran a worker and committed",
			did:  trend.Did{Skills: []string{"review-reports"}, Roles: []string{"worker"}, Committed: true},
			want: "both"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := trend.PurposeOf(root, tt.did)

			require.Equal(t, tt.want, got, "expected the purpose")
		})
	}
}
