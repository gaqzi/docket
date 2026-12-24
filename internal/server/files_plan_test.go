package server_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

func TestPlanFilePath_names_the_relative_path_and_the_area_of_a_path_or_refuses_it(t *testing.T) {
	const project = "/work/shop"
	long := strings.Repeat("a", 4096)
	cases := []struct {
		name    string
		path    string
		want    server.FilePlan
		refusal *server.FileRefusal
	}{
		{"a relative path is in the project", "web/cart.go", server.FilePlan{Rel: "web/cart.go", Area: "project"}, nil},
		{"an absolute path under the project becomes relative", "/work/shop/web/cart.go", server.FilePlan{Rel: "web/cart.go", Area: "project"}, nil},
		{"a leading dot part is cleaned away", "./web/cart.go", server.FilePlan{Rel: "web/cart.go", Area: "project"}, nil},
		{"a doubled slash is cleaned away", "web//cart.go", server.FilePlan{Rel: "web/cart.go", Area: "project"}, nil},
		{"a dotdot that stays inside is cleaned away", "a/../b.go", server.FilePlan{Rel: "b.go", Area: "project"}, nil},
		{"a path of 4096 bytes is accepted", long, server.FilePlan{Rel: long, Area: "project"}, nil},
		{"a dotdot into tmp is the scratch area", "web/../tmp/a.md", server.FilePlan{Rel: "tmp/a.md", Area: "scratch"}, nil},
		{"a dotdot out of tmp is the project area", "tmp/../.env", server.FilePlan{Rel: ".env", Area: "project"}, nil},
		{"a file under tmp is the scratch area", "tmp/story.md", server.FilePlan{Rel: "tmp/story.md", Area: "scratch"}, nil},
		{"an absolute file under tmp is the scratch area", "/work/shop/tmp/story.md", server.FilePlan{Rel: "tmp/story.md", Area: "scratch"}, nil},
		{"a dot inside a name under tmp is not a dotted part", "tmp/a.b/c.txt", server.FilePlan{Rel: "tmp/a.b/c.txt", Area: "scratch"}, nil},
		{"a dotted file under tmp is dotted", "tmp/.a", server.FilePlan{Rel: "tmp/.a", Area: "scratch", Dotted: true}, nil},
		{"a dotted folder under tmp is dotted", "tmp/x/.cache/a.txt", server.FilePlan{Rel: "tmp/x/.cache/a.txt", Area: "scratch", Dotted: true}, nil},
		{"tmp itself is the project area", "tmp", server.FilePlan{Rel: "tmp", Area: "project"}, nil},
		{"a folder that only starts with tmp is the project area", "tmpx/a.md", server.FilePlan{Rel: "tmpx/a.md", Area: "project"}, nil},
		{"a file under .dispatch is the scratch area", ".dispatch/ledger.md", server.FilePlan{Rel: ".dispatch/ledger.md", Area: "scratch"}, nil},
		{"an absolute file under .dispatch is the scratch area", "/work/shop/.dispatch/dk-1/ledger.md", server.FilePlan{Rel: ".dispatch/dk-1/ledger.md", Area: "scratch"}, nil},
		{"a dot inside a name under .dispatch is not a dotted part", ".dispatch/a.b/c.txt", server.FilePlan{Rel: ".dispatch/a.b/c.txt", Area: "scratch"}, nil},
		{"a dotted file under .dispatch is dotted", ".dispatch/dk-1/.env", server.FilePlan{Rel: ".dispatch/dk-1/.env", Area: "scratch", Dotted: true}, nil},
		{"a dotted folder under .dispatch is dotted", ".dispatch/.cache/a.txt", server.FilePlan{Rel: ".dispatch/.cache/a.txt", Area: "scratch", Dotted: true}, nil},
		{".dispatch itself is the project area", ".dispatch", server.FilePlan{Rel: ".dispatch", Area: "project"}, nil},
		{"a folder that only starts with .dispatch is the project area", ".dispatched/a.md", server.FilePlan{Rel: ".dispatched/a.md", Area: "project"}, nil},
		{"a .dispatch folder below the top of the project is the project area", "web/.dispatch/a.md", server.FilePlan{Rel: "web/.dispatch/a.md", Area: "project"}, nil},
		{"a file of a worktree is the worktree area", ".claude/worktrees/w/web/new.go", server.FilePlan{Rel: ".claude/worktrees/w/web/new.go", Area: "worktree", Worktree: "w"}, nil},
		{"a dotted file of a worktree is not dotted", ".claude/worktrees/w/.env", server.FilePlan{Rel: ".claude/worktrees/w/.env", Area: "worktree", Worktree: "w"}, nil},
		{"the worktree folder itself is the project area", ".claude/worktrees/w", server.FilePlan{Rel: ".claude/worktrees/w", Area: "project"}, nil},
		{"another folder of .claude is the project area", ".claude/other/a.md", server.FilePlan{Rel: ".claude/other/a.md", Area: "project"}, nil},
		{"an empty path is not a file path", "", server.FilePlan{}, &server.FileRefusal{Status: 400, Text: "path is not a file path"}},
		{"a path of 4097 bytes is not a file path", long + "a", server.FilePlan{}, &server.FileRefusal{Status: 400, Text: "path is not a file path"}},
		{"a path holding a NUL is not a file path", "a\x00b.go", server.FilePlan{}, &server.FileRefusal{Status: 400, Text: "path is not a file path"}},
		{"a dotdot that climbs out is outside", "../x", server.FilePlan{}, &server.FileRefusal{Status: 403, Text: "../x is outside /work/shop"}},
		{"a dotdot that climbs out after a part is outside", "a/../../x", server.FilePlan{}, &server.FileRefusal{Status: 403, Text: "a/../../x is outside /work/shop"}},
		{"a dotdot after the project is outside", "/work/shop/../x", server.FilePlan{}, &server.FileRefusal{Status: 403, Text: "/work/shop/../x is outside /work/shop"}},
		{"an absolute path elsewhere is outside", "/etc/hosts", server.FilePlan{}, &server.FileRefusal{Status: 403, Text: "/etc/hosts is outside /work/shop"}},
		{"the project itself is outside", "/work/shop", server.FilePlan{}, &server.FileRefusal{Status: 403, Text: "/work/shop is outside /work/shop"}},
		{"a sibling whose name starts with the project's is outside", "/work/shopping/a.go", server.FilePlan{}, &server.FileRefusal{Status: 403, Text: "/work/shopping/a.go is outside /work/shop"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, refusal := server.PlanFilePath(project, c.path)

			require.Equal(t, c.refusal, refusal, "expected the refusal")
			require.Equal(t, c.want, got, "expected the plan")
		})
	}
}
