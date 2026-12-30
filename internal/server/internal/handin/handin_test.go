// The reasons a hand-in is refused, in their words and their order. What git
// answers is in internal/git.

package handin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server/internal/handin"
)

// gitStub answers each lookup with what it holds. Its repository has one branch,
// by the name in branch, or none. A lookup of another folder or commit than it
// was set up with fails the test: MainCheckout is of dir, the others of main.
type gitStub struct {
	t                                           *testing.T
	dir, main                                   string
	inRepository, hasScript                     bool
	branch, commit, merge                       string
	checkoutErr, branchErr, scriptErr, mergeErr error
}

// shop is a git on which fonts of /w/shop can be handed in.
func shop() *gitStub {
	return &gitStub{dir: "/w/shop", main: "/w/shop", inRepository: true, branch: "fonts", hasScript: true, commit: "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"}
}

// ofMain fails the test unless dir is the main checkout.
func (g *gitStub) ofMain(lookup, dir string) {
	g.t.Helper()
	if dir != g.main {
		g.t.Errorf("expected %s to be looked up in the main checkout %q, got %q", lookup, g.main, dir)
	}
}

func (g *gitStub) MainCheckout(_ context.Context, dir string) (string, bool, error) {
	g.t.Helper()
	if dir != g.dir {
		g.t.Errorf("expected the main checkout of %q to be looked up, got %q", g.dir, dir)
	}
	return g.main, g.inRepository, g.checkoutErr
}

func (g *gitStub) BranchCommit(_ context.Context, dir, branch string) (string, bool, error) {
	g.t.Helper()
	g.ofMain("the branch", dir)
	return g.commit, branch == g.branch, g.branchErr
}

func (g *gitStub) MainHasScript(_ context.Context, dir string) (bool, error) {
	g.t.Helper()
	g.ofMain("main's script", dir)
	return g.hasScript, g.scriptErr
}

func (g *gitStub) MergeCommit(_ context.Context, dir, commit string) (string, error) {
	g.t.Helper()
	g.ofMain("a merge commit", dir)
	if commit != g.commit {
		g.t.Errorf("expected a merge commit to be looked up of the commit %q, got %q", g.commit, commit)
	}
	return g.merge, g.mergeErr
}

const mergeCommit = "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"

func TestRead_is_the_branch_at_its_commit_for_the_main_checkout(t *testing.T) {
	git := shop()
	git.t, git.dir = t, "/w/shop-fonts/web"

	got, err := handin.Read(t.Context(), git, "/w/shop-fonts/web", "fonts")

	require.NoError(t, err, "expected fonts to be taken")
	require.Equal(t, logline.MergeRequested{Project: "/w/shop", Branch: "fonts", Commit: "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"}, got,
		"expected the main checkout, the branch and its commit")
}

func TestRead_refuses_with_the_first_reason_that_applies(t *testing.T) {
	for _, tc := range []struct {
		name, dir, branch string
		git               gitStub
		want              string
	}{
		{name: "a blank branch, in no repository", dir: "/w/notes", branch: "", git: gitStub{}, want: "branch must not be blank"},
		{name: "a branch of spaces alone", dir: "/w/shop", branch: "  ", git: *shop(), want: "branch must not be blank"},
		{name: "a folder in no repository", dir: "/w/notes", branch: "main", git: gitStub{}, want: "/w/notes is not in a git repository"},
		{name: "no such branch, and main has no script", dir: "/w/shop", branch: "nope",
			git: gitStub{main: "/w/shop", inRepository: true, merge: mergeCommit}, want: "there is no branch nope"},
		{name: "a branch name that is not trimmed", dir: "/w/shop", branch: " fonts",
			git: *shop(), want: "there is no branch  fonts"},
		{name: "main where there is no branch main", dir: "/w/shop", branch: "main",
			git: gitStub{main: "/w/shop", inRepository: true}, want: "there is no branch main"},
		{name: "main, which has no script and a merge commit", dir: "/w/shop", branch: "main",
			git: gitStub{main: "/w/shop", inRepository: true, branch: "main", merge: mergeCommit}, want: "main cannot be landed on main"},
		{name: "no script on main, and a merge commit", dir: "/w/shop", branch: "fonts",
			git: gitStub{main: "/w/shop", inRepository: true, branch: "fonts", merge: mergeCommit}, want: "main has no script/test"},
		{name: "a merge commit", dir: "/w/shop", branch: "fonts",
			git:  gitStub{main: "/w/shop", inRepository: true, branch: "fonts", hasScript: true, merge: mergeCommit},
			want: "fonts has a merge commit, 1a2b3c4d. Rebase it on main without losing what that commit changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.git.t, tc.git.dir = t, tc.dir

			_, err := handin.Read(t.Context(), &tc.git, tc.dir, tc.branch)

			require.Equal(t, &log.RefusalError{Kind: log.Invalid, Text: tc.want}, err, "expected the hand-in refused for this reason")
		})
	}
}

func TestRead_returns_a_failed_lookup_as_it_is(t *testing.T) {
	failed := errors.New("git did not answer in time")
	for _, tc := range []struct {
		name string
		fail func(*gitStub)
	}{
		{name: "of the main checkout", fail: func(g *gitStub) { g.inRepository, g.checkoutErr = false, failed }},
		{name: "of the branch", fail: func(g *gitStub) { g.branch, g.branchErr = "", failed }},
		{name: "of main's script", fail: func(g *gitStub) { g.hasScript, g.scriptErr = false, failed }},
		{name: "of a merge commit", fail: func(g *gitStub) { g.mergeErr = failed }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			git := shop()
			git.t = t
			tc.fail(git)

			_, err := handin.Read(t.Context(), git, "/w/shop", "fonts")

			require.Equal(t, failed, err, "expected the failure, and no refusal")
		})
	}
}
