package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

const (
	outcomeLanded = "landed"
	outcomeFailed = "failed"
)

// outcome is what came of one branch in one run.
type outcome struct {
	Outcome string `json:"outcome"`
	Branch  string `json:"branch"`
	Commit  string `json:"commit,omitempty"`
	Onto    string `json:"onto,omitempty"`
	Log     string `json:"log,omitempty"`
	Tests   int    `json:"tests"`
}

// verdict is what the checks said of a tree: whether they passed, the log of
// what they wrote and how many times they were started.
type verdict struct {
	passed bool
	log    string
	runs   int
}

// checkFunc runs the checks of the tree, with a new log in the folder logs.
type checkFunc func(tree, logs string) (verdict, error)

// places is where one run works: the repository's main checkout, the worktree
// the run makes and removes, and the folder of logs, which stays.
type places struct {
	main string
	tree string
	logs string
}

// land puts the branch of the repository holding the folder repo on main, when
// check passes on the branch's commit rebased onto main. The branch itself is
// not changed. A branch whose checks fail is an outcome and no error. A
// worktree that cannot be removed after another error is written to warn.
func land(git gitFunc, check checkFunc, cacheDir, repo, branch string, warn io.Writer) (outcome, error) {
	at, err := findPlaces(git, cacheDir, repo)
	if err != nil {
		return outcome{}, err
	}
	commit, err := branchCommit(git, at.main, branch)
	if err != nil {
		return outcome{}, err
	}
	onto, err := branchCommit(git, at.main, "main")
	if err != nil {
		return outcome{}, err
	}
	if err := addWorktree(git, at, commit, warn); err != nil {
		return outcome{}, err
	}
	tested, got, err := tryOnto(git, check, at, onto)
	if err != nil {
		removeAfterFailure(git, at, warn)
		return outcome{}, fmt.Errorf("try %s at %s on main at %s: %w", branch, commit, onto, err)
	}
	if err := removeWorktree(git, at); err != nil {
		return outcome{}, err
	}
	if !got.passed {
		return outcome{Outcome: outcomeFailed, Branch: branch, Onto: onto, Log: got.log, Tests: got.runs}, nil
	}
	if err := moveMain(git, at.main, tested); err != nil {
		return outcome{}, err
	}
	return outcome{Outcome: outcomeLanded, Branch: branch, Commit: tested, Tests: got.runs}, nil
}

// moveMain fast-forwards main in the main checkout to the commit tested. git
// merge moves whatever is checked out, so it reads first that this is main, and
// reads main afterwards to see that it is there: git merge can succeed and
// leave it.
func moveMain(git gitFunc, checkout, tested string) error {
	head, err := git(checkout, "rev-parse", "--symbolic-full-name", "HEAD")
	if err != nil {
		return fmt.Errorf("read what %s has checked out: %w", checkout, err)
	}
	if err := checkMainOut(checkout, strings.TrimSuffix(string(head), "\n")); err != nil {
		return err
	}
	if _, err := git(checkout, "merge", "--ff-only", "--no-overwrite-ignore", "--quiet", tested); err != nil {
		return fmt.Errorf("move main in %s to %s: %w", checkout, tested, err)
	}
	now, err := branchCommit(git, checkout, "main")
	if err != nil {
		return fmt.Errorf("see that main moved to %s: %w", tested, err)
	}
	return checkMainAt(now, tested)
}

// checkMainOut refuses a main checkout that does not have main out. head is
// the full name of what it has out, which is HEAD when that is no branch.
func checkMainOut(checkout, head string) error {
	switch head {
	case "refs/heads/main":
		return nil
	case "HEAD":
		return fmt.Errorf("%s has no branch checked out", checkout)
	}
	return fmt.Errorf("%s has %s checked out, not main", checkout, strings.TrimPrefix(head, "refs/heads/"))
}

func checkMainAt(now, tested string) error {
	if now != tested {
		return fmt.Errorf("main is at %s after the merge, not at the tested commit %s", now, tested)
	}
	return nil
}

// findPlaces asks git where the repository holding the folder repo is, and
// places the run's own folder below cacheDir.
func findPlaces(git gitFunc, cacheDir, repo string) (places, error) {
	out, err := git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return places{}, fmt.Errorf("find the repository of %s: %w", repo, err)
	}
	named := strings.TrimSuffix(string(out), "\n")
	common, err := filepath.EvalSymlinks(named)
	if err != nil {
		return places{}, fmt.Errorf("find the real path of %s: %w", named, err)
	}
	list, err := git(repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return places{}, fmt.Errorf("list the worktrees of %s: %w", repo, err)
	}
	checkout, err := firstWorktree(string(list))
	if err != nil {
		return places{}, fmt.Errorf("find the main checkout of %s: %w", repo, err)
	}
	return placesFor(cacheDir, checkout, common), nil
}

// firstWorktree is the folder of the first entry of git's worktree list, which
// is the main checkout.
func firstWorktree(list string) (string, error) {
	first, _, _ := strings.Cut(list, "\x00")
	folder, found := strings.CutPrefix(first, "worktree ")
	if !found {
		return "", fmt.Errorf("expected a worktree first in git's list, got %q", first)
	}
	return folder, nil
}

// placesFor names the run's own folder for the main checkout, told apart from
// others of the same name by the git common folder.
func placesFor(cacheDir, checkout, common string) places {
	sum := sha256.Sum256([]byte(common))
	work := filepath.Join(cacheDir, "land-branches", filepath.Base(checkout)+"-"+hex.EncodeToString(sum[:])[:8])
	return places{main: checkout, tree: filepath.Join(work, "tree"), logs: filepath.Join(work, "logs")}
}

func branchCommit(git gitFunc, checkout, branch string) (string, error) {
	out, err := git(checkout, "show-ref", "--verify", "--hash", "refs/heads/"+branch)
	if err != nil {
		return "", fmt.Errorf("read the branch %s in %s: %w", branch, checkout, err)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// addWorktree makes the run's worktree, detached at commit. A tree folder that
// a failed add made is removed again; one that was there before is left.
func addWorktree(git gitFunc, at places, commit string, warn io.Writer) error {
	before, err := exists(at.tree)
	if err != nil {
		return err
	}
	_, addErr := git(at.main, "worktree", "add", "--quiet", "--detach", at.tree, commit)
	if addErr == nil {
		return nil
	}
	removeIfMade(git, at, before, warn)
	return fmt.Errorf("add a worktree %s at %s: %w", at.tree, commit, addErr)
}

func removeIfMade(git gitFunc, at places, before bool, warn io.Writer) {
	if before {
		return
	}
	after, err := exists(at.tree)
	if err != nil {
		writeWarning(warn, err)
		return
	}
	if after {
		removeAfterFailure(git, at, warn)
	}
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", path, err)
	}
	return true, nil
}

// tryOnto rebases the worktree's commit onto the commit onto and runs check on
// the result, which it returns with check's verdict.
func tryOnto(git gitFunc, check checkFunc, at places, onto string) (string, verdict, error) {
	if _, err := git(at.tree, "rebase", "--quiet", "--no-update-refs", "--no-rebase-merges", "--reapply-cherry-picks", "--empty=drop", onto); err != nil {
		return "", verdict{}, fmt.Errorf("rebase in %s: %w", at.tree, err)
	}
	out, err := git(at.tree, "rev-parse", "HEAD")
	if err != nil {
		return "", verdict{}, fmt.Errorf("read the rebased commit in %s: %w", at.tree, err)
	}
	got, err := check(at.tree, at.logs)
	if err != nil {
		return "", verdict{}, fmt.Errorf("check %s: %w", at.tree, err)
	}
	return strings.TrimSuffix(string(out), "\n"), got, nil
}

func removeWorktree(git gitFunc, at places) error {
	if _, err := git(at.main, "worktree", "remove", "--force", at.tree); err != nil {
		return fmt.Errorf("remove the worktree %s: %w", at.tree, err)
	}
	return nil
}

// removeAfterFailure removes the worktree on the way out of a failed step,
// whose error is the one to report, so a failure here is only a warning.
func removeAfterFailure(git gitFunc, at places, warn io.Writer) {
	if err := removeWorktree(git, at); err != nil {
		writeWarning(warn, err)
	}
}

func writeWarning(warn io.Writer, warning error) {
	slog.New(slog.NewTextHandler(warn, nil)).Warn("land-branches: could not clean up", "error", warning)
}
