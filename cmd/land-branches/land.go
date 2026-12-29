package main

import (
	"bytes"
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
// what they wrote and how many times they were started for the try at hand.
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
// check passes on the branch's commit rebased onto main. It tries again for as
// long as it is overtaken, which is when somebody else moves main meanwhile, and
// checks no commit twice. A branch whose work main has already has landed, with
// main's commit and no check. The branch itself is not changed. A branch that
// conflicts with main or whose checks fail is an outcome and no error. A branch
// that cannot be tried is a refusal, as is one with a merge commit that main
// does not have, whether or not main has its work; one that main no longer has
// when a try is begun again, because main was moved back past it, stops the run
// with that reason, as no refusal. A worktree that cannot be removed after
// another error, or once the branch has landed, is written to warn.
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
	got, err := tryUntilSettled(git, check, at, branch, commit, onto)
	if err != nil {
		removeOrWarn(git, at, warn)
		return outcome{}, err
	}
	if got.Outcome == outcomeLanded {
		removeOrWarn(git, at, warn)
		return got, nil
	}
	if err := removeWorktree(git, at); err != nil {
		return outcome{}, err
	}
	return got, nil
}

// record is what a run has tried: the commit made on each commit of main, and
// the verdict of each commit checked.
type record struct {
	made     map[string]string  // by the commit of main it was made on
	verdicts map[string]verdict // by the commit checked, with no runs to count
}

// tryUntilSettled tries the branch's commit on main, first on the commit onto,
// and again for as long as it is overtaken. The outcome counts the checks of
// every try.
func tryUntilSettled(git gitFunc, check checkFunc, at places, branch, commit, onto string) (outcome, error) {
	tests := 0
	seen := record{made: map[string]string{}, verdicts: map[string]verdict{}}
	for {
		got, overtaken, err := tryRound(git, check, at, branch, commit, onto, seen)
		if err != nil {
			// The reason stays alone on the last line.
			return outcome{}, fmt.Errorf("try %s at %s on main at %s:\n%w", branch, commit, onto, err)
		}
		tests += got.Tests
		if !overtaken {
			got.Tests = tests
			return got, nil
		}
		onto, err = startAnew(git, at, branch, commit)
		if err != nil {
			return outcome{}, fmt.Errorf("try %s at %s again:\n%w", branch, commit, err)
		}
	}
}

// tryRound tries the branch on main at the commit onto, once. The worktree has
// the branch's commit, commit, out.
// The outcome counts this try's checks. When the try was overtaken, somebody
// else having moved main from onto, that count is all the outcome holds and the
// branch is to be tried again.
func tryRound(git gitFunc, check checkFunc, at places, branch, commit, onto string, seen record) (got outcome, overtaken bool, err error) {
	attempted, err := tryOnto(git, check, at, onto, commit, seen)
	if err != nil {
		return outcome{}, false, err
	}
	got, overtaken, err = settle(git, at, branch, onto, attempted)
	if err != nil {
		return outcome{}, false, err
	}
	got.Tests = attempted.verdict.runs
	return got, overtaken, nil
}

// settle does with a try on main at onto what it calls for, and returns what
// came of the branch, unless the try was overtaken. Only a conflict stands
// without a look at main: a branch whose work the commit onto has, has landed
// only while main is still there.
func settle(git gitFunc, at places, branch, onto string, attempted trial) (got outcome, overtaken bool, err error) {
	got, stays := notLanded(branch, onto, attempted)
	if len(attempted.conflicts) == 0 {
		overtaken, err = isOvertaken(git, at.main, onto)
	}
	if err != nil || overtaken {
		return outcome{}, overtaken, err
	}
	if attempted.commit == onto {
		return landedAt(branch, onto), false, nil
	}
	if stays {
		return got, false, nil
	}
	overtaken, err = putOnMain(git, at, onto, attempted.commit)
	if err != nil || overtaken {
		return outcome{}, overtaken, err
	}
	return landedAt(branch, attempted.commit), false, nil
}

// landedAt is the outcome of a branch whose work main has at commit.
func landedAt(branch, commit string) outcome {
	return outcome{Outcome: outcomeLanded, Branch: branch, Commit: commit}
}

// notLanded is the outcome of a try that leaves main where it is, and whether
// the try is such a one.
func notLanded(branch, onto string, attempted trial) (outcome, bool) {
	if len(attempted.conflicts) > 0 {
		return outcome{Outcome: outcomeConflict, Branch: branch, Onto: onto, Files: attempted.conflicts}, true
	}
	if !attempted.verdict.passed {
		return outcome{Outcome: outcomeFailed, Branch: branch, Onto: onto, Log: attempted.verdict.log}, true
	}
	return outcome{}, false
}

// isOvertaken says whether main is no longer at the commit onto.
func isOvertaken(git gitFunc, checkout, onto string) (bool, error) {
	now, err := branchCommit(git, checkout, "main")
	if err != nil {
		return false, err
	}
	return now != onto, nil
}

// startAnew readies the next try: it returns the commit main is at now, with
// the worktree back at the branch's commit. It fails when the branch has a merge
// commit that this main does not have, which the next rebase would leave out.
func startAnew(git gitFunc, at places, branch, commit string) (string, error) {
	if err := checkStillOnMain(git, at.main); err != nil {
		return "", err
	}
	onto, err := branchCommit(git, at.main, "main")
	if err != nil {
		return "", err
	}
	merge, err := newestMergeCommit(git, at.main, commit, onto)
	if err != nil {
		return "", err
	}
	if err := checkNoMergeCommit(branch, merge); err != nil {
		return "", err
	}
	if err := resetWorktree(git, at.tree, commit); err != nil {
		return "", err
	}
	return onto, nil
}

// resetWorktree checks out commit in the worktree tree, detached, and leaves
// nothing else there but the files git ignores.
func resetWorktree(git gitFunc, tree, commit string) error {
	for _, args := range [][]string{
		{"reset", "--quiet", "--hard", "--no-recurse-submodules"},
		{"clean", "--quiet", "-d", "--force", "--force"},
		{"checkout", "--quiet", "--detach", "--no-recurse-submodules", commit},
	} {
		if _, err := git(tree, args...); err != nil {
			return fmt.Errorf("%s the worktree %s for %s: %w", args[0], tree, commit, err)
		}
	}
	return nil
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
	merge, err := newestMergeCommit(git, checkout, commit, onto)
	if err != nil {
		return "", "", err
	}
	if err := checkNoMergeCommit(branch, merge); err != nil {
		return "", "", refusal(err.Error())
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

// newestMergeCommit is the newest merge commit that the branch at commit has and
// the commit of main, onto, does not, or empty when there is none.
func newestMergeCommit(git gitFunc, checkout, commit, onto string) (string, error) {
	out, err := git(checkout, "rev-list", "--merges", "--date-order", "--max-count=1", commit, "^"+onto)
	if err != nil {
		return "", fmt.Errorf("look for a merge commit at %s that main at %s has not, in %s: %w", commit, onto, checkout, err)
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// checkNoMergeCommit says why the branch cannot be tried when merge, its newest
// merge commit that main does not have, is not empty. A rebase would leave that
// commit out, and with it what only it changed.
func checkNoMergeCommit(branch, merge string) error {
	if merge == "" {
		return nil
	}
	return fmt.Errorf("%s has a merge commit, %.8s. Rebase it on main without losing what that commit changed", branch, merge)
}

// checkedOut is the full name of what the checkout has out.
func checkedOut(git gitFunc, checkout string) (string, error) {
	head, err := git(checkout, "rev-parse", "--symbolic-full-name", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read what %s has checked out: %w", checkout, err)
	}
	return strings.TrimSuffix(string(head), "\n"), nil
}

// checkStillOnMain says why when the main checkout no longer has main out.
func checkStillOnMain(git gitFunc, checkout string) error {
	head, err := checkedOut(git, checkout)
	if err != nil {
		return err
	}
	return checkMainOut(checkout, head)
}

// putOnMain fast-forwards main from onto to the commit tested, unless the main
// checkout no longer has main out or has uncommitted work that this would
// overwrite. It says when it was overtaken instead.
func putOnMain(git gitFunc, at places, onto, tested string) (overtaken bool, err error) {
	if err := checkStillOnMain(git, at.main); err != nil {
		return false, err
	}
	if err := checkCommitted(git, at, onto, tested); err != nil {
		return false, err
	}
	return moveMain(git, at.main, onto, tested)
}

// moveMain fast-forwards main in the main checkout to the commit tested. git
// merge moves whatever is checked out, so it reads first that this is main. It
// is overtaken, and no error, when main is no longer at onto, read right before
// the merge or again after a merge that failed. It reads main after the merge to
// see that it is there: git merge can succeed and leave it.
func moveMain(git gitFunc, checkout, onto, tested string) (overtaken bool, err error) {
	if err := checkStillOnMain(git, checkout); err != nil {
		return false, err
	}
	overtaken, err = isOvertaken(git, checkout, onto)
	if err != nil || overtaken {
		return overtaken, err
	}
	if _, err := git(checkout, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--quiet", tested); err != nil {
		return failedMerge(git, checkout, onto, fmt.Errorf("move main in %s to %s: %w", checkout, tested, err))
	}
	now, err := branchCommit(git, checkout, "main")
	if err != nil {
		return false, fmt.Errorf("see that main moved to %s: %w", tested, err)
	}
	return false, checkMainAt(now, tested)
}

// failedMerge says whether a merge that failed was overtaken: main is no longer
// at onto. With main still there it returns the merge's error.
func failedMerge(git gitFunc, checkout, onto string, failed error) (overtaken bool, err error) {
	overtaken, err = isOvertaken(git, checkout, onto)
	if err != nil {
		return false, errors.Join(failed, err)
	}
	if overtaken {
		return true, nil
	}
	return false, failed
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

// ownFolder is the command's folder below cacheDir, which holds all it makes.
func ownFolder(cacheDir string) string {
	return filepath.Join(cacheDir, "land-branches")
}

// placesFor names the run's own folder for the main checkout, told apart from
// others of the same name by the git common folder.
func placesFor(cacheDir, checkout, common string) places {
	sum := sha256.Sum256([]byte(common))
	work := filepath.Join(ownFolder(cacheDir), filepath.Base(checkout)+"-"+hex.EncodeToString(sum[:])[:8])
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
		removeOrWarn(git, at, warn)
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
// the rebased commit and what the checks said of it. When main has the branch's
// work already, the commit is main's and there is no verdict.
type trial struct {
	conflicts []string
	commit    string
	verdict   verdict
}

// tryOnto rebases the worktree's commit, commit, onto the commit onto and gets
// the verdict of the result, unless there is a conflict or nothing to check.
func tryOnto(git gitFunc, check checkFunc, at places, onto, commit string, seen record) (trial, error) {
	rebased, conflicts, err := rebasedOn(git, at, onto, commit, seen)
	if err != nil || len(conflicts) > 0 {
		return trial{conflicts: conflicts}, err
	}
	if rebased == onto {
		return trial{commit: onto}, nil
	}
	got, err := verdictOf(git, check, at, onto, rebased, seen)
	if err != nil {
		return trial{}, err
	}
	return trial{commit: rebased, verdict: got}, nil
}

// rebasedOn is the commit that rebasing the worktree's commit, commit, onto the
// commit onto makes, or the files in conflict. It takes the commit seen has of
// that. It is onto itself, with no rebase, when onto has the work of commit.
func rebasedOn(git gitFunc, at places, onto, commit string, seen record) (rebased string, conflicts []string, err error) {
	if made, found := seen.made[onto]; found {
		return made, nil, nil
	}
	landed, err := mainHasWork(git, at.main, onto, commit)
	if err != nil {
		return "", nil, err
	}
	if landed {
		return onto, nil, nil
	}
	conflicts, err = rebaseOnto(git, at.tree, onto)
	if err != nil || len(conflicts) > 0 {
		return "", conflicts, err
	}
	out, err := git(at.tree, "rev-parse", "HEAD")
	if err != nil {
		return "", nil, fmt.Errorf("read the rebased commit in %s: %w", at.tree, err)
	}
	rebased = strings.TrimSuffix(string(out), "\n")
	seen.made[onto] = rebased
	return rebased, nil, nil
}

// mainHasWork says whether the commit of main, onto, has the work of the branch
// at commit: whether merging into onto what the branch changed up to commit,
// from where it started and from each of its own commits below its tip, gives no
// conflict and the files of onto. The looks from its own commits find what the
// branch took back after main got it, which the merge of the whole branch does
// not show. It stops at the first look that says otherwise. It moves no branch.
func mainHasWork(git gitFunc, checkout, onto, commit string) (bool, error) {
	// A branch may share no history with main.
	merged, clean, err := mergeTree(git, checkout, onto, commit, "--allow-unrelated-histories")
	if err != nil || !clean {
		return false, err
	}
	tree, err := git(checkout, "rev-parse", onto+"^{tree}")
	if err != nil {
		return false, fmt.Errorf("read the tree of %s in %s: %w", onto, checkout, err)
	}
	if !bytes.Equal(merged, tree) {
		return false, nil
	}
	return eachCommitGivesTree(git, checkout, onto, commit, tree)
}

// eachCommitGivesTree says whether, from each commit of the branch at commit that
// onto does not have, merging into onto what the branch changed since then gives
// no conflict and tree. The tip is skipped: nothing has changed since it.
func eachCommitGivesTree(git gitFunc, checkout, onto, commit string, tree []byte) (bool, error) {
	list, err := git(checkout, "rev-list", "--skip=1", commit, "^"+onto)
	if err != nil {
		return false, fmt.Errorf("list the commits of %s that %s has not, in %s: %w", commit, onto, checkout, err)
	}
	for start := range strings.FieldsSeq(string(list)) {
		merged, clean, err := mergeTree(git, checkout, onto, commit, "--merge-base="+start)
		if err != nil || !clean || !bytes.Equal(merged, tree) {
			return false, err
		}
	}
	return true, nil
}

// mergeTree merges commit into the commit onto, moving no branch, and returns
// git's line naming the merged tree. option is one more option of git
// merge-tree. A conflict is not clean and no error. The merge goes by the
// .gitattributes files committed at onto, not those the checkout holds. A merge
// driver that is configured runs with the checkout as its current folder, and
// git puts its .merge_file_* files there while it runs.
func mergeTree(git gitFunc, checkout, onto, commit, option string) (tree []byte, clean bool, err error) {
	tree, err = git(checkout, "--attr-source="+onto, "merge-tree", "--write-tree", "--no-messages", option, onto, commit)
	if errors.Is(err, errStatusOne) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("merge %s into %s with %s in %s: %w", commit, onto, option, checkout, err)
	}
	return tree, true, nil
}

// verdictOf is the verdict seen has of commit. Without one it runs check on the
// worktree, which has commit out, unless the main checkout has uncommitted work
// that landing commit on onto would overwrite.
func verdictOf(git gitFunc, check checkFunc, at places, onto, commit string, seen record) (verdict, error) {
	if known, found := seen.verdicts[commit]; found {
		return known, nil
	}
	if err := checkCommitted(git, at, onto, commit); err != nil {
		return verdict{}, err
	}
	got, err := check(at.tree, at.logs)
	if err != nil {
		return verdict{}, fmt.Errorf("check %s: %w", at.tree, err)
	}
	seen.verdicts[commit] = verdict{passed: got.passed, log: got.log, runs: 0}
	return got, nil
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

// removeOrWarn removes the worktree where a failure to do so is not what there
// is to report, so it is only a warning.
func removeOrWarn(git gitFunc, at places, warn io.Writer) {
	if err := removeWorktree(git, at); err != nil {
		writeWarning(warn, err)
	}
}

func writeWarning(warn io.Writer, warning error) {
	slog.New(slog.NewTextHandler(warn, nil)).Warn("land-branches: could not clean up", "error", warning)
}
