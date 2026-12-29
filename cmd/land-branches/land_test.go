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
	cacheDir string
	common   string // what git says the common folder is
	tree     string
	logs     string
	verdict  verdict
	head     string           // what the main checkout has out, as git names it
	fails    map[string]error // by call
	moved    string           // where main is read to be after the merge
	unread   error            // of the read of main after the merge
	leaves   bool             // git worktree add makes the tree folder
	calls    []string
	warn     bytes.Buffer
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
		cacheDir: cacheDir,
		common:   common,
		tree:     filepath.Join(work, "tree"),
		logs:     filepath.Join(work, "logs"),
		verdict:  verdict{passed: true, log: logFile, runs: 1},
		head:     "refs/heads/main",
		fails:    map[string]error{},
		moved:    testedCommit,
	}
}

func call(dir string, args ...string) string {
	return dir + ": git " + strings.Join(args, " ")
}

// step names one call of a landing.
type step int

const (
	findCommon step = iota + 1
	listWorktrees
	readBranch
	readMain
	addTree
	rebase
	readRebased
	runCheck
	removeTree
	readHead
	merge
	readMainAgain
)

// added is the steps up to and with adding the worktree.
func added() []step {
	return []step{findCommon, listWorktrees, readBranch, readMain, addTree}
}

// tried is the steps of a try that gets through its check: up to and with the
// worktree's removal.
func tried() []step {
	return slices.Concat(added(), []step{rebase, readRebased, runCheck, removeTree})
}

// headRead is the steps up to and with the read of what the main checkout has
// out.
func headRead() []step {
	return slices.Concat(tried(), []step{readHead})
}

// merged is the steps up to and with the merge.
func merged() []step {
	return slices.Concat(headRead(), []step{merge})
}

// landed is every step of a branch that lands.
func landed() []step {
	return slices.Concat(merged(), []step{readMainAgain})
}

// call is the call a step makes.
func (s *standIn) call(name step) string {
	return map[step]string{
		findCommon:    call(repoDir, "rev-parse", "--path-format=absolute", "--git-common-dir"),
		listWorktrees: call(repoDir, "worktree", "list", "--porcelain", "-z"),
		readBranch:    call(mainCheckout, "show-ref", "--verify", "--hash", "refs/heads/fonts"),
		readMain:      call(mainCheckout, "show-ref", "--verify", "--hash", "refs/heads/main"),
		addTree:       call(mainCheckout, "worktree", "add", "--quiet", "--detach", s.tree, fontsCommit),
		rebase:        call(s.tree, "rebase", "--quiet", "--no-update-refs", "--no-rebase-merges", "--reapply-cherry-picks", "--empty=drop", mainCommit),
		readRebased:   call(s.tree, "rev-parse", "HEAD"),
		runCheck:      "check " + s.tree + " " + s.logs,
		removeTree:    call(mainCheckout, "worktree", "remove", "--force", s.tree),
		readHead:      call(mainCheckout, "rev-parse", "--symbolic-full-name", "HEAD"),
		merge:         call(mainCheckout, "merge", "--ff-only", "--no-overwrite-ignore", "--quiet", testedCommit),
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

func (s *standIn) git(t *testing.T) gitFunc {
	t.Helper()
	return func(dir string, args ...string) ([]byte, error) {
		t.Helper()
		made := call(dir, args...)
		wasMerged := slices.Contains(s.calls, s.call(merge))
		s.calls = append(s.calls, made)
		if made == s.call(readMainAgain) && wasMerged {
			return []byte(s.moved + "\n"), s.unread
		}
		if made == s.call(addTree) && s.leaves {
			require.NoError(t, os.MkdirAll(s.tree, 0o700), "expected the tree folder to be made")
		}
		if err := s.fails[made]; err != nil {
			return nil, err
		}
		answers := map[string]string{
			s.call(findCommon): s.common + "\n",
			s.call(listWorktrees): "worktree " + mainCheckout + "\x00HEAD " + mainCommit + "\x00branch refs/heads/main\x00\x00" +
				"worktree /owner/fonts\x00HEAD " + fontsCommit + "\x00branch refs/heads/fonts\x00\x00",
			s.call(readBranch):  fontsCommit + "\n",
			s.call(readMain):    mainCommit + "\n",
			s.call(addTree):     "",
			s.call(rebase):      "",
			s.call(readRebased): testedCommit + "\n",
			s.call(removeTree):  "",
			s.call(readHead):    s.head + "\n",
			s.call(merge):       "",
		}
		answer, known := answers[made]
		if !known {
			t.Errorf("expected no such git call, got %q", made)
			return nil, errors.New("unknown git call")
		}
		return []byte(answer), nil
	}
}

func (s *standIn) check(tree, logs string) (verdict, error) {
	made := "check " + tree + " " + logs
	s.calls = append(s.calls, made)
	if err := s.fails[made]; err != nil {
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

func TestLand_stops_at_a_step_that_fails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		step  step
		calls []step
	}{
		{name: "finding the common folder", step: findCommon, calls: []step{findCommon}},
		{name: "listing the worktrees", step: listWorktrees, calls: []step{findCommon, listWorktrees}},
		{name: "reading the branch", step: readBranch, calls: []step{findCommon, listWorktrees, readBranch}},
		{name: "reading main", step: readMain, calls: []step{findCommon, listWorktrees, readBranch, readMain}},
		{name: "adding the worktree", step: addTree, calls: added()},
		{name: "rebasing", step: rebase, calls: slices.Concat(added(), []step{rebase, removeTree})},
		{name: "reading the rebased commit", step: readRebased, calls: slices.Concat(added(), []step{rebase, readRebased, removeTree})},
		{name: "running the checks", step: runCheck, calls: tried()},
		{name: "removing the worktree", step: removeTree, calls: tried()},
		{name: "reading what the main checkout has out", step: readHead, calls: headRead()},
		{name: "moving main", step: merge, calls: merged()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			broke := errors.New("broke")
			s.fails[s.call(tc.step)] = broke

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the step's error kept")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(tc.calls), s.calls, "expected these steps")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

func TestLand_does_not_merge_unless_the_main_checkout_has_main_out(t *testing.T) {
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
			s.head = tc.head

			got, err := s.land(t)

			require.ErrorContains(t, err, tc.reason, "expected the reason for %s", tc.head)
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

func TestLand_does_not_say_landed_when_main_cannot_be_read_after_the_merge(t *testing.T) {
	s := newStandIn(t)
	broke := errors.New("broke")
	s.unread = broke

	got, err := s.land(t)

	require.ErrorIs(t, err, broke, "expected the read's error kept")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(landed()), s.calls, "expected main read after the merge")
}

func TestLand_warns_of_a_removal_that_fails_after_a_failed_step(t *testing.T) {
	s := newStandIn(t)
	broke := errors.New("broke")
	s.fails[s.call(rebase)] = broke
	s.fails[s.call(removeTree)] = errors.New("the worktree is locked")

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
			s.fails[s.call(addTree)] = broke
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
