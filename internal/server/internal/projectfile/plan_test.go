package projectfile_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server/internal/projectfile"
)

func TestPlanPath_names_the_relative_path_and_the_area_of_a_path_or_refuses_it(t *testing.T) {
	const project = "/work/shop"
	long := strings.Repeat("a", 4096)
	cases := []struct {
		name    string
		path    string
		want    projectfile.Plan
		refusal *projectfile.Refusal
	}{
		{"a relative path is in the project", "web/cart.go", projectfile.Plan{Rel: "web/cart.go", Area: "project"}, nil},
		{"an absolute path under the project becomes relative", "/work/shop/web/cart.go", projectfile.Plan{Rel: "web/cart.go", Area: "project"}, nil},
		{"a leading dot part is cleaned away", "./web/cart.go", projectfile.Plan{Rel: "web/cart.go", Area: "project"}, nil},
		{"a doubled slash is cleaned away", "web//cart.go", projectfile.Plan{Rel: "web/cart.go", Area: "project"}, nil},
		{"a dotdot that stays inside is cleaned away", "a/../b.go", projectfile.Plan{Rel: "b.go", Area: "project"}, nil},
		{"a path of 4096 bytes is accepted", long, projectfile.Plan{Rel: long, Area: "project"}, nil},
		{"a dotdot into tmp is the scratch area", "web/../tmp/a.md", projectfile.Plan{Rel: "tmp/a.md", Area: "scratch"}, nil},
		{"a dotdot out of tmp is the project area", "tmp/../.env", projectfile.Plan{Rel: ".env", Area: "project"}, nil},
		{"a file under tmp is the scratch area", "tmp/story.md", projectfile.Plan{Rel: "tmp/story.md", Area: "scratch"}, nil},
		{"an absolute file under tmp is the scratch area", "/work/shop/tmp/story.md", projectfile.Plan{Rel: "tmp/story.md", Area: "scratch"}, nil},
		{"a dot inside a name under tmp is not a dotted part", "tmp/a.b/c.txt", projectfile.Plan{Rel: "tmp/a.b/c.txt", Area: "scratch"}, nil},
		{"a dotted file under tmp is dotted", "tmp/.a", projectfile.Plan{Rel: "tmp/.a", Area: "scratch", Dotted: true}, nil},
		{"a dotted folder under tmp is dotted", "tmp/x/.cache/a.txt", projectfile.Plan{Rel: "tmp/x/.cache/a.txt", Area: "scratch", Dotted: true}, nil},
		{"tmp itself is the project area", "tmp", projectfile.Plan{Rel: "tmp", Area: "project"}, nil},
		{"a folder that only starts with tmp is the project area", "tmpx/a.md", projectfile.Plan{Rel: "tmpx/a.md", Area: "project"}, nil},
		{"a file under .dispatch is the scratch area", ".dispatch/ledger.md", projectfile.Plan{Rel: ".dispatch/ledger.md", Area: "scratch"}, nil},
		{"an absolute file under .dispatch is the scratch area", "/work/shop/.dispatch/dk-1/ledger.md", projectfile.Plan{Rel: ".dispatch/dk-1/ledger.md", Area: "scratch"}, nil},
		{"a dot inside a name under .dispatch is not a dotted part", ".dispatch/a.b/c.txt", projectfile.Plan{Rel: ".dispatch/a.b/c.txt", Area: "scratch"}, nil},
		{"a dotted file under .dispatch is dotted", ".dispatch/dk-1/.env", projectfile.Plan{Rel: ".dispatch/dk-1/.env", Area: "scratch", Dotted: true}, nil},
		{"a dotted folder under .dispatch is dotted", ".dispatch/.cache/a.txt", projectfile.Plan{Rel: ".dispatch/.cache/a.txt", Area: "scratch", Dotted: true}, nil},
		{".dispatch itself is the project area", ".dispatch", projectfile.Plan{Rel: ".dispatch", Area: "project"}, nil},
		{"a folder that only starts with .dispatch is the project area", ".dispatched/a.md", projectfile.Plan{Rel: ".dispatched/a.md", Area: "project"}, nil},
		{"a .dispatch folder below the top of the project is the project area", "web/.dispatch/a.md", projectfile.Plan{Rel: "web/.dispatch/a.md", Area: "project"}, nil},
		{"a file of a worktree is the worktree area", ".claude/worktrees/w/web/new.go", projectfile.Plan{Rel: ".claude/worktrees/w/web/new.go", Area: "worktree", Worktree: "w"}, nil},
		{"a dotted file of a worktree is not dotted", ".claude/worktrees/w/.env", projectfile.Plan{Rel: ".claude/worktrees/w/.env", Area: "worktree", Worktree: "w"}, nil},
		{"the worktree folder itself is the project area", ".claude/worktrees/w", projectfile.Plan{Rel: ".claude/worktrees/w", Area: "project"}, nil},
		{"another folder of .claude is the project area", ".claude/other/a.md", projectfile.Plan{Rel: ".claude/other/a.md", Area: "project"}, nil},
		{"an empty path is not a file path", "", projectfile.Plan{}, &projectfile.Refusal{Status: 400, Text: "path is not a file path"}},
		{"a path of 4097 bytes is not a file path", long + "a", projectfile.Plan{}, &projectfile.Refusal{Status: 400, Text: "path is not a file path"}},
		{"a path holding a NUL is not a file path", "a\x00b.go", projectfile.Plan{}, &projectfile.Refusal{Status: 400, Text: "path is not a file path"}},
		{"a dotdot that climbs out is outside", "../x", projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "../x is outside /work/shop"}},
		{"a dotdot that climbs out after a part is outside", "a/../../x", projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "a/../../x is outside /work/shop"}},
		{"a dotdot after the project is outside", "/work/shop/../x", projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "/work/shop/../x is outside /work/shop"}},
		{"an absolute path elsewhere is outside", "/etc/hosts", projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "/etc/hosts is outside /work/shop"}},
		{"the project itself is outside", "/work/shop", projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "/work/shop is outside /work/shop"}},
		{"a sibling whose name starts with the project's is outside", "/work/shopping/a.go", projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "/work/shopping/a.go is outside /work/shop"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, refusal := projectfile.PlanPath(project, c.path)

			require.Equal(t, c.refusal, refusal, "expected the refusal")
			require.Equal(t, c.want, got, "expected the plan")
		})
	}
}

func TestReadable_plans_a_path_or_refuses_the_session_the_project_or_the_path(t *testing.T) {
	cases := []struct {
		name    string
		project string
		path    string
		runs    bool
		want    projectfile.Plan
		refusal *projectfile.Refusal
	}{
		{"a path in the project of a session that runs there is planned", "/work/shop", "tmp/story.md", true, projectfile.Plan{Rel: "tmp/story.md", Area: "scratch"}, nil},
		{"a session that does not run in the project is refused", "/work/shop", "web/cart.go", false, projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "s1 is not running in /work/shop"}},
		{"the project / is refused", "/", "etc/hosts", true, projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "/ is not a project docket reads files from"}},
		{"a path outside the project is refused", "/work/shop", "../x", true, projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "../x is outside /work/shop"}},
		{"a session that does not run in the project / is refused as not running", "/", "etc/hosts", false, projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "s1 is not running in /"}},
		{"a session that does not run in the project of a path outside it is refused as not running", "/work/shop", "../x", false, projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "s1 is not running in /work/shop"}},
		{"a path outside the project / is refused for the project", "/", "../x", true, projectfile.Plan{}, &projectfile.Refusal{Status: 403, Text: "/ is not a project docket reads files from"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, refusal := projectfile.Readable("s1", c.project, c.path, c.runs)

			require.Equal(t, c.refusal, refusal, "expected the refusal")
			require.Equal(t, c.want, got, "expected the plan")
		})
	}
}
