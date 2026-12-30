package main

// One landing at a time in a repository: what a run does while another has the
// turn, and once the turn comes to it.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

const waitingLine = "waiting for another landing in this repository\n"

// foundPlaces is the steps before a run has its turn.
func foundPlaces() []step {
	return upTo(started(), listWorktrees)
}

// holdLock takes the lock of the file at path, as another run does, and returns
// the file that holds it.
func holdLock(t *testing.T, path string) *os.File {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700), "expected the folder of the lock")
	file, free := lockNow(t, path, syscall.LOCK_EX)
	require.True(t, free, "expected the lock %s taken", path)
	return file
}

// giveUp gives up the lock that file holds, unless that has been done.
func giveUp(t *testing.T, file *os.File) {
	t.Helper()
	if err := file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		t.Errorf("expected the lock given up: %v", err)
	}
}

// landWaiting lands beside the test. t's context ends before the test waits for
// it, so that a run that still waits then is stopped.
func (s *standIn) landWaiting(ctx context.Context, t *testing.T, check checkFunc) <-chan landing {
	t.Helper()
	git := s.git(t)
	return runBeside(t, func() landing {
		got, err := land(ctx, git, check, withSignals(s.look), &workLock{}, s.cacheDir, repoDir, "fonts", &s.warn)
		return landing{got: got, err: err}
	})
}

// The minute on the test's clock is many looks at the lock.
func TestLand_waits_for_the_run_that_holds_the_lock_and_only_then_looks_at_the_repository(t *testing.T) {
	s := newStandIn(t)
	held := holdLock(t, lockFile(s.tree))

	synctest.Test(t, func(t *testing.T) {
		ended := s.landWaiting(t.Context(), t, s.check)
		<-time.After(time.Minute)
		synctest.Wait()
		require.Equal(t, s.calling(first, foundPlaces()), s.calls, "expected only the folders looked for while the other run has the turn")
		require.Equal(t, waitingLine, s.warn.String(), "expected the wait said once")

		giveUp(t, held)
		got := await(t, ended, time.Minute)

		require.NoError(t, got.err, "expected the branch to land")
		require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got.got, "expected the landed outcome")
		require.Equal(t, s.calling(first, landed()), s.calls, "expected every step of the landing after the wait")
		require.Equal(t, waitingLine, s.warn.String(), "expected nothing more said")
	})
}

// unseenStop is a context that can be stopped without its Done channel saying
// so: the stop that comes after the last look at Done, as the turn does.
type unseenStop struct {
	done    <-chan struct{}
	err     func() error // of the context Done comes from
	stopped *atomic.Bool
}

func (c unseenStop) Deadline() (time.Time, bool) { return time.Time{}, false }

func (c unseenStop) Done() <-chan struct{} { return c.done }

func (c unseenStop) Value(any) any { return nil }

func (c unseenStop) Err() error {
	if c.stopped.Load() {
		return context.Canceled
	}
	return c.err()
}

// What the other run has, or a killed one left: its script/test, the file of it
// and its worktree.
func TestLand_touches_nothing_when_stopped_before_its_turn_has_begun(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(t *testing.T, cancel context.CancelFunc, unseen *atomic.Bool, held *os.File)
	}{
		{name: "while it waits", stop: func(_ *testing.T, cancel context.CancelFunc, _ *atomic.Bool, _ *os.File) {
			cancel()
		}},
		{name: "as the turn comes", stop: func(t *testing.T, _ context.CancelFunc, unseen *atomic.Bool, held *os.File) {
			t.Helper()
			unseen.Store(true)
			giveUp(t, held)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, others := startLeft(t, waitingScript)
			s := newStandIn(t)
			content := groupOf(others[0], startTime(t, others[0]))
			s.leaveGroup(t, content)
			left := s.leaveTree(t)
			held := holdLock(t, lockFile(s.tree))

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				// A run that goes on waiting despite the stop gets its turn, and ends.
				defer giveUp(t, held)
				unseen := &atomic.Bool{}
				ended := s.landWaiting(unseenStop{done: ctx.Done(), err: ctx.Err, stopped: unseen}, t, s.check)
				synctest.Wait()

				tc.stop(t, cancel, unseen, held)
				got := await(t, ended, time.Minute)

				require.ErrorIs(t, got.err, errStopped, "expected the run stopped")
				require.Equal(t, "stopped", lastLine(got.err.Error()), "expected the reason last")
				require.Equal(t, []string{"stopped"}, saidStopped(got.err.Error()), "expected stopped said once, got %q", got.err)
				require.Equal(t, statusStopped, errorStatus(got.err), "expected status 4")
				require.Equal(t, outcome{}, got.got, "expected no outcome")
				require.Equal(t, s.calling(first, foundPlaces()), s.calls, "expected only the folders looked for")
				require.Equal(t, waitingLine, s.warn.String(), "expected the wait said once")
			})

			requireRunning(t, others)
			kept, err := os.ReadFile(groupFile(s.tree))
			require.NoError(t, err, "expected the group file kept")
			require.Equal(t, content, string(kept), "expected the group file as it was")
			require.FileExists(t, left, "expected the tree folder left")
		})
	}
}

// A lock on a file that is no longer at its path keeps nobody else out, so the
// turn is the lock of the file that is there. While the run goes on even a shared
// lock of that one is refused.
func TestLand_takes_its_turn_on_a_lock_file_made_anew_where_its_folder_was_removed(t *testing.T) {
	s := newStandIn(t)
	held := holdLock(t, lockFile(s.tree))
	var free []bool
	check := func(tree, logs string) (verdict, error) {
		free = append(free, lockIsFree(t, lockFile(s.tree), syscall.LOCK_SH))
		return s.check(tree, logs)
	}

	synctest.Test(t, func(t *testing.T) {
		ended := s.landWaiting(t.Context(), t, check)
		synctest.Wait()

		require.NoError(t, os.RemoveAll(filepath.Dir(s.tree)), "expected the folder removed")
		giveUp(t, held)
		got := await(t, ended, time.Minute)

		require.NoError(t, got.err, "expected the branch to land")
		require.Equal(t, []bool{false}, free, "expected the lock at the path held during the check")
	})
}

func TestLand_goes_on_waiting_when_another_holds_the_lock_file_made_anew(t *testing.T) {
	s := newStandIn(t)
	old := holdLock(t, lockFile(s.tree))

	synctest.Test(t, func(t *testing.T) {
		ended := s.landWaiting(t.Context(), t, s.check)
		synctest.Wait()

		require.NoError(t, os.Remove(lockFile(s.tree)), "expected the lock file removed")
		made := holdLock(t, lockFile(s.tree))
		giveUp(t, old)
		<-time.After(time.Minute)
		synctest.Wait()

		require.Equal(t, s.calling(first, foundPlaces()), s.calls, "expected the run still waiting")
		require.Equal(t, waitingLine, s.warn.String(), "expected the wait said once")
		giveUp(t, made)
		require.NoError(t, await(t, ended, time.Minute).err, "expected the branch to land")
	})
}

// A run that goes on holds git's lock at times, as its git does, so git's lock
// tells of a killed run only once the turn has come.
func TestLand_stops_at_a_held_git_lock_only_once_its_turn_has_come(t *testing.T) {
	s := newStandIn(t)
	held := holdLock(t, lockFile(s.tree))
	holdLock(t, gitLockFile(s.tree))

	synctest.Test(t, func(t *testing.T) {
		ended := s.landWaiting(t.Context(), t, s.check)
		<-time.After(time.Minute)
		synctest.Wait()
		require.Equal(t, waitingLine, s.warn.String(), "expected the run waiting")

		giveUp(t, held)
		got := await(t, ended, time.Minute)

		require.ErrorIs(t, got.err, errGitHeld, "expected the run stopped at git's lock")
		require.Equal(t, "a killed run's git, or something it started, still holds "+gitLockFile(s.tree), lastLine(got.err.Error()), "expected the reason last")
		require.Equal(t, statusStopped, errorStatus(got.err), "expected status 4")
		require.Equal(t, s.calling(first, foundPlaces()), s.calls, "expected nothing read after the folders")
	})
}

// brokenStderr is a stderr that cannot be written.
type brokenStderr struct{ err error }

func (w brokenStderr) Write([]byte) (int, error) { return 0, w.err }

func TestLand_stops_when_it_cannot_say_that_it_waits(t *testing.T) {
	s := newStandIn(t)
	held := holdLock(t, lockFile(s.tree))
	broke := errors.New("no space left on device")

	synctest.Test(t, func(t *testing.T) {
		// A run that goes on waiting gets its turn then, and ends.
		defer giveUp(t, held)
		git := s.git(t)
		ended := runBeside(t, func() landing {
			got, err := land(t.Context(), git, s.check, withSignals(s.look), &workLock{}, s.cacheDir, repoDir, "fonts", brokenStderr{err: broke})
			return landing{got: got, err: err}
		})

		got := await(t, ended, time.Minute)

		require.ErrorIs(t, got.err, broke, "expected the run stopped by the write")
		require.Equal(t, "say that the run waits for "+lockFile(s.tree)+": no space left on device", lastLine(got.err.Error()), "expected the reason last")
		require.Equal(t, statusStopped, errorStatus(got.err), "expected status 4")
		require.Equal(t, outcome{}, got.got, "expected no outcome")
		require.Equal(t, s.calling(first, foundPlaces()), s.calls, "expected only the folders looked for")
	})
}

// waitSeen is a stderr that says when a run has written that it waits. Only the
// run writes to it, and its text is read once the run has ended.
type waitSeen struct {
	text bytes.Buffer
	seen chan struct{}
	once sync.Once
}

func (w *waitSeen) Write(p []byte) (int, error) {
	n, err := w.text.Write(p)
	if strings.Contains(w.text.String(), waitingLine) {
		w.once.Do(func() { close(w.seen) })
	}
	return n, err
}

// ranRun is what a run beside the test came to.
type ranRun struct {
	status         int
	stdout, stderr string
}

// runBesideOthers runs land-branches branch in the folder repo beside the test,
// which stops it at its end if it still runs.
func runBesideOthers(ctx context.Context, t *testing.T, r repository, cache, repo, branch string, stderr *waitSeen) <-chan ranRun {
	t.Helper()
	return runBeside(t, func() ranRun {
		var stdout bytes.Buffer
		status := run(ctx, []string{"--repo", repo, branch}, r.env, cacheIn(cache), ample, &stdout, stderr)
		return ranRun{status: status, stdout: stdout.String(), stderr: stderr.text.String()}
	})
}

// requireWaiting returns once the run has said that it waits, and fails when it
// ends without that.
func requireWaiting(t *testing.T, stderr *waitSeen, ended <-chan ranRun) {
	t.Helper()
	select {
	case <-stderr.seen:
	case got := <-ended:
		require.FailNow(t, "expected the run to wait", "it ended with %+v", got)
	case <-time.After(30 * time.Second):
		require.FailNow(t, "expected the run to say that it waits")
	}
}

// twoBranches is a repository with the branch cart beside fonts, checked out in a
// worktree of its own. The first script/test says it is ready and then waits for
// the file go-on in the folder signals.
type twoBranches struct {
	repository

	cart    repository // the worktree of cart
	runs    string
	cache   string
	signals string
}

func newTwoBranches(t *testing.T, whileFirst string) twoBranches {
	t.Helper()
	signals := t.TempDir()
	r, runs := newWorkRepository(t, duringFirstRun("signals='"+signals+"'\n"+whileFirst, ":"))
	cart := repository{dir: filepath.Join(t.TempDir(), "cart"), env: r.env}
	r.git(t, "worktree", "add", "-q", "-b", "cart", cart.dir, "main")
	cart.commit(t, "cart.txt", "1\n", "cart")
	return twoBranches{repository: r, cart: cart, runs: runs, cache: t.TempDir(), signals: signals}
}

const untilToldToGoOn = `: >"$signals/ready"
i=0
while [ ! -e "$signals/go-on" ] && [ $i -lt 600 ]; do sleep 0.05; i=$((i+1)); done`

// startFonts runs land-branches fonts beside the test and returns once its
// script/test waits. goOn lets that end.
func (b twoBranches) startFonts(t *testing.T) (ended <-chan ranRun, goOn func()) {
	t.Helper()
	ended = runBesideOthers(t.Context(), t, b.repository, b.cache, b.dir, "fonts", &waitSeen{seen: make(chan struct{})})
	goOn = func() { writeTo(t, filepath.Join(b.signals, "go-on"), "") }
	t.Cleanup(goOn)
	requireFileSoon(t, filepath.Join(b.signals, "ready"))
	return ended, goOn
}

// The commit added to cart while it waits is landed too: the branch is read once
// the turn has come.
func TestRun_waits_for_a_landing_in_another_worktree_and_then_lands_on_top_of_it(t *testing.T) {
	t.Parallel()
	b := newTwoBranches(t, untilToldToGoOn)
	firstEnded, goOn := b.startFonts(t)
	stderr := &waitSeen{seen: make(chan struct{})}
	secondEnded := runBesideOthers(t.Context(), t, b.repository, b.cache, b.cart.dir, "cart", stderr)
	requireWaiting(t, stderr, secondEnded)
	b.cart.commit(t, "cart.txt", "2\n", "cart two")

	goOn()
	fonts := await(t, firstEnded, 30*time.Second)
	cart := await(t, secondEnded, 30*time.Second)

	require.Equal(t, "cart two\ncart\nfonts\nnewer", b.git(t, "log", "-4", "--format=%s", "main"), "expected main to hold both, cart on top of fonts")
	fontsLanded, cartLanded := b.git(t, "rev-parse", "main~2"), b.git(t, "rev-parse", "main")
	require.Equal(t, ranRun{status: 0, stdout: `{"outcome":"landed","branch":"fonts","commit":"` + fontsLanded + `","tests":1}` + "\n", stderr: ""}, fonts, "expected fonts landed with no wait")
	require.Equal(t, ranRun{status: 0, stdout: `{"outcome":"landed","branch":"cart","commit":"` + cartLanded + `","tests":1}` + "\n", stderr: waitingLine}, cart, "expected cart landed after one wait")
	require.Equal(t, fontsLanded+"\n"+cartLanded+"\n", b.beside(t, "heads"), "expected script/test run on fonts, then on cart on top of it")
}

func TestRun_stopped_while_it_waits_leaves_the_other_landing_to_go_on(t *testing.T) {
	t.Parallel()
	b := newTwoBranches(t, untilToldToGoOn)
	firstEnded, goOn := b.startFonts(t)
	stderr := &waitSeen{seen: make(chan struct{})}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	secondEnded := runBesideOthers(ctx, t, b.repository, b.cache, b.cart.dir, "cart", stderr)
	requireWaiting(t, stderr, secondEnded)

	stop()
	cart := await(t, secondEnded, 30*time.Second)
	goOn()
	fonts := await(t, firstEnded, 30*time.Second)

	require.Equal(t, ranRun{status: 4, stdout: "", stderr: waitingLine + "stopped\n"}, cart, "expected the waiting run stopped, saying so once")
	require.Equal(t, 0, fonts.status, "expected fonts landed, stderr %q", fonts.stderr)
	require.Equal(t, "fonts", b.git(t, "log", "-1", "--format=%s", "main"), "expected main to hold fonts and not cart")
	require.Equal(t, 1, runCount(t, b.runs), "expected script/test run for fonts alone")
}

// The script/test of the killed run goes on, so the next run gets its turn only
// if that does not have the lock too.
func TestRun_that_waits_goes_on_when_the_run_it_waits_for_is_killed(t *testing.T) {
	t.Parallel()
	b := newTwoBranches(t, `echo $$ >"$signals/ready.tmp"
mv "$signals/ready.tmp" "$signals/ready"
exec sleep 60`)
	killed := startRun(t, askedRun{Repo: b.dir, Cache: b.cache, Env: b.env})
	readyProcesses(t, filepath.Join(b.signals, "ready"))
	stderr := &waitSeen{seen: make(chan struct{})}
	ended := runBesideOthers(t.Context(), t, b.repository, b.cache, b.cart.dir, "cart", stderr)
	requireWaiting(t, stderr, ended)

	killRun(t, killed)
	cart := await(t, ended, 30*time.Second)

	require.Equal(t, ranRun{status: 0, stdout: `{"outcome":"landed","branch":"cart","commit":"` + b.git(t, "rev-parse", "main") + `","tests":1}` + "\n", stderr: waitingLine}, cart, "expected cart landed")
	require.Equal(t, "cart", b.git(t, "log", "-1", "--format=%s", "main"), "expected main to hold cart")
}
