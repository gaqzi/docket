package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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
	secondCommit = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" // the commit of fonts below its tip
	firstCommit  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" // the one below that
	mainCommit   = "2222222222222222222222222222222222222222"
	testedCommit = "3333333333333333333333333333333333333333"
	logFile      = "/logs/run-1"

	// What a later round meets: main as others left it, the commit of fonts
	// rebased onto it and the log of that run.
	laterMain      = "4444444444444444444444444444444444444444"
	retestedCommit = "5555555555555555555555555555555555555555"
	latestMain     = "6666666666666666666666666666666666666666"
	lastCommit     = "7777777777777777777777777777777777777777"
	secondLog      = "/logs/run-2"

	// The tree of every commit of main, and the one merging fonts into main
	// gives, from either start, while main does not have its work.
	mainTree   = "8888888888888888888888888888888888888888"
	mergedTree = "9999999999999999999999999999999999999999"
)

// standIn stands for git and for script/test in one run of land, and keeps
// their calls in one list, in the order they came. Of a list of answers each
// call takes the next, and the last one stays.
type standIn struct {
	cacheDir   string
	common     string // what git says the common folder is
	tree       string
	logs       string
	verdicts   []verdict
	heads      []string      // what the main checkout has out, as git names it
	mains      []string      // where each read finds main, those after a merge too
	merged     []string      // the trees that merging fonts into main gives, from any start
	rebased    []string      // the commits the rebases make
	statuses   []string      // git's status of the main checkout
	changed    string        // git's list of the files the tested commit changes
	merges     string        // git's list of the merge commits of fonts that main has not
	own        string        // git's list of the commits of fonts below its tip that main has not, newest first
	conflicted string        // git's list of the files in conflict
	fails      map[int]error // by the call's place in calls
	leaves     bool          // git worktree add makes the tree folder
	contains   bool          // main, moved past the tested commit, still holds it
	look       lookFunc
	calls      []string
	warn       bytes.Buffer
}

// newStandIn is a run in which every step works, script/test passes and nobody
// else does anything.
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
		verdicts: []verdict{{passed: true, log: logFile, runs: 1}},
		heads:    []string{"refs/heads/main"},
		mains:    []string{mainCommit, mainCommit, mainCommit, testedCommit},
		merged:   []string{mergedTree},
		rebased:  []string{testedCommit, retestedCommit, lastCommit},
		statuses: []string{""},
		changed:  "fonts.txt\x00",
		own:      secondCommit + "\n" + firstCommit + "\n",
		fails:    map[int]error{},
		look:     realLook(),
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
	findBranch
	readHead
	readMain
	findScript
	listMerges
	addTree
	mergeBranch
	readMainTree
	listOwn
	lookFromSecond
	lookFromFirst
	rebase
	listConflicts
	readRebased
	listChanged
	readStatus
	runCheck
	readMainChecked
	readHeadToMove
	listChangedAgain
	readStatusAgain
	readHeadAtMerge
	readMainToMove
	merge
	readMainMerged
	askContains
	listChangedAfter
	readStatusAfter
	readHeadAnew
	readMainAnew
	resetTree
	cleanTree
	checkOutMain
	removeTree
)

// round is one try of the branch: the commit of main it is rebased onto and the
// commit that makes.
type round struct{ onto, tested string }

var (
	first  = round{onto: mainCommit, tested: testedCommit}
	second = round{onto: laterMain, tested: retestedCommit}
	third  = round{onto: latestMain, tested: lastCommit}
)

// started is the steps up to and with adding the worktree.
func started() []step {
	return []step{findCommon, listWorktrees, findBranch, readHead, readMain, findScript, listMerges, addTree}
}

// looked is the steps of the look whether main has the branch's work already.
func looked() []step {
	return []step{mergeBranch, readMainTree}
}

// lookedThrough is the steps of the look that finds main has the work of the
// branch: of its whole, then from each of its commits below its tip.
func lookedThrough() []step {
	return append(looked(), listOwn, lookFromSecond, lookFromFirst)
}

// rebasing is the steps of a round up to and with its rebase.
func rebasing() []step {
	return append(looked(), rebase)
}

// tried is the steps of a round up to and with the look at main after its check.
func tried() []step {
	return []step{mergeBranch, readMainTree, rebase, readRebased, listChanged, readStatus, runCheck, readMainChecked}
}

// moving is the steps that put a round's commit on main.
func moving() []step {
	return []step{readHeadToMove, listChangedAgain, readStatusAgain, readHeadAtMerge, readMainToMove, merge, readMainMerged}
}

// lookedAfter is the steps of the look for what a merge that failed left in the
// main checkout.
func lookedAfter() []step {
	return []step{listChangedAfter, readStatusAfter}
}

// anew is the steps between a round that main overtook and the next rebase. They
// are called for the round they start, whose main the look for a merge commit is
// against.
func anew() []step {
	return []step{readHeadAnew, readMainAnew, listMerges, resetTree, cleanTree, checkOutMain}
}

func removal() []step {
	return []step{removeTree}
}

// landed is every step of a branch that lands at once.
func landed() []step {
	return slices.Concat(started(), tried(), moving(), removal())
}

// overtaken is every step of a first round that main overtook during its check.
func overtaken() []step {
	return slices.Concat(started(), tried())
}

// upTo is the steps of all up to and with last.
func upTo(all []step, last step) []step {
	return all[:slices.Index(all, last)+1]
}

// call is the call a step makes in the round at.
func (s *standIn) call(name step, at round) string {
	showMain := call(mainCheckout, "show-ref", "--verify", "--hash", "refs/heads/main")
	headName := call(mainCheckout, "rev-parse", "--symbolic-full-name", "HEAD")
	changed := call(s.tree, "diff-tree", "-r", "--no-renames", "--name-only", "-z", at.onto, at.tested)
	status := call(mainCheckout, "status", "--porcelain", "-z", "--untracked-files=all", "--ignored", "--no-renames", "--ignore-submodules=none")
	return map[step]string{
		findCommon:       call(repoDir, "rev-parse", "--path-format=absolute", "--git-common-dir"),
		listWorktrees:    call(repoDir, "worktree", "list", "--porcelain", "-z"),
		findBranch:       call(mainCheckout, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads/fonts"),
		readHead:         headName,
		readMain:         showMain,
		findScript:       call(mainCheckout, "ls-tree", "--format=%(objecttype)", at.onto, "--", "script/test"),
		listMerges:       call(mainCheckout, "rev-list", "--merges", "--date-order", "--max-count=1", fontsCommit, "^"+at.onto),
		addTree:          call(mainCheckout, "worktree", "add", "--force", "--force", "--quiet", "--detach", s.tree, at.onto),
		mergeBranch:      call(s.tree, "--attr-source="+at.onto, "merge-tree", "--write-tree", "--no-messages", "--allow-unrelated-histories", at.onto, fontsCommit),
		readMainTree:     call(s.tree, "rev-parse", at.onto+"^{tree}"),
		listOwn:          call(s.tree, "rev-list", "--skip=1", fontsCommit, "^"+at.onto),
		lookFromSecond:   s.lookFrom(at, secondCommit),
		lookFromFirst:    s.lookFrom(at, firstCommit),
		rebase:           call(s.tree, "rebase", "--quiet", "--strategy=ort", "--no-update-refs", "--no-rebase-merges", "--no-rerere-autoupdate", "--reapply-cherry-picks", "--empty=drop", at.onto, fontsCommit),
		listConflicts:    call(s.tree, "diff", "--name-only", "--diff-filter=U", "-z"),
		readRebased:      call(s.tree, "rev-parse", "HEAD"),
		listChanged:      changed,
		readStatus:       status,
		runCheck:         "check " + s.tree + " " + s.logs,
		readMainChecked:  showMain,
		readHeadToMove:   headName,
		listChangedAgain: changed,
		readStatusAgain:  status,
		readHeadAtMerge:  headName,
		readMainToMove:   showMain,
		merge:            call(mainCheckout, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--quiet", at.tested),
		readMainMerged:   showMain,
		askContains:      s.containsCall(at, mainCommit),
		listChangedAfter: changed,
		readStatusAfter:  status,
		readHeadAnew:     headName,
		readMainAnew:     showMain,
		resetTree:        call(s.tree, "reset", "--quiet", "--hard", "--no-recurse-submodules"),
		cleanTree:        call(s.tree, "clean", "--quiet", "-d", "--force", "--force"),
		checkOutMain:     call(s.tree, "checkout", "--quiet", "--detach", "--no-recurse-submodules", at.onto),
		removeTree:       call(mainCheckout, "worktree", "remove", "--force", s.tree),
	}[name]
}

// containsCall asks whether main, at the commit now, holds the tested commit.
func (s *standIn) containsCall(at round, now string) string {
	return call(mainCheckout, "merge-base", "--is-ancestor", at.tested, now)
}

// lookFrom is the look at what merging into main would change of what fonts
// changed from the commit start to its tip.
func (s *standIn) lookFrom(at round, start string) string {
	return call(s.tree, "--attr-source="+at.onto, "merge-tree", "--write-tree", "--no-messages", "--merge-base="+start, at.onto, fontsCommit)
}

// calling is the calls the steps make in the round at.
func (s *standIn) calling(at round, steps ...[]step) []string {
	var calls []string
	for _, name := range slices.Concat(steps...) {
		calls = append(calls, s.call(name, at))
	}
	return calls
}

// failLast makes the call that ends calls fail with err.
func (s *standIn) failLast(calls []string, err error) {
	s.fails[len(calls)-1] = err
}

// made keeps a call and returns what it fails with.
func (s *standIn) made(call string) error {
	s.calls = append(s.calls, call)
	return s.fails[len(s.calls)-1]
}

func next[T any](answers *[]T) T {
	answer := (*answers)[0]
	if len(*answers) > 1 {
		*answers = (*answers)[1:]
	}
	return answer
}

func (s *standIn) git(t *testing.T) gitFunc {
	t.Helper()
	return func(dir string, args ...string) ([]byte, error) {
		t.Helper()
		err := s.made(call(dir, args...))
		if s.leaves && args[0] == "worktree" && args[1] == "add" {
			require.NoError(t, os.MkdirAll(s.tree, 0o700), "expected the tree folder to be made")
		}
		if err == nil {
			err = s.notHeld(args)
		}
		if err != nil {
			return nil, err
		}
		return []byte(s.answer(t, args)), nil
	}
}

// notHeld is git saying that main does not hold the tested commit, when asked.
func (s *standIn) notHeld(args []string) error {
	if gitCommand(args) != "merge-base" || s.contains {
		return nil
	}
	return fmt.Errorf("not an ancestor: %w", errStatusOne)
}

// answer is what a git that works writes for args.
func (s *standIn) answer(t *testing.T, args []string) string {
	t.Helper()
	switch gitCommand(args) {
	case "rev-parse":
		return s.revParse(args[1])
	case "worktree":
		return s.worktree(args[1])
	case "for-each-ref":
		return fontsCommit + " refs/heads/fonts\n"
	case "show-ref":
		return next(&s.mains) + "\n"
	case "ls-tree":
		return "blob\n"
	case "rev-list":
		return s.revList(args[1])
	case "diff":
		return s.conflicted
	case "diff-tree":
		return s.changed
	case "status":
		return next(&s.statuses)
	case "merge-tree":
		return next(&s.merged) + "\n"
	case "merge", "merge-base":
		return ""
	case "rebase", "reset", "clean", "checkout":
		return ""
	}
	t.Errorf("expected no such git call, got %q", args)
	return ""
}

func (s *standIn) revList(what string) string {
	if what == "--merges" {
		return s.merges
	}
	return s.own
}

func (s *standIn) revParse(what string) string {
	switch what {
	case "--path-format=absolute":
		return s.common + "\n"
	case "--symbolic-full-name":
		return next(&s.heads) + "\n"
	}
	if strings.HasSuffix(what, "^{tree}") {
		return mainTree + "\n"
	}
	return next(&s.rebased) + "\n"
}

func (s *standIn) worktree(what string) string {
	if what != "list" {
		return ""
	}
	return "worktree " + mainCheckout + "\x00HEAD " + mainCommit + "\x00branch refs/heads/main\x00\x00" +
		"worktree /owner/fonts\x00HEAD " + fontsCommit + "\x00branch refs/heads/fonts\x00\x00"
}

func (s *standIn) check(tree, logs string) (verdict, error) {
	if err := s.made("check " + tree + " " + logs); err != nil {
		return verdict{}, err
	}
	return next(&s.verdicts), nil
}

func (s *standIn) land(t *testing.T) (outcome, error) {
	t.Helper()
	return land(t.Context(), s.git(t), s.check, withSignals(s.look), &workLock{}, s.cacheDir, repoDir, "fonts", &s.warn)
}

func TestLand_lands_the_tested_commit_and_then_removes_the_worktree(t *testing.T) {
	s := newStandIn(t)

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the landed outcome")
	require.Equal(t, s.calling(first, landed()), s.calls, "expected these steps in this order")
	require.Empty(t, s.warn.String(), "expected no warning")
}

func TestLand_does_not_merge_a_branch_whose_checks_fail(t *testing.T) {
	s := newStandIn(t)
	s.verdicts = []verdict{{passed: false, log: logFile, runs: 1}}

	got, err := s.land(t)

	require.NoError(t, err, "expected a failed branch to be no error")
	require.Equal(t, outcome{Outcome: "failed", Branch: "fonts", Onto: mainCommit, Log: logFile, Tests: 1}, got, "expected the failed outcome")
	require.Equal(t, s.calling(first, started(), tried(), removal()), s.calls, "expected one run and no merge")
	require.Empty(t, s.warn.String(), "expected no warning")
}

// main has the work too, which a look at that would find.
func TestLand_refuses_a_branch_with_a_merge_commit_before_it_makes_a_worktree(t *testing.T) {
	s := newStandIn(t)
	s.merges = "1a2b3c4d5e6f70819203a4b5c6d7e8f901234567\n"
	s.merged = []string{mainTree}

	got, err := s.land(t)

	const reason = "fonts has a merge commit, 1a2b3c4d. Rebase it on main without losing what that commit changed"
	require.ErrorIs(t, err, refusal(reason), "expected the branch refused")
	require.Equal(t, reason, lastLine(err.Error()), "expected the reason last")
	require.Equal(t, statusRefused, errorStatus(err), "expected status 2")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
}

// A merge that conflicts may still give main's tree, so it does not say that
// main has the branch's work.
func TestLand_says_which_files_a_branch_conflicts_in_without_checking_it(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fails []step // the steps that fail, the rebase last
		err   error  // what each of them fails with
		steps []step // from the worktree to the rebase
	}{
		{name: "merging it into main is clean", fails: []step{rebase}, err: errors.New("the rebase stopped"), steps: rebasing()},
		{name: "merging it into main conflicts too", fails: []step{mergeBranch, rebase}, err: fmt.Errorf("stopped: %w", errStatusOne), steps: []step{mergeBranch, rebase}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			all := slices.Concat(started(), tc.steps)
			s.stopAt(all, tc.fails, tc.err)
			s.conflicted = "a.txt\x00docs/b c.txt\x00"

			got, err := s.land(t)

			require.NoError(t, err, "expected a conflict to be no error")
			require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: mainCommit, Files: []string{"a.txt", "docs/b c.txt"}, Tests: 0}, got, "expected the conflict outcome")
			require.Equal(t, s.calling(first, all, []step{listConflicts, removeTree}), s.calls, "expected the worktree removed and no check")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

func TestLand_says_landed_without_a_check_when_main_has_the_branch_s_work(t *testing.T) {
	for _, tc := range []struct {
		name    string
		merged  string // the tree that every look gives
		rebased string // the commit the rebase makes
		steps   []step // from the worktree to the removal
	}{
		{name: "merging it changes no file, from any start", merged: mainTree, rebased: testedCommit, steps: lookedThrough()},
		{name: "its rebase leaves no commit", merged: mergedTree, rebased: mainCommit, steps: append(rebasing(), readRebased)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.merged = []string{tc.merged}
			s.rebased = []string{tc.rebased}

			got, err := s.land(t)

			require.NoError(t, err, "expected the branch to have landed")
			require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: mainCommit, Tests: 0}, got, "expected main's commit landed")
			require.Equal(t, s.calling(first, started(), tc.steps, []step{readMainChecked, removeTree}), s.calls, "expected main read again, and no check or merge")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

// Merging the whole branch into main changes no file, and a look from one of its
// commits says otherwise.
func TestLand_checks_a_branch_that_a_look_from_one_of_its_commits_does_not_find_on_main(t *testing.T) {
	for _, tc := range []struct {
		name   string
		merged []string // the tree of each look, in order
		fails  []step   // the looks that end with status 1
		looks  []step   // from the worktree to the rebase
	}{
		{
			name:   "the first look gives another tree",
			merged: []string{mainTree, mergedTree},
			fails:  []step{},
			looks:  append(looked(), listOwn, lookFromSecond),
		},
		{
			name:   "the first look ends with status 1",
			merged: []string{mainTree},
			fails:  []step{lookFromSecond},
			looks:  append(looked(), listOwn, lookFromSecond),
		},
		{
			name:   "the last look gives another tree",
			merged: []string{mainTree, mainTree, mergedTree},
			fails:  []step{},
			looks:  lookedThrough(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.merged = tc.merged
			steps := slices.Concat(started(), tc.looks, []step{rebase, readRebased, listChanged, readStatus, runCheck, readMainChecked}, moving(), removal())
			s.stopAt(steps, tc.fails, fmt.Errorf("stopped: %w", errStatusOne))

			got, err := s.land(t)

			require.NoError(t, err, "expected the branch to land")
			require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the rebased commit landed")
			require.Equal(t, s.calling(first, steps), s.calls, "expected no further look, and the branch rebased and checked")
		})
	}
}

func TestLand_stops_at_a_step_of_the_looks_from_each_commit_that_fails(t *testing.T) {
	for _, tc := range []struct {
		name string
		step step
	}{
		{name: "listing the commits of the branch", step: listOwn},
		{name: "looking from a commit, other than at status 1", step: lookFromFirst},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.merged = []string{mainTree}
			broke := errors.New("broke")
			failing := s.calling(first, started(), upTo(lookedThrough(), tc.step))
			s.failLast(failing, broke)

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the step's error kept")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, slices.Concat(failing, s.calling(first, removal())), s.calls, "expected the worktree removed")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

// The first round finds the branch's work on a main that somebody has moved back
// before it says so.
func TestLand_tries_again_when_main_moved_after_the_branch_s_work_was_found_on_it(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain, laterMain, laterMain, laterMain, retestedCommit}
	s.merged = []string{mainTree, mainTree, mainTree, mergedTree}
	s.rebased = []string{retestedCommit}

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: retestedCommit, Tests: 1}, got, "expected the second round's commit landed")
	want := slices.Concat(s.calling(first, started(), lookedThrough(), []step{readMainChecked}), s.calling(second, anew(), tried(), moving(), removal()))
	require.Equal(t, want, s.calls, "expected a second round")
}

func TestLand_stops_when_main_cannot_be_read_after_the_branch_s_work_was_found_on_it(t *testing.T) {
	s := newStandIn(t)
	s.merged = []string{mainTree}
	broke := errors.New("broke")
	failing := s.calling(first, started(), lookedThrough(), []step{readMainChecked})
	s.failLast(failing, broke)

	got, err := s.land(t)

	require.ErrorIs(t, err, broke, "expected the read's error kept")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, slices.Concat(failing, s.calling(first, removal())), s.calls, "expected the worktree removed")
}

func TestLand_says_landed_when_main_moves_during_the_checks_to_hold_the_branch_s_work(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain}
	s.merged = []string{mergedTree, mainTree}
	s.verdicts = []verdict{{passed: false, log: logFile, runs: 1}}

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to have landed")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: laterMain, Tests: 1}, got, "expected the new main landed")
	want := slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), lookedThrough(), []step{readMainChecked, removeTree}))
	require.Equal(t, want, s.calls, "expected no second run")
	require.Empty(t, s.warn.String(), "expected no warning")
}

func TestLand_tests_the_branch_again_when_main_moved_during_the_checks(t *testing.T) {
	for _, tc := range []struct {
		name   string
		passed bool // what the first run says
	}{
		{name: "from a pass", passed: true},
		{name: "from a fail", passed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, laterMain, laterMain, laterMain, laterMain, retestedCommit}
			s.verdicts = []verdict{{passed: tc.passed, log: logFile, runs: 1}, {passed: true, log: secondLog, runs: 1}}

			got, err := s.land(t)

			require.NoError(t, err, "expected the branch to land")
			require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: retestedCommit, Tests: 2}, got, "expected the second round's commit landed")
			want := slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), tried(), moving(), removal()))
			require.Equal(t, want, s.calls, "expected a second round in the same worktree")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

func TestLand_goes_on_for_as_long_as_main_moves_during_the_checks(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain, laterMain, latestMain, latestMain, latestMain, latestMain, lastCommit}

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: lastCommit, Tests: 3}, got, "expected the third round's commit landed")
	want := slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), tried()), s.calling(third, anew(), tried(), moving(), removal()))
	require.Equal(t, want, s.calls, "expected three rounds")
}

func TestLand_says_failed_with_the_last_run_s_log_and_every_run_counted(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain}
	s.verdicts = []verdict{{passed: false, log: logFile, runs: 1}, {passed: false, log: secondLog, runs: 1}}

	got, err := s.land(t)

	require.NoError(t, err, "expected a failed branch to be no error")
	require.Equal(t, outcome{Outcome: "failed", Branch: "fonts", Onto: laterMain, Log: secondLog, Tests: 2}, got, "expected the failed outcome of the second round")
	want := slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), tried(), removal()))
	require.Equal(t, want, s.calls, "expected no third run and no merge")
}

func TestLand_says_conflict_with_the_new_main_and_the_runs_before_it(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain}
	s.conflicted = "fonts.txt\x00"
	rebased := slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), rebasing()))
	s.failLast(rebased, errors.New("the rebase stopped"))

	got, err := s.land(t)

	require.NoError(t, err, "expected a conflict to be no error")
	require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: laterMain, Files: []string{"fonts.txt"}, Tests: 1}, got, "expected the conflict outcome")
	require.Equal(t, slices.Concat(rebased, s.calling(second, []step{listConflicts, removeTree})), s.calls, "expected no second check and no further look at main")
}

func TestLand_does_not_check_again_a_commit_that_a_later_rebase_makes(t *testing.T) {
	again := round{onto: laterMain, tested: testedCommit}
	for _, tc := range []struct {
		name   string
		passed bool // what the only run says
		want   outcome
		then   []step // after the look at main of the second round
	}{
		{
			name:   "the run passed",
			passed: true,
			want:   outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1},
			then:   slices.Concat(moving(), removal()),
		},
		{
			name:   "the run failed",
			passed: false,
			want:   outcome{Outcome: "failed", Branch: "fonts", Onto: laterMain, Log: logFile, Tests: 1},
			then:   removal(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, laterMain, laterMain, laterMain, laterMain, testedCommit}
			s.rebased = []string{testedCommit}
			s.verdicts = []verdict{{passed: tc.passed, log: logFile, runs: 1}}

			got, err := s.land(t)

			require.NoError(t, err, "expected the branch to be settled")
			require.Equal(t, tc.want, got, "expected the verdict of the only run")
			want := slices.Concat(s.calling(first, overtaken()), s.calling(again, anew(), rebasing(), []step{readRebased, readMainChecked}, tc.then))
			require.Equal(t, want, s.calls, "expected no second check")
		})
	}
}

func TestLand_takes_what_it_found_on_a_main_that_is_back_where_it_was(t *testing.T) {
	for _, tc := range []struct {
		name         string
		firstPassed  bool // what the run on the first main says
		secondPassed bool // what the run on the other main says
		want         outcome
		then         []step // after the look at main of the third round
	}{
		{
			name:         "the run there passed",
			firstPassed:  true,
			secondPassed: false,
			want:         outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 2},
			then:         slices.Concat(moving(), removal()),
		},
		{
			name:         "the run there failed",
			firstPassed:  false,
			secondPassed: true,
			want:         outcome{Outcome: "failed", Branch: "fonts", Onto: mainCommit, Log: logFile, Tests: 2},
			then:         removal(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, laterMain, laterMain, mainCommit, mainCommit, mainCommit, mainCommit, testedCommit}
			s.verdicts = []verdict{{passed: tc.firstPassed, log: logFile, runs: 1}, {passed: tc.secondPassed, log: secondLog, runs: 1}}

			got, err := s.land(t)

			require.NoError(t, err, "expected the branch to be settled")
			require.Equal(t, tc.want, got, "expected the verdict of the first run")
			want := slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), tried()), s.calling(first, anew(), []step{readMainChecked}, tc.then))
			require.Equal(t, want, s.calls, "expected no third rebase or check")
		})
	}
}

func TestLand_does_not_merge_over_a_main_moved_back_after_the_look_for_uncommitted_work(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, mainCommit, laterMain, laterMain, laterMain, laterMain, retestedCommit}

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: retestedCommit, Tests: 2}, got, "expected the second round's commit landed")
	want := slices.Concat(s.calling(first, started(), tried(), upTo(moving(), readMainToMove)), s.calling(second, anew(), tried(), moving(), removal()))
	require.Equal(t, want, s.calls, "expected no merge in the first round")
}

func TestLand_tests_the_branch_again_when_main_moved_before_the_merge(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, mainCommit, mainCommit, laterMain, laterMain, laterMain, laterMain, retestedCommit}
	refused := s.calling(first, upTo(landed(), merge))
	s.failLast(refused, errors.New("not possible to fast-forward"))

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: retestedCommit, Tests: 2}, got, "expected the second round's commit landed")
	want := slices.Concat(refused, s.calling(first, []step{readMainMerged}), []string{s.containsCall(first, laterMain)}, s.calling(first, lookedAfter()), s.calling(second, anew(), tried(), moving(), removal()))
	require.Equal(t, want, s.calls, "expected a second round")
}

func TestLand_stops_when_main_cannot_be_read_after_a_refused_merge(t *testing.T) {
	s := newStandIn(t)
	refused, broke := errors.New("the merge was refused"), errors.New("broke")
	s.failLast(s.calling(first, upTo(landed(), merge)), refused)
	s.failLast(s.calling(first, upTo(landed(), readMainMerged)), broke)

	got, err := s.land(t)

	require.ErrorIs(t, err, refused, "expected the merge's error kept")
	require.ErrorIs(t, err, broke, "expected the read's error kept")
	require.ErrorIs(t, err, errAfterMerge, "expected it marked as after the merge")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(landed(), readMainMerged), removal()), s.calls, "expected the worktree removed")
}

// Main did not move, so a stop is still the reason to give. The calls of it are
// in the row "moving main".
func TestLand_does_not_mark_a_failed_merge_that_left_main_where_it_was(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit}
	broke := errors.New("broke")
	s.failLast(s.calling(first, upTo(landed(), merge)), broke)

	_, err := s.land(t)

	require.ErrorIs(t, err, broke, "expected the merge's error kept")
	require.NotErrorIs(t, err, errAfterMerge, "expected it not marked as after the merge")
}

// The merge failed and main does not have the tested commit, but the main
// checkout holds changes to what the branch changes.
func TestLand_stops_when_a_failed_merge_left_changes_in_the_main_checkout(t *testing.T) {
	const (
		oneLeft = "\nfonts.txt has uncommitted changes in /owner/shop\nthe merge did not move main, but may have left the branch's changes to fonts.txt in /owner/shop"
		twoLeft = "\nfonts.txt, icons.txt have uncommitted changes in /owner/shop\nthe merge did not move main, but may have left the branch's changes to fonts.txt, icons.txt in /owner/shop"
	)
	for _, tc := range []struct {
		name  string
		mains []string
		asked []string // whether main, which moved, holds the tested commit
		files string   // what the tested commit changes
		left  string   // git's status of the main checkout after the merge
		last  string   // the last two lines of the error
	}{
		{name: "with main where it was", mains: []string{mainCommit}, asked: []string{}, files: "fonts.txt\x00", left: "M  fonts.txt\x00", last: oneLeft},
		{name: "with main moved by somebody else", mains: []string{mainCommit, mainCommit, mainCommit, laterMain}, asked: []string{call(mainCheckout, "merge-base", "--is-ancestor", testedCommit, laterMain)}, files: "fonts.txt\x00", left: "M  fonts.txt\x00", last: oneLeft},
		{name: "with two files left", mains: []string{mainCommit}, asked: []string{}, files: "fonts.txt\x00icons.txt\x00", left: "M  fonts.txt\x00A  icons.txt\x00", last: twoLeft},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = tc.mains
			s.changed = tc.files
			s.statuses = []string{"", "", tc.left}
			refused := errors.New("the merge was refused")
			s.failLast(s.calling(first, upTo(landed(), merge)), refused)

			got, err := s.land(t)

			require.ErrorIs(t, err, errUncommitted, "expected the changes found")
			require.ErrorIs(t, err, refused, "expected the merge's error kept")
			require.ErrorIs(t, err, errAfterMerge, "expected it marked as after the merge")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.True(t, strings.HasSuffix(err.Error(), tc.last), "expected the files and then what the merge left, last, got %q", err.Error())
			require.Equal(t, outcome{}, got, "expected no outcome")
			want := slices.Concat(s.calling(first, upTo(landed(), readMainMerged)), tc.asked, s.calling(first, lookedAfter(), removal()))
			require.Equal(t, want, s.calls, "expected a look at the main checkout and no second round")
		})
	}
}

func TestLand_stops_when_it_cannot_tell_what_a_failed_merge_left(t *testing.T) {
	for _, tc := range []struct {
		name string
		step step
	}{
		{name: "listing what the branch changes", step: listChangedAfter},
		{name: "reading the main checkout's status", step: readStatusAfter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit}
			refused, broke := errors.New("the merge was refused"), errors.New("broke")
			steps := slices.Concat(upTo(landed(), readMainMerged), lookedAfter())
			s.failLast(s.calling(first, upTo(steps, merge)), refused)
			s.failLast(s.calling(first, upTo(steps, tc.step)), broke)

			got, err := s.land(t)

			require.ErrorIs(t, err, refused, "expected the merge's error kept")
			require.ErrorIs(t, err, broke, "expected the look's error kept")
			require.ErrorIs(t, err, errAfterMerge, "expected it marked as after the merge")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, "the merge did not move main, but may have left the branch's changes in /owner/shop", lastLine(err.Error()), "expected what the merge may have left, last")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(first, upTo(steps, tc.step), removal()), s.calls, "expected the worktree removed")
		})
	}
}

func TestLand_stops_at_a_step_that_fails(t *testing.T) {
	for _, tc := range []struct {
		name string
		step step
		then []step
	}{
		{name: "finding the common folder", step: findCommon},
		{name: "listing the worktrees", step: listWorktrees},
		{name: "looking for the branch", step: findBranch},
		{name: "reading what the main checkout has out", step: readHead},
		{name: "reading main", step: readMain},
		{name: "looking for the script of checks", step: findScript},
		{name: "looking for a merge commit on the branch", step: listMerges},
		{name: "adding the worktree", step: addTree},
		{name: "merging the branch into main, other than at a conflict", step: mergeBranch, then: removal()},
		{name: "reading main's tree", step: readMainTree, then: removal()},
		{name: "rebasing, with no file in conflict", step: rebase, then: []step{listConflicts, removeTree}},
		{name: "reading the rebased commit", step: readRebased, then: removal()},
		{name: "listing what the branch changes", step: listChanged, then: removal()},
		{name: "reading the main checkout's status", step: readStatus, then: removal()},
		{name: "running the checks", step: runCheck, then: removal()},
		{name: "reading main after the checks", step: readMainChecked, then: removal()},
		{name: "reading again what the main checkout has out", step: readHeadToMove, then: removal()},
		{name: "listing again what the branch changes", step: listChangedAgain, then: removal()},
		{name: "reading the status again", step: readStatusAgain, then: removal()},
		{name: "reading what the main checkout has out at the merge", step: readHeadAtMerge, then: removal()},
		{name: "reading main before the merge", step: readMainToMove, then: removal()},
		{name: "moving main", step: merge, then: slices.Concat([]step{readMainMerged}, lookedAfter(), removal())},
		{name: "reading main after the merge", step: readMainMerged, then: removal()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit}
			broke := errors.New("broke")
			failing := s.calling(first, upTo(landed(), tc.step))
			s.failLast(failing, broke)

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the step's error kept")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, slices.Concat(failing, s.calling(first, tc.then)), s.calls, "expected these steps")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

func TestLand_stops_at_a_step_of_the_new_start_that_fails(t *testing.T) {
	for _, tc := range []struct {
		name string
		step step
	}{
		{name: "reading what the main checkout has out", step: readHeadAnew},
		{name: "reading the new main", step: readMainAnew},
		{name: "looking for a merge commit on the branch", step: listMerges},
		{name: "resetting the worktree", step: resetTree},
		{name: "cleaning the worktree", step: cleanTree},
		{name: "checking out the new main's commit", step: checkOutMain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, laterMain}
			broke := errors.New("broke")
			failing := slices.Concat(s.calling(first, overtaken()), s.calling(second, upTo(anew(), tc.step)))
			s.failLast(failing, broke)

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the step's error kept")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, slices.Concat(failing, s.calling(first, removal())), s.calls, "expected the worktree removed")
			require.Empty(t, s.warn.String(), "expected no warning")
		})
	}
}

func TestLand_stops_when_the_files_in_conflict_cannot_be_listed(t *testing.T) {
	s := newStandIn(t)
	stopped, broke := errors.New("the rebase stopped"), errors.New("broke")
	s.failLast(s.calling(first, started(), rebasing()), stopped)
	s.failLast(s.calling(first, started(), rebasing(), []step{listConflicts}), broke)

	got, err := s.land(t)

	require.ErrorIs(t, err, stopped, "expected the rebase's error kept")
	require.ErrorIs(t, err, broke, "expected the list's error kept")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, started(), rebasing(), []step{listConflicts, removeTree}), s.calls, "expected the worktree removed")
}

// The ended rebase leaves a file in conflict in the index.
func TestLand_does_not_say_conflict_for_a_rebase_that_was_ended_at_its_limit(t *testing.T) {
	s := newStandIn(t)
	s.conflicted = "fonts.txt\x00"
	s.failLast(s.calling(first, started(), rebasing()), fmt.Errorf("git rebase: %w", errOverdue))

	got, err := s.land(t)

	require.ErrorIs(t, err, errOverdue, "expected the rebase's error")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.call(removeTree, first), s.calls[len(s.calls)-1], "expected the worktree removed")
}

func TestLand_looks_for_uncommitted_work_again_after_a_run(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mains []string
		calls func(*standIn) []string
	}{
		{
			name:  "before moving main",
			mains: []string{mainCommit},
			calls: func(s *standIn) []string {
				return s.calling(first, upTo(landed(), readStatusAgain), removal())
			},
		},
		{
			name:  "before the next run",
			mains: []string{mainCommit, laterMain},
			calls: func(s *standIn) []string {
				return slices.Concat(s.calling(first, overtaken()), s.calling(second, anew(), upTo(tried(), readStatus), removal()))
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = tc.mains
			s.statuses = []string{"", " M fonts.txt\x00"}

			got, err := s.land(t)

			require.Error(t, err, "expected no landing over uncommitted work")
			require.Equal(t, "fonts.txt has uncommitted changes in "+mainCheckout, lastLine(err.Error()), "expected the reason last")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, tc.calls(s), s.calls, "expected no further run and no merge")
		})
	}
}

func TestLand_goes_no_further_unless_the_main_checkout_still_has_main_out(t *testing.T) {
	toMove := slices.Concat(upTo(landed(), readHeadToMove), removal())
	toMerge := slices.Concat(upTo(landed(), readHeadAtMerge), removal())
	toStartAnew := slices.Concat(overtaken(), []step{readHeadAnew}, removal())
	const main, older = "refs/heads/main", "refs/heads/older"
	olderOut := mainCheckout + " has older checked out, not main"
	for _, tc := range []struct {
		name   string
		mains  []string
		heads  []string
		status string // git's status of the main checkout after the run
		reason string
		steps  []step
	}{
		{name: "another branch before the move", mains: []string{mainCommit}, heads: []string{main, older}, status: "", reason: olderOut, steps: toMove},
		{name: "another branch with uncommitted work before the move", mains: []string{mainCommit}, heads: []string{main, older}, status: " M fonts.txt\x00", reason: olderOut, steps: toMove},
		{name: "a branch with a slash in its name before the move", mains: []string{mainCommit}, heads: []string{main, "refs/heads/feature/older"}, status: "", reason: mainCheckout + " has feature/older checked out, not main", steps: toMove},
		{name: "a detached HEAD before the move", mains: []string{mainCommit}, heads: []string{main, "HEAD"}, status: "", reason: mainCheckout + " has no branch checked out", steps: toMove},
		{name: "another branch after the look for uncommitted work", mains: []string{mainCommit}, heads: []string{main, main, older}, status: "", reason: olderOut, steps: toMerge},
		{name: "another branch before the next round", mains: []string{mainCommit, laterMain}, heads: []string{main, older}, status: "", reason: olderOut, steps: toStartAnew},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = tc.mains
			s.heads = tc.heads
			s.statuses = []string{"", tc.status}

			got, err := s.land(t)

			require.Error(t, err, "expected no landing for %v", tc.heads)
			require.Equal(t, tc.reason, lastLine(err.Error()), "expected the reason last for %v", tc.heads)
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4, not a refusal, for %v", tc.heads)
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(first, tc.steps), s.calls, "expected no merge and no second run")
		})
	}
}

// git merge can end with status 0 and leave main where it was.
func TestLand_does_not_say_landed_when_the_merge_left_main_elsewhere(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit}

	got, err := s.land(t)

	require.Error(t, err, "expected no landing while main is not at the tested commit")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.ErrorIs(t, err, errAfterMerge, "expected it marked as after the merge")
	require.Equal(t, "main is at "+mainCommit+" after the merge, not at the tested commit "+testedCommit, lastLine(err.Error()), "expected the reason last")
	require.Equal(t, s.calling(first, upTo(landed(), readMainMerged), []step{askContains}, removal()), s.calls, "expected main asked whether it holds the commit")
}

// The merge has run, and main is not where it was read before it.
func TestLand_says_landed_when_main_holds_the_tested_commit_once_the_merge_has_run(t *testing.T) {
	failed := errors.New("the hook failed")
	ended := fmt.Errorf("the hook failed: %w", errOverdue)
	for _, tc := range []struct {
		name     string
		after    string // where main is read after the merge
		contains bool
		fails    []step // the steps that fail
		err      error  // what each of them fails with
		asks     bool   // whether main is asked for the commit
		warned   func(t *testing.T, warnings string)
	}{
		{name: "another commit came on top", after: laterMain, contains: true, fails: []step{}, err: nil, asks: true, warned: requireNoWarning},
		{name: "the merge failed once main was at the commit", after: testedCommit, contains: false, fails: []step{merge}, err: failed, asks: false, warned: requireGitsError},
		{name: "the merge was ended at its limit once main was at the commit", after: testedCommit, contains: false, fails: []step{merge}, err: ended, asks: false, warned: requireGitsError},
		{name: "the merge failed and another commit came on top", after: laterMain, contains: true, fails: []step{merge}, err: failed, asks: true, warned: requireGitsError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, mainCommit, mainCommit, tc.after}
			s.contains = tc.contains
			s.stopAt(landed(), tc.fails, tc.err)

			got, err := s.land(t)

			require.NoError(t, err, "expected the branch to have landed")
			require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the tested commit landed")
			require.Equal(t, s.afterMerge(tc.after, tc.asks), s.calls, "expected these steps")
			tc.warned(t, s.warn.String())
		})
	}
}

func requireNoWarning(t *testing.T, warnings string) {
	t.Helper()
	require.Empty(t, warnings, "expected no warning")
}

// requireGitsError expects the error of the git that failed among the warnings.
func requireGitsError(t *testing.T, warnings string) {
	t.Helper()
	require.Contains(t, warnings, "the hook failed", "expected git's error as a warning")
}

// afterMerge is the calls of a landing that reads main at after once it has
// merged, and asks it for the tested commit when asks says so.
func (s *standIn) afterMerge(after string, asks bool) []string {
	calls := s.calling(first, upTo(landed(), readMainMerged))
	if asks {
		calls = append(calls, s.containsCall(first, after))
	}
	return append(calls, s.calling(first, removal())...)
}

func TestLand_marks_an_error_that_comes_once_the_merge_has_run(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after string // where main is read after the merge
		fails func(s *standIn) []string
		asks  bool
	}{
		{name: "main cannot be read", after: testedCommit, asks: false, fails: func(s *standIn) []string {
			return s.calling(first, upTo(landed(), readMainMerged))
		}},
		{name: "main cannot be asked for the commit", after: laterMain, asks: true, fails: func(s *standIn) []string {
			return append(s.calling(first, upTo(landed(), readMainMerged)), s.containsCall(first, laterMain))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, mainCommit, mainCommit, tc.after}
			broke := errors.New("broke")
			s.failLast(tc.fails(s), broke)

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the failure kept")
			require.ErrorIs(t, err, errAfterMerge, "expected it marked as after the merge")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.afterMerge(tc.after, tc.asks), s.calls, "expected these steps")
		})
	}
}

func TestLand_says_landed_with_a_warning_when_the_worktree_cannot_be_removed(t *testing.T) {
	s := newStandIn(t)
	s.failLast(s.calling(first, landed()), errors.New("the worktree is locked"))

	got, err := s.land(t)

	require.NoError(t, err, "expected the landing to stand")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the landed outcome")
	require.Equal(t, s.calling(first, landed()), s.calls, "expected these steps")
	require.Contains(t, s.warn.String(), "the worktree is locked", "expected the removal's failure as a warning")
}

func TestLand_runs_no_merge_once_it_is_stopped_right_before_it(t *testing.T) {
	s := newStandIn(t)
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	last := len(upTo(landed(), readMainToMove))

	got, err := land(ctx, s.cancellingAt(t, last, stop), s.check, withSignals(s.look), &workLock{}, s.cacheDir, repoDir, "fonts", &s.warn)

	require.ErrorIs(t, err, errStopped, "expected the run stopped")
	require.NotErrorIs(t, err, errAfterMerge, "expected no merge to have run")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(landed(), readMainToMove), removal()), s.calls, "expected no merge and the worktree removed")
	require.Empty(t, s.warn.String(), "expected no warning")
}

// cancellingAt is the stand-in's git, which calls stop during the call that
// makes count calls.
func (s *standIn) cancellingAt(t *testing.T, count int, stop context.CancelFunc) gitFunc {
	t.Helper()
	git := s.git(t)
	return func(dir string, args ...string) ([]byte, error) {
		t.Helper()
		out, err := git(dir, args...)
		cancelIf(len(s.calls) == count, stop)
		return out, err
	}
}

func cancelIf(now bool, stop context.CancelFunc) {
	if now {
		stop()
	}
}

// stopAt makes git stop with err at each of names in the steps of the first
// round.
func (s *standIn) stopAt(steps, names []step, err error) {
	for _, name := range names {
		s.failLast(s.calling(first, upTo(steps, name)), err)
	}
}

func TestLand_stops_when_the_worktree_of_a_branch_that_did_not_land_cannot_be_removed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fails []step // the steps that fail before the removal
		steps []step
	}{
		{name: "after checks that failed", steps: slices.Concat(started(), tried(), removal())},
		{name: "after a conflict", fails: []step{rebase}, steps: slices.Concat(started(), rebasing(), []step{listConflicts, removeTree})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.verdicts = []verdict{{passed: false, log: logFile, runs: 1}}
			s.conflicted = "fonts.txt\x00"
			s.stopAt(tc.steps, tc.fails, errors.New("stopped"))
			broke := errors.New("the worktree is locked")
			s.failLast(s.calling(first, tc.steps), broke)

			got, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the removal's error")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(first, tc.steps), s.calls, "expected these steps")
		})
	}
}

func TestLand_warns_of_a_removal_that_fails_after_a_failed_step(t *testing.T) {
	s := newStandIn(t)
	broke := errors.New("broke")
	s.failLast(s.calling(first, started(), rebasing()), broke)
	s.failLast(s.calling(first, started(), rebasing(), []step{listConflicts, removeTree}), errors.New("the worktree is locked"))

	got, err := s.land(t)

	require.ErrorIs(t, err, broke, "expected the failed step's error")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Contains(t, s.warn.String(), "the worktree is locked", "expected the removal's failure as a warning")
}

func TestLand_removes_the_tree_folder_that_a_failed_add_made(t *testing.T) {
	s := newStandIn(t)
	broke := errors.New("the post-checkout hook failed")
	s.failLast(s.calling(first, started()), broke)
	s.leaves = true

	_, err := s.land(t)

	require.ErrorIs(t, err, broke, "expected the add's error")
	require.Equal(t, s.calling(first, started(), removal()), s.calls, "expected these steps")
}

func TestLand_names_its_folder_by_the_real_path_of_the_common_folder(t *testing.T) {
	s := newStandIn(t)
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(filepath.Dir(s.common), link), "expected a link to the main checkout")
	s.common = filepath.Join(link, ".git")

	_, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, s.calling(first, landed()), s.calls, "expected the worktree and logs of the real path")
}
