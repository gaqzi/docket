package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	repoDir      = "/owner/fonts/script"
	mainCheckout = "/owner/shop"
	fontsCommit  = "1111111111111111111111111111111111111111"
	mainCommit   = "2222222222222222222222222222222222222222"
	testedCommit = "3333333333333333333333333333333333333333"
	logFile      = "/logs/run-1"
)

// standIn stands for git and for script/test in one run of land, and keeps
// their calls in one list, in the order they came.
type standIn struct {
	cacheDir   string
	common     string // what git says the common folder is
	tree       string
	logs       string
	verdict    verdict
	head       string         // what the main checkout has out, as git names it
	headLater  string         // the same, once script/test has run
	conflicted string         // git's list of the files in conflict
	fails      map[step]error // by step
	moved      string         // where main is read to be after the merge
	leaves     bool           // git worktree add makes the tree folder
	calls      []string
	warn       bytes.Buffer
}

// newStandIn is a run in which every step works and script/test passes.
func newStandIn(t *testing.T) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temporary folder's real path")
	common := filepath.Join(root, "shop", ".git")
	require.NoError(t, os.MkdirAll(common, 0o700), "expected the common folder")
	sum := sha256.Sum256([]byte(common))
	cacheDir := filepath.Join(root, "cache")
	work := filepath.Join(cacheDir, "land-branches", "shop-"+hex.EncodeToString(sum[:])[:8])
	return &standIn{
		cacheDir:  cacheDir,
		common:    common,
		tree:      filepath.Join(work, "tree"),
		logs:      filepath.Join(work, "logs"),
		verdict:   verdict{passed: true, log: logFile, runs: 1},
		head:      "refs/heads/main",
		headLater: "refs/heads/main",
		fails:     map[step]error{},
		moved:     testedCommit,
	}
}

func call(dir string, args ...string) string {
	return dir + ": git " + strings.Join(args, " ")
}

// step names one call of a landing, in the order they come.
type step int

const (
	findCommon step = iota + 1
	listWorktrees
	findBranch
	readHead
	readMain
	findScript
	addTree
	rebase
	listConflicts
	readRebased
	listChanged
	readStatus
	runCheck
	removeTree
	readHeadAgain
	merge
	readMainAgain
)

// added is the steps up to and with adding the worktree.
func added() []step {
	return []step{findCommon, listWorktrees, findBranch, readHead, readMain, findScript, addTree}
}

// tried is the steps of a try that gets through its check: up to and with the
// worktree's removal.
func tried() []step {
	return slices.Concat(added(), []step{rebase, readRebased, listChanged, readStatus, runCheck, removeTree})
}

// headRead is the steps up to and with the second read of what the main
// checkout has out.
func headRead() []step {
	return slices.Concat(tried(), []step{readHeadAgain})
}

// landed is every step of a branch that lands.
func landed() []step {
	return slices.Concat(headRead(), []step{merge, readMainAgain})
}

// upTo is the steps of a branch that lands, up to and with last.
func upTo(last step) []step {
	all := landed()
	return all[:slices.Index(all, last)+1]
}

// call is the call a step makes.
func (s *standIn) call(name step) string {
	return map[step]string{
		findCommon:    call(repoDir, "rev-parse", "--path-format=absolute", "--git-common-dir"),
		listWorktrees: call(repoDir, "worktree", "list", "--porcelain", "-z"),
		findBranch:    call(mainCheckout, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads/fonts"),
		readHead:      call(mainCheckout, "rev-parse", "--symbolic-full-name", "HEAD"),
		readMain:      call(mainCheckout, "show-ref", "--verify", "--hash", "refs/heads/main"),
		findScript:    call(mainCheckout, "ls-tree", "--format=%(objecttype)", mainCommit, "--", "script/test"),
		addTree:       call(mainCheckout, "worktree", "add", "--quiet", "--detach", s.tree, fontsCommit),
		rebase:        call(s.tree, "rebase", "--quiet", "--no-update-refs", "--no-rebase-merges", "--no-rerere-autoupdate", "--reapply-cherry-picks", "--empty=drop", mainCommit),
		listConflicts: call(s.tree, "diff", "--name-only", "--diff-filter=U", "-z"),
		readRebased:   call(s.tree, "rev-parse", "HEAD"),
		listChanged:   call(s.tree, "diff-tree", "-r", "--no-renames", "--name-only", "-z", mainCommit, testedCommit),
		readStatus:    call(mainCheckout, "status", "--porcelain", "-z", "--untracked-files=all", "--ignored", "--no-renames", "--ignore-submodules=none"),
		runCheck:      "check " + s.tree + " " + s.logs,
		removeTree:    call(mainCheckout, "worktree", "remove", "--force", s.tree),
		readHeadAgain: call(mainCheckout, "rev-parse", "--symbolic-full-name", "HEAD"),
		merge:         call(mainCheckout, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--quiet", testedCommit),
		readMainAgain: call(mainCheckout, "show-ref", "--verify", "--hash", "refs/heads/main"),
	}[name]
}

func (s *standIn) calling(names []step) []string {
	var calls []string
	for _, name := range names {
		calls = append(calls, s.call(name))
	}
	return calls
}

// stepOf is the step a call is: of the steps that make the same call, the
// first one for its first time, the next one for its second.
func (s *standIn) stepOf(made string) step {
	before := 0
	for _, earlier := range s.calls {
		if earlier == made {
			before++
		}
	}
	for name := findCommon; name <= readMainAgain; name++ {
		if s.call(name) != made {
			continue
		}
		if before == 0 {
			return name
		}
		before--
	}
	return 0
}

func (s *standIn) git(t *testing.T) gitFunc {
	t.Helper()
	return func(dir string, args ...string) ([]byte, error) {
		t.Helper()
		made := call(dir, args...)
		name := s.stepOf(made)
		s.calls = append(s.calls, made)
		if name == addTree && s.leaves {
			require.NoError(t, os.MkdirAll(s.tree, 0o700), "expected the tree folder to be made")
		}
		if err := s.fails[name]; err != nil {
			return nil, err
		}
		answers := map[step]string{
			findCommon: s.common + "\n",
			listWorktrees: "worktree " + mainCheckout + "\x00HEAD " + mainCommit + "\x00branch refs/heads/main\x00\x00" +
				"worktree /owner/fonts\x00HEAD " + fontsCommit + "\x00branch refs/heads/fonts\x00\x00",
			findBranch:    fontsCommit + " refs/heads/fonts\n",
			readHead:      s.head + "\n",
			readMain:      mainCommit + "\n",
			findScript:    "blob\n",
			addTree:       "",
			rebase:        "",
			listConflicts: s.conflicted,
			readRebased:   testedCommit + "\n",
			listChanged:   "fonts.txt\x00",
			readStatus:    "",
			removeTree:    "",
			readHeadAgain: s.headLater + "\n",
			merge:         "",
			readMainAgain: s.moved + "\n",
		}
		answer, known := answers[name]
		if !known {
			t.Errorf("expected no such git call, got %q", made)
			return nil, errors.New("unknown git call")
		}
		return []byte(answer), nil
	}
}

func (s *standIn) check(tree, logs string) (verdict, error) {
	s.calls = append(s.calls, "check "+tree+" "+logs)
	if err := s.fails[runCheck]; err != nil {
		return verdict{}, err
	}
	return s.verdict, nil
}

func (s *standIn) land(t *testing.T) (outcome, error) {
	t.Helper()
	return land(s.git(t), s.check, s.cacheDir, repoDir, "fonts", &s.warn)
}

func TestLand_lands_the_tested_commit_after_removing_the_worktree(t *testing.T) {
	s := newStandIn(t)

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the landed outcome")
	require.Equal(t, s.calling(landed()), s.calls, "expected these steps in this order")
	require.Empty(t, s.warn.String(), "expected no warning")
}

func TestLand_does_not_merge_a_branch_whose_checks_fail(t *testing.T) {
	s := newStandIn(t)
	s.verdict = verdict{passed: false, log: logFile, runs: 1}

	got, err := s.land(t)

	require.NoError(t, err, "expected a failed branch to be no error")
	require.Equal(t, outcome{Outcome: "failed", Branch: "fonts", Onto: mainCommit, Log: logFile, Tests: 1}, got, "expected the failed outcome")
	require.Equal(t, s.calling(tried()), s.calls, "expected no merge")
	require.Empty(t, s.warn.String(), "expected no warning")
}

func TestLand_says_which_files_a_branch_conflicts_in_without_checking_it(t *testing.T) {
	s := newStandIn(t)
	s.fails[rebase] = errors.New("the rebase stopped")
	s.conflicted = "a.txt\x00docs/b c.txt\x00"

	got, err := s.land(t)

	require.NoError(t, err, "expected a conflict to be no error")
	require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: mainCommit, Files: []string{"a.txt", "docs/b c.txt"}, Tests: 0}, got, "expected the conflict outcome")
	require.Equal(t, s.calling(slices.Concat(upTo(rebase), []step{listConflicts, removeTree})), s.calls, "expected the worktree removed and no check")
	require.Empty(t, s.warn.String(), "expected no warning")
}

func TestLand_stops_at_a_step_that_fails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		step  step
		calls []step
	}{
		{name: "finding the common folder", step: findCommon, calls: upTo(findCommon)},
		{name: "listing the worktrees", step: listWorktrees, calls: upTo(listWorktrees)},
		{name: "looking for the branch", step: findBranch, calls: upTo(findBranch)},
		{name: "reading what the main checkout has out", step: readHead, calls: upTo(readHead)},
		{name: "reading main", step: readMain, calls: upTo(readMain)},
		{name: "looking for the script of checks", step: findScript, calls: upTo(findScript)},
		{name: "adding the worktree", step: addTree, calls: added()},
		{name: "rebasing, with no file in conflict", step: rebase, calls: slices.Concat(upTo(rebase), []step{listConflicts, removeTree})},
		{name: "reading the rebased commit", step: readRebased, calls: slices.Concat(upTo(readRebased), []step{removeTree})},
		{name: "listing what the branch changes", step: listChanged, calls: slices.Concat(upTo(listChanged), []step{removeTree})},
		{name: "reading the main checkout's status", step: readStatus, calls: slices.Concat(upTo(readStatus), []step{removeTree})},
		{name: "running the checks", step: runCheck, calls: tried()},
		{name: "removing the worktree", step: removeTree, calls: tried()},
		{name: "reading again what the main checkout has out", step: readHeadAgain, calls: headRead()},
		{name: "moving main", step: merge, calls: upTo(merge)},
		{name: "reading main after the merge", step: readMainAgain, calls: landed()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			broke := errors.New("broke")
			s.fails[tc.step] = broke

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the step's error kept")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(tc.calls), s.calls, "expected these steps")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

func TestLand_stops_when_the_files_in_conflict_cannot_be_listed(t *testing.T) {
	s := newStandIn(t)
	stopped, broke := errors.New("the rebase stopped"), errors.New("broke")
	s.fails[rebase] = stopped
	s.fails[listConflicts] = broke

	got, err := s.land(t)

	require.ErrorIs(t, err, stopped, "expected the rebase's error kept")
	require.ErrorIs(t, err, broke, "expected the list's error kept")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(slices.Concat(upTo(rebase), []step{listConflicts, removeTree})), s.calls, "expected the worktree removed")
}

func TestLand_does_not_merge_unless_the_main_checkout_still_has_main_out(t *testing.T) {
	for _, tc := range []struct {
		name   string
		head   string
		reason string
	}{
		{name: "another branch", head: "refs/heads/older", reason: mainCheckout + " has older checked out, not main"},
		{name: "a branch with a slash in its name", head: "refs/heads/feature/older", reason: mainCheckout + " has feature/older checked out, not main"},
		{name: "a detached HEAD", head: "HEAD", reason: mainCheckout + " has no branch checked out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.headLater = tc.head

			got, err := s.land(t)

			require.ErrorContains(t, err, tc.reason, "expected the reason for %s", tc.head)
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4, not a refusal, for %s", tc.head)
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(headRead()), s.calls, "expected no merge")
		})
	}
}

// git merge can end with status 0 and leave main where it was, as with
// branch.main.mergeOptions=--squash.
func TestLand_does_not_say_landed_when_the_merge_left_main_elsewhere(t *testing.T) {
	s := newStandIn(t)
	s.moved = mainCommit

	got, err := s.land(t)

	require.Error(t, err, "expected no landing while main is not at the tested commit")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Contains(t, lastLine(err.Error()), "main", "expected the reason to name main")
	require.Contains(t, lastLine(err.Error()), testedCommit, "expected the reason to name the tested commit")
	require.Equal(t, s.calling(landed()), s.calls, "expected main read after the merge")
}

func TestLand_warns_of_a_removal_that_fails_after_a_failed_step(t *testing.T) {
	s := newStandIn(t)
	broke := errors.New("broke")
	s.fails[rebase] = broke
	s.fails[removeTree] = errors.New("the worktree is locked")

	got, err := s.land(t)

	require.ErrorIs(t, err, broke, "expected the failed step's error")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Contains(t, s.warn.String(), "the worktree is locked", "expected the removal's failure as a warning")
}

func TestLand_removes_only_a_tree_folder_that_a_failed_add_made(t *testing.T) {
	for _, tc := range []struct {
		name        string
		thereBefore bool
		calls       []step
	}{
		{name: "the add left it behind", thereBefore: false, calls: slices.Concat(added(), []step{removeTree})},
		{name: "it was there before the add", thereBefore: true, calls: added()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			makeFolderIf(t, tc.thereBefore, s.tree)
			broke := errors.New("the post-checkout hook failed")
			s.fails[addTree] = broke
			s.leaves = true

			_, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the add's error")
			require.Equal(t, s.calling(tc.calls), s.calls, "expected these steps")
		})
	}
}

func makeFolderIf(t *testing.T, wanted bool, path string) {
	t.Helper()
	if !wanted {
		return
	}
	require.NoError(t, os.MkdirAll(path, 0o700), "expected %s to be made", path)
}

func TestLand_names_its_folder_by_the_real_path_of_the_common_folder(t *testing.T) {
	s := newStandIn(t)
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(filepath.Dir(s.common), link), "expected a link to the main checkout")
	s.common = filepath.Join(link, ".git")

	_, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, s.calling(landed()), s.calls, "expected the worktree and logs of the real path")
}
