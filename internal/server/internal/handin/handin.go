// Package handin is what keeps a branch handed in from being landed, as far as
// git can tell at the hand-in: its reasons, their words and their order. The
// queue's own reason is internal/merge's, and what git is asked internal/git's.
package handin

import (
	"context"
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
)

// Git looks up, in the repository that a folder is in, what a hand-in is judged
// by.
type Git interface {
	// MainCheckout is false when dir is in no git repository.
	MainCheckout(ctx context.Context, dir string) (string, bool, error)
	// BranchCommit is false when there is no such branch.
	BranchCommit(ctx context.Context, dir, branch string) (string, bool, error)
	MainHasScript(ctx context.Context, dir string) (bool, error)
	// MergeCommit is empty when commit has no merge commit that main has not.
	MergeCommit(ctx context.Context, dir, commit string) (string, error)
}

// Read returns the branch handed in from dir: the main checkout of its
// repository, its name and its commit. It fails with a log.Invalid refusal that
// says why, the first that applies, or with a lookup's error unchanged.
func Read(ctx context.Context, git Git, dir, branch string) (logline.MergeRequested, error) {
	var none logline.MergeRequested
	if strings.TrimSpace(branch) == "" {
		return none, log.Refuse(log.Invalid, "branch must not be blank")
	}
	main, found, err := git.MainCheckout(ctx, dir)
	if err != nil {
		return none, err
	}
	if !found {
		return none, log.Refuse(log.Invalid, "%s is not in a git repository", dir)
	}
	commit, found, err := git.BranchCommit(ctx, main, branch)
	if err != nil {
		return none, err
	}
	if !found {
		return none, log.Refuse(log.Invalid, "there is no branch %s", branch)
	}
	if branch == "main" {
		return none, log.Refuse(log.Invalid, "main cannot be landed on main")
	}
	hasScript, err := git.MainHasScript(ctx, main)
	if err != nil {
		return none, err
	}
	if !hasScript {
		return none, log.Refuse(log.Invalid, "main has no script/test")
	}
	merge, err := git.MergeCommit(ctx, main, commit)
	if err != nil {
		return none, err
	}
	if merge != "" {
		return none, log.Refuse(log.Invalid, "%s has a merge commit, %.8s. Rebase it on main without losing what that commit changed", branch, merge)
	}
	return logline.MergeRequested{Project: main, Branch: branch, Commit: commit}, nil
}
