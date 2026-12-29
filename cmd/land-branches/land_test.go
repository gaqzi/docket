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

	// What a later round meets: main as others left it, the commit of fonts
	// rebased onto it and the log of that run.
	laterMain      = "4444444444444444444444444444444444444444"
	retestedCommit = "5555555555555555555555555555555555555555"
	latestMain     = "6666666666666666666666666666666666666666"
	lastCommit     = "7777777777777777777777777777777777777777"
	secondLog      = "/logs/run-2"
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
	rebased    []string      // the commits the rebases make
	statuses   []string      // git's status of the main checkout
	conflicted string        // git's list of the files in conflict
	fails      map[int]error // by the call's place in calls
	leaves     bool          // git worktree add makes the tree folder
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
		rebased:  []string{testedCommit, retestedCommit, lastCommit},
		statuses: []string{""},
		fails:    map[int]error{},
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
	addTree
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
	readHeadAnew
	readMainAnew
	resetTree
	cleanTree
	checkOutBranch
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
	return []step{findCommon, listWorktrees, findBranch, readHead, readMain, findScript, addTree}
}

// tried is the steps of a round up to and with the look at main after its check.
func tried() []step {
	return []step{rebase, readRebased, listChanged, readStatus, runCheck, readMainChecked}
}

// moving is the steps that put a round's commit on main.
func moving() []step {
	return []step{readHeadToMove, listChangedAgain, readStatusAgain, readHeadAtMerge, readMainToMove, merge, readMainMerged}
}

// anew is the steps between a round that main overtook and the next rebase.
func anew() []step {
	return []step{readHeadAnew, readMainAnew, resetTree, cleanTree, checkOutBranch}
}

func removal() []step {
	return []step{removeTree}
}

// landed is every step of a branch that lands at once.
func landed() []step {
	return slices.Concat(started(), tried(), moving(), removal())
}

// overtaken is every step up to the rebase of the second round.
func overtaken() []step {
	return slices.Concat(started(), tried(), anew())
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
		addTree:          call(mainCheckout, "worktree", "add", "--quiet", "--detach", s.tree, fontsCommit),
		rebase:           call(s.tree, "rebase", "--quiet", "--no-update-refs", "--no-rebase-merges", "--no-rerere-autoupdate", "--reapply-cherry-picks", "--empty=drop", at.onto),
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
		readHeadAnew:     headName,
		readMainAnew:     showMain,
		resetTree:        call(s.tree, "reset", "--quiet", "--hard", "--no-recurse-submodules"),
		cleanTree:        call(s.tree, "clean", "--quiet", "-d", "--force", "--force"),
		checkOutBranch:   call(s.tree, "checkout", "--quiet", "--detach", "--no-recurse-submodules", fontsCommit),
		removeTree:       call(mainCheckout, "worktree", "remove", "--force", s.tree),
	}[name]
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
		if err != nil {
			return nil, err
		}
		return []byte(s.answer(t, args)), nil
	}
}

// answer is what a git that works writes for args.
func (s *standIn) answer(t *testing.T, args []string) string {
	t.Helper()
	switch args[0] {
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
	case "diff":
		return s.conflicted
	case "diff-tree":
		return "fonts.txt\x00"
	case "status":
		return next(&s.statuses)
	case "merge":
		return ""
	case "rebase", "reset", "clean", "checkout":
		return ""
	}
	t.Errorf("expected no such git call, got %q", args)
	return ""
}

func (s *standIn) revParse(what string) string {
	switch what {
	case "--path-format=absolute":
		return s.common + "\n"
	case "--symbolic-full-name":
		return next(&s.heads) + "\n"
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
	return land(s.git(t), s.check, s.cacheDir, repoDir, "fonts", &s.warn)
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

func TestLand_says_which_files_a_branch_conflicts_in_without_checking_it(t *testing.T) {
	s := newStandIn(t)
	s.failLast(s.calling(first, started(), []step{rebase}), errors.New("the rebase stopped"))
	s.conflicted = "a.txt\x00docs/b c.txt\x00"

	got, err := s.land(t)

	require.NoError(t, err, "expected a conflict to be no error")
	require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: mainCommit, Files: []string{"a.txt", "docs/b c.txt"}, Tests: 0}, got, "expected the conflict outcome")
	require.Equal(t, s.calling(first, started(), []step{rebase, listConflicts, removeTree}), s.calls, "expected the worktree removed and no check")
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
			want := slices.Concat(s.calling(first, overtaken()), s.calling(second, tried(), moving(), removal()))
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
	want := slices.Concat(s.calling(first, overtaken()), s.calling(second, tried(), anew()), s.calling(third, tried(), moving(), removal()))
	require.Equal(t, want, s.calls, "expected three rounds")
}

func TestLand_says_failed_with_the_last_run_s_log_and_every_run_counted(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain}
	s.verdicts = []verdict{{passed: false, log: logFile, runs: 1}, {passed: false, log: secondLog, runs: 1}}

	got, err := s.land(t)

	require.NoError(t, err, "expected a failed branch to be no error")
	require.Equal(t, outcome{Outcome: "failed", Branch: "fonts", Onto: laterMain, Log: secondLog, Tests: 2}, got, "expected the failed outcome of the second round")
	want := slices.Concat(s.calling(first, overtaken()), s.calling(second, tried(), removal()))
	require.Equal(t, want, s.calls, "expected no third run and no merge")
}

func TestLand_says_conflict_with_the_new_main_and_the_runs_before_it(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit, laterMain}
	s.conflicted = "fonts.txt\x00"
	rebased := slices.Concat(s.calling(first, overtaken()), s.calling(second, []step{rebase}))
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
			want := slices.Concat(s.calling(first, overtaken()), s.calling(again, []step{rebase, readRebased, readMainChecked}, tc.then))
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
			want := slices.Concat(s.calling(first, overtaken()), s.calling(second, tried(), anew()), s.calling(first, []step{readMainChecked}, tc.then))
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
	want := slices.Concat(s.calling(first, started(), tried(), upTo(moving(), readMainToMove), anew()), s.calling(second, tried(), moving(), removal()))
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
	want := slices.Concat(refused, s.calling(first, []step{readMainMerged}, anew()), s.calling(second, tried(), moving(), removal()))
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
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(landed(), readMainMerged), removal()), s.calls, "expected the worktree removed")
}

// A refused merge with main where it was is the row "moving main": its error
// stops the run, with no second one.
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
		{name: "adding the worktree", step: addTree},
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
		{name: "moving main", step: merge, then: []step{readMainMerged, removeTree}},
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
		{name: "resetting the worktree", step: resetTree},
		{name: "cleaning the worktree", step: cleanTree},
		{name: "checking out the branch's commit", step: checkOutBranch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.mains = []string{mainCommit, laterMain}
			broke := errors.New("broke")
			failing := s.calling(first, upTo(overtaken(), tc.step))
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
	s.failLast(s.calling(first, started(), []step{rebase}), stopped)
	s.failLast(s.calling(first, started(), []step{rebase, listConflicts}), broke)

	got, err := s.land(t)

	require.ErrorIs(t, err, stopped, "expected the rebase's error kept")
	require.ErrorIs(t, err, broke, "expected the list's error kept")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, started(), []step{rebase, listConflicts, removeTree}), s.calls, "expected the worktree removed")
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
				return slices.Concat(s.calling(first, overtaken()), s.calling(second, upTo(tried(), readStatus), removal()))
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
	toStartAnew := slices.Concat(upTo(overtaken(), readHeadAnew), removal())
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

// git merge can end with status 0 and leave main where it was, as with
// branch.main.mergeOptions=--squash.
func TestLand_does_not_say_landed_when_the_merge_left_main_elsewhere(t *testing.T) {
	s := newStandIn(t)
	s.mains = []string{mainCommit}

	got, err := s.land(t)

	require.Error(t, err, "expected no landing while main is not at the tested commit")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Contains(t, lastLine(err.Error()), "main", "expected the reason to name main")
	require.Contains(t, lastLine(err.Error()), testedCommit, "expected the reason to name the tested commit")
	require.Equal(t, s.calling(first, landed()), s.calls, "expected main read after the merge")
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

// stopAt makes git stop, as at a conflict, at each of names in the steps of the
// first round.
func (s *standIn) stopAt(steps, names []step) {
	for _, name := range names {
		s.failLast(s.calling(first, upTo(steps, name)), errors.New("stopped"))
	}
}

func TestLand_stops_when_the_worktree_of_a_branch_that_did_not_land_cannot_be_removed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fails []step // the steps that fail before the removal
		steps []step
	}{
		{name: "after checks that failed", steps: slices.Concat(started(), tried(), removal())},
		{name: "after a conflict", fails: []step{rebase}, steps: slices.Concat(started(), []step{rebase, listConflicts, removeTree})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.verdicts = []verdict{{passed: false, log: logFile, runs: 1}}
			s.conflicted = "fonts.txt\x00"
			s.stopAt(tc.steps, tc.fails)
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
	s.failLast(s.calling(first, started(), []step{rebase}), broke)
	s.failLast(s.calling(first, started(), []step{rebase, listConflicts, removeTree}), errors.New("the worktree is locked"))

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
		{name: "the add left it behind", thereBefore: false, calls: slices.Concat(started(), removal())},
		{name: "it was there before the add", thereBefore: true, calls: started()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			makeFolderIf(t, tc.thereBefore, s.tree)
			broke := errors.New("the post-checkout hook failed")
			s.failLast(s.calling(first, started()), broke)
			s.leaves = true

			_, err := s.land(t)

			require.ErrorIs(t, err, broke, "expected the add's error")
			require.Equal(t, s.calling(first, tc.calls), s.calls, "expected these steps")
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
	require.Equal(t, s.calling(first, landed()), s.calls, "expected the worktree and logs of the real path")
}
