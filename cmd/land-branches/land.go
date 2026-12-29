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
	outcomeLanded   = "landed"
	outcomeFailed   = "failed"
	outcomeConflict = "conflict"
)

// refusal is why a branch cannot be tried. Nothing has been made or run.
type refusal string

func (r refusal) Error() string { return string(r) }

// outcome is what came of one branch in one run.
type outcome struct {
	Outcome string   `json:"outcome"`
	Branch  string   `json:"branch"`
	Commit  string   `json:"commit,omitempty"`
	Onto    string   `json:"onto,omitempty"`
	Log     string   `json:"log,omitempty"`
	Files   []string `json:"files,omitempty"` // those in conflict
	Tests   int      `json:"tests"`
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
// not changed. A branch that conflicts with main or whose checks fail is an
// outcome and no error. A branch that cannot be tried is a refusal. A worktree
// that cannot be removed after another error is written to warn.
func land(git gitFunc, check checkFunc, cacheDir, repo, branch string, warn io.Writer) (outcome, error) {
	at, err := findPlaces(git, cacheDir, repo)
	if err != nil {
		return outcome{}, err
	}
	commit, onto, err := findCommits(git, at.main, branch)
	if err != nil {
		return outcome{}, err
	}
	if err := addWorktree(git, at, commit, warn); err != nil {
		return outcome{}, err
	}
	attempted, err := tryOnto(git, check, at, onto)
	if err != nil {
		removeAfterFailure(git, at, warn)
		// The reason stays alone on the last line.
		return outcome{}, fmt.Errorf("try %s at %s on main at %s:\n%w", branch, commit, onto, err)
	}
	if err := removeWorktree(git, at); err != nil {
		return outcome{}, err
	}
	if got, stays := notLanded(branch, onto, attempted); stays {
		return got, nil
	}
	if err := moveMain(git, at.main, attempted.commit); err != nil {
		return outcome{}, err
	}
	return outcome{Outcome: outcomeLanded, Branch: branch, Commit: attempted.commit, Tests: attempted.verdict.runs}, nil
}

// notLanded is the outcome of a try that leaves main where it is, and whether
// the try is such a one.
func notLanded(branch, onto string, attempted trial) (outcome, bool) {
	if len(attempted.conflicts) > 0 {
		return outcome{Outcome: outcomeConflict, Branch: branch, Onto: onto, Files: attempted.conflicts}, true
	}
	if !attempted.verdict.passed {
		return outcome{Outcome: outcomeFailed, Branch: branch, Onto: onto, Log: attempted.verdict.log, Tests: attempted.verdict.runs}, true
	}
	return outcome{}, false
}

// findCommits reads the commits of the branch and of main, and refuses a branch
// that cannot be tried.
func findCommits(git gitFunc, checkout, branch string) (commit, onto string, err error) {
	if branch == "main" {
		return "", "", refusal("main cannot be landed on main")
	}
	commit, err = askedCommit(git, checkout, branch)
	if err != nil {
		return "", "", err
	}
	head, err := checkedOut(git, checkout)
	if err != nil {
		return "", "", err
	}
	if err := checkMainOut(checkout, head); err != nil {
		return "", "", refusal(err.Error())
	}
	onto, err = branchCommit(git, checkout, "main")
	if err != nil {
		return "", "", err
	}
	if err := checkHasScript(git, checkout, onto); err != nil {
		return "", "", err
	}
	return commit, onto, nil
}

// askedCommit is the commit of the branch, and a refusal when there is none.
// for-each-ref also lists the branches below the name, so only the name's own
// line counts.
func askedCommit(git gitFunc, checkout, branch string) (string, error) {
	ref := "refs/heads/" + branch
	out, err := git(checkout, "for-each-ref", "--format=%(objectname) %(refname)", ref)
	if err != nil {
		return "", fmt.Errorf("look for the branch %s in %s: %w", branch, checkout, err)
	}
	commit, found := commitOf(string(out), ref)
	if !found {
		return "", refusal("there is no branch " + branch)
	}
	return commit, nil
}

// commitOf is the commit of ref in lines of a commit and a ref each.
func commitOf(list, ref string) (string, bool) {
	for line := range strings.Lines(list) {
		commit, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if name == ref {
			return commit, true
		}
	}
	return "", false
}

// checkHasScript refuses a commit of main that has no file script/test.
func checkHasScript(git gitFunc, checkout, onto string) error {
	out, err := git(checkout, "ls-tree", "--format=%(objecttype)", onto, "--", "script/test")
	if err != nil {
		return fmt.Errorf("look for script/test at %s in %s: %w", onto, checkout, err)
	}
	if strings.TrimSuffix(string(out), "\n") != "blob" {
		return refusal("main has no script/test")
	}
	return nil
}

// checkedOut is the full name of what the checkout has out.
func checkedOut(git gitFunc, checkout string) (string, error) {
	head, err := git(checkout, "rev-parse", "--symbolic-full-name", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read what %s has checked out: %w", checkout, err)
	}
	return strings.TrimSuffix(string(head), "\n"), nil
}

// moveMain fast-forwards main in the main checkout to the commit tested. git
// merge moves whatever is checked out, so it reads first that this is main, and
// reads main afterwards to see that it is there: git merge can succeed and
// leave it.
func moveMain(git gitFunc, checkout, tested string) error {
	head, err := checkedOut(git, checkout)
	if err != nil {
		return err
	}
	if err := checkMainOut(checkout, head); err != nil {
		return err
	}
	if _, err := git(checkout, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--quiet", tested); err != nil {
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
		return places{}, noRepository(repo, err)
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

// noRepository says why git found no repository for the folder repo: a refusal
// when the folder is in none, else git's failure.
func noRepository(repo string, failed error) error {
	if !errors.Is(failed, errNotRepository) {
		return fmt.Errorf("find the repository of %s: %w", repo, failed)
	}
	folder, err := filepath.Abs(repo)
	if err != nil {
		return fmt.Errorf("find the full path of %s: %w", repo, err)
	}
	return refusal(folder + " is not in a git repository")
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

// trial is what came of trying a commit on main: the files in conflict, or else
// the rebased commit and what the checks said of it.
type trial struct {
	conflicts []string
	commit    string
	verdict   verdict
}

// tryOnto rebases the worktree's commit onto the commit onto and runs check on
// the result, unless there is a conflict or the main checkout has uncommitted
// work that landing the result would overwrite.
func tryOnto(git gitFunc, check checkFunc, at places, onto string) (trial, error) {
	conflicts, err := rebaseOnto(git, at.tree, onto)
	if err != nil || len(conflicts) > 0 {
		return trial{conflicts: conflicts}, err
	}
	out, err := git(at.tree, "rev-parse", "HEAD")
	if err != nil {
		return trial{}, fmt.Errorf("read the rebased commit in %s: %w", at.tree, err)
	}
	commit := strings.TrimSuffix(string(out), "\n")
	if err := checkCommitted(git, at, onto, commit); err != nil {
		return trial{}, err
	}
	got, err := check(at.tree, at.logs)
	if err != nil {
		return trial{}, fmt.Errorf("check %s: %w", at.tree, err)
	}
	return trial{commit: commit, verdict: got}, nil
}

// rebaseOnto rebases what the worktree tree has out onto the commit onto. A
// rebase that stops at a conflict returns the files in conflict and no error.
func rebaseOnto(git gitFunc, tree, onto string) ([]string, error) {
	_, rebaseErr := git(tree, "rebase", "--quiet", "--no-update-refs", "--no-rebase-merges", "--no-rerere-autoupdate", "--reapply-cherry-picks", "--empty=drop", onto)
	if rebaseErr == nil {
		return nil, nil
	}
	out, err := git(tree, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, errors.Join(rebaseErr, fmt.Errorf("list the files in conflict in %s: %w", tree, err))
	}
	files := nulList(out)
	if len(files) == 0 {
		return nil, fmt.Errorf("rebase in %s: %w", tree, rebaseErr)
	}
	return files, nil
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
