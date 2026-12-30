package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// killedRunVar holds, in a test binary started by startRun, the run that the
// binary is to make.
const killedRunVar = "LAND_BRANCHES_TEST_RUN"

// askedRun is a run of land-branches fonts.
type askedRun struct {
	Repo  string   `json:"repo"`
	Cache string   `json:"cache"`
	Env   []string `json:"env"`
}

// This is no test of its own: it is the land-branches that another test starts
// as a process, to kill it.
func TestRunAsProcess(t *testing.T) {
	runIfAsked(t)
}

func runIfAsked(t *testing.T) {
	t.Helper()
	asked, found := os.LookupEnv(killedRunVar)
	if !found {
		return
	}
	var made askedRun
	require.NoError(t, json.Unmarshal([]byte(asked), &made), "expected the run to be read")
	var stdout, stderr bytes.Buffer
	status := run(t.Context(), []string{"--repo", made.Repo, "fonts"}, made.Env, cacheIn(made.Cache), ample, &stdout, &stderr)
	require.Fail(t, "expected to be killed while the run goes on", "status %d, stderr %q", status, stderr.String())
}

// startRun makes the run in a process of its own, which is killed after the test
// if it still runs.
func startRun(t *testing.T, made askedRun) *exec.Cmd {
	t.Helper()
	asked, err := json.Marshal(made)
	require.NoError(t, err, "expected the run to be written")
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunAsProcess$")
	// A killed test binary leaves what it made in its temporary folder.
	cmd.Env = append(os.Environ(), killedRunVar+"="+string(asked), "TMPDIR="+t.TempDir())
	require.NoError(t, cmd.Start(), "expected the run to start")
	t.Cleanup(func() { killRun(t, cmd) })
	return cmd
}

// killRun kills the process of a run with SIGKILL and waits for it, unless that
// has been done.
func killRun(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if cmd.ProcessState != nil {
		return
	}
	require.NoError(t, cmd.Process.Kill(), "expected the run to be killed")
	require.Error(t, cmd.Wait(), "expected the run to have been killed")
}

// The first run's script/test takes a second to end once told to, and the one of
// the next run writes down which of its processes it still finds.
func TestRun_ends_the_script_test_a_killed_run_left_and_lands_the_branch(t *testing.T) {
	t.Parallel()
	r, runs := newWorkRepository(t, duringFirstRun(`trap 'sleep 1; exit 0' TERM
sleep 60 &
echo "$$ $!" >"$shop/../ready.tmp"
mv "$shop/../ready.tmp" "$shop/../ready"
wait`, `for pid in $(cat "$shop/../ready"); do
if kill -0 "$pid" 2>/dev/null; then echo "$pid"; fi
done >"$shop/../seen"`))
	cache := t.TempDir()
	killed := startRun(t, askedRun{Repo: r.dir, Cache: cache, Env: r.env})
	left := readyProcesses(t, filepath.Join(filepath.Dir(r.dir), "ready"))
	at := placesFor(cache, r.path(t), filepath.Join(r.path(t), ".git"))
	requireFileSoon(t, groupFile(at.tree))
	killRun(t, killed)
	requireRunning(t, left)
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	landed := r.git(t, "rev-parse", "main")
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+landed+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 2, runCount(t, runs), "expected script/test run once by each run")
	require.Empty(t, r.beside(t, "seen"), "expected the left script/test ended before the new one started")
	require.Equal(t, "fonts", r.git(t, "log", "-1", "--format=%s", "main"), "expected main to hold the commit of fonts")
	require.Equal(t, "worktree "+r.path(t)+"\nHEAD "+landed+"\nbranch refs/heads/main\n", r.git(t, "worktree", "list", "--porcelain"), "expected the main checkout alone")
	require.NoFileExists(t, groupFile(at.tree), "expected no group file left")
}

// killListed kills, after the test, each process whose id the file at path
// holds by then.
func killListed(t *testing.T, path string) {
	t.Helper()
	t.Cleanup(func() {
		content, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		require.NoError(t, err, "expected %s to be read", path)
		for field := range strings.FieldsSeq(string(content)) {
			pid, err := strconv.Atoi(field)
			require.NoError(t, err, "expected a process id in %s", path)
			killLeft(t, pid)
		}
	})
}

// The hook leaves, at each checkout, a child that keeps every file it was handed
// apart from stdout and stderr.
func TestRun_is_not_stopped_by_what_a_hook_of_a_killed_run_left_running(t *testing.T) {
	t.Parallel()
	r, runs := newWorkRepository(t, duringFirstRun(`sleep 60 &
echo "$$ $!" >"$shop/../ready.tmp"
mv "$shop/../ready.tmp" "$shop/../ready"
wait`, ":"))
	children := filepath.Join(t.TempDir(), "children")
	killListed(t, children)
	writeProgram(t, filepath.Join(r.dir, ".git", "hooks", "post-checkout"), fmt.Sprintf("#!/bin/sh\nsleep 60 >/dev/null 2>&1 &\necho $! >>'%s'\n", children))
	cache := t.TempDir()
	killed := startRun(t, askedRun{Repo: r.dir, Cache: cache, Env: r.env})
	left := readyProcesses(t, filepath.Join(filepath.Dir(r.dir), "ready"))
	hooked := readyProcesses(t, children)
	killRun(t, killed)
	requireRunning(t, hooked)
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", "main")+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 2, runCount(t, runs), "expected script/test run once by each run")
	requireEnded(t, left)
	requireRunning(t, hooked)
}

// treeIn is where a run on r makes its worktree when its cache folder is cache.
// It is joined onto cache here, so that a write below it is seen to stay in the
// test's folder.
func treeIn(t *testing.T, cache string, r repository) string {
	t.Helper()
	at := placesFor(cache, r.path(t), filepath.Join(r.path(t), ".git"))
	return filepath.Join(cache, "land-branches", filepath.Base(filepath.Dir(at.tree)), "tree")
}

// A killed run can leave the folder of its worktree, git's record of it, or
// both, and a run killed while git made the worktree leaves the record locked.
func TestRun_lands_past_what_is_left_of_a_worktree(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(t *testing.T, r repository, tree string)
	}{
		{name: "a folder git does not know as a worktree", leave: func(t *testing.T, _ repository, tree string) {
			t.Helper()
			require.NoError(t, os.MkdirAll(filepath.Join(tree, "script"), 0o700), "expected the folder")
			writeTo(t, filepath.Join(tree, "script", "test"), "left\n")
		}},
		{name: "a record without its folder", leave: func(t *testing.T, r repository, tree string) {
			t.Helper()
			r.git(t, "worktree", "add", "-q", "--detach", tree)
			require.NoError(t, os.RemoveAll(tree), "expected the folder removed")
		}},
		{name: "a locked record without its folder", leave: func(t *testing.T, r repository, tree string) {
			t.Helper()
			r.git(t, "worktree", "add", "-q", "--detach", tree)
			r.git(t, "worktree", "lock", tree)
			require.NoError(t, os.RemoveAll(tree), "expected the folder removed")
		}},
		{name: "a locked worktree with a file of its own", leave: func(t *testing.T, r repository, tree string) {
			t.Helper()
			r.git(t, "worktree", "add", "-q", "--detach", tree)
			r.git(t, "worktree", "lock", tree)
			writeTo(t, filepath.Join(tree, "junk.txt"), "junk\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepository(t)
			cache := t.TempDir()
			tree := treeIn(t, cache, r)
			tc.leave(t, r, tree)
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), ample, &stdout, &stderr)

			require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
			landed := r.git(t, "rev-parse", "main")
			require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+landed+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
			require.Equal(t, "worktree "+r.path(t)+"\nHEAD "+landed+"\nbranch refs/heads/main\n", r.git(t, "worktree", "list", "--porcelain"), "expected the main checkout alone")
			require.NoDirExists(t, tree, "expected the folder removed")
		})
	}
}

// groupFile is the file that names the process group of the script/test that
// runs in the worktree tree.
func groupFile(tree string) string {
	return filepath.Join(filepath.Dir(tree), "group")
}

func gitLockFile(tree string) string {
	return filepath.Join(filepath.Dir(tree), "git.lock")
}

func lockFile(tree string) string {
	return filepath.Join(filepath.Dir(tree), "lock")
}

// startTime is when the process pid started, as the group file holds it.
func startTime(t *testing.T, pid int) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC0")
	out, err := cmd.Output()
	require.NoError(t, err, "expected the start time of process %d", pid)
	return strings.TrimSpace(string(out))
}

// otherStart is a start time that no process of a test has.
const otherStart = "Thu Jan  1 00:00:00 1970"

func groupOf(pid int, start string) string {
	return strconv.Itoa(pid) + "\n" + start + "\n"
}

// startLeft runs the shell script in a folder of its own and a process group of
// its own, as a killed run leaves a script/test. It returns the folder and the
// process ids the script says with sayReady, the group's first.
func startLeft(t *testing.T, script string) (folder string, pids []int) {
	t.Helper()
	folder = t.TempDir()
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = folder
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, cmd.Start(), "expected the script to start")
	var waiting sync.WaitGroup
	// Wait takes the script away once it ends, so that its group can end.
	waiting.Go(func() {
		if _, err := cmd.Process.Wait(); err != nil {
			t.Errorf("expected the script to be waited for: %v", err)
		}
	})
	t.Cleanup(func() {
		killLeft(t, -cmd.Process.Pid)
		waiting.Wait()
	})
	return folder, readyProcesses(t, filepath.Join(folder, "ready"))
}

// waitingScript says its processes and waits for its child.
const waitingScript = "sleep 30 &\n" + sayReady + "wait\n"

// leaveGroup writes the group file a killed run would have left for the stand-in.
func (s *standIn) leaveGroup(t *testing.T, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(s.tree), 0o700), "expected the command's folder")
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(s.tree), "group"), []byte(content), 0o600), "expected the group file")
}

// leaveTree makes a folder where the run's worktree goes, with a file in it.
func (s *standIn) leaveTree(t *testing.T) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(s.tree, 0o700), "expected the tree folder")
	left := filepath.Join(s.tree, "left.txt")
	require.NoError(t, os.WriteFile(left, []byte("left\n"), 0o600), "expected a file in it")
	return left
}

// landSeeing lands with a check that first looks at what is left of pids.
func (s *standIn) landSeeing(t *testing.T, pids []int, running *[]int) (outcome, error) {
	t.Helper()
	check := func(tree, logs string) (verdict, error) {
		for _, pid := range pids {
			*running = appendIfRunning(*running, pid)
		}
		return s.check(tree, logs)
	}
	return land(t.Context(), s.git(t), check, withSignals(s.look), &workLock{}, s.cacheDir, repoDir, "fonts", &s.warn)
}

func appendIfRunning(running []int, pid int) []int {
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return running
	}
	return append(running, pid)
}

// The start time is read the same whatever time zone the run is in.
func TestLand_tells_a_left_group_to_end_before_its_check_starts(t *testing.T) {
	t.Parallel()
	folder, left := startLeft(t, listeningChild+sayReady+"wait\n")
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(left[0], startTime(t, left[0])))
	var running []int

	got, err := s.landSeeing(t, left, &running)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the landed outcome")
	require.Empty(t, running, "expected the left group ended before the check")
	require.FileExists(t, filepath.Join(folder, "cleaned"), "expected SIGTERM to the child, and its end waited for")
	require.NoFileExists(t, groupFile(s.tree), "expected the group file removed")
}

func TestLand_kills_a_left_group_that_does_not_listen(t *testing.T) {
	t.Parallel()
	_, left := startLeft(t, "trap '' TERM\n"+waitingScript)
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(left[0], startTime(t, left[0])))

	var running []int

	_, err := s.landSeeing(t, left, &running)

	require.NoError(t, err, "expected the branch to land")
	require.Empty(t, running, "expected the left group gone before the check starts")
}

// The id in the file is another process's by now, so the left group is gone.
func TestLand_ends_nothing_when_the_left_group_s_id_has_been_used_again(t *testing.T) {
	_, other := startLeft(t, waitingScript)
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(other[0], otherStart))

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the landed outcome")
	requireRunning(t, other)
	require.NoFileExists(t, groupFile(s.tree), "expected the group file removed")
}

func TestLand_goes_on_when_nothing_is_left_of_the_group(t *testing.T) {
	ran := exec.CommandContext(t.Context(), "true")
	ran.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, ran.Run(), "expected a process run to its end")
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(ran.Process.Pid, otherStart))

	got, err := s.land(t)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: testedCommit, Tests: 1}, got, "expected the landed outcome")
	require.NoFileExists(t, groupFile(s.tree), "expected the group file removed")
}

// The script has ended and been waited for, and its child is still in its group.
func TestLand_stops_at_a_group_it_cannot_tell_to_be_a_killed_run_s(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "sleep 30 >/dev/null 2>&1 &\n"+sayReady)
	cmd.Dir = t.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, cmd.Run(), "expected the script run")
	pids := readyProcesses(t, filepath.Join(cmd.Dir, "ready"))
	s := newStandIn(t)
	content := groupOf(pids[0], otherStart)
	s.leaveGroup(t, content)
	left := s.leaveTree(t)

	got, err := s.land(t)

	require.ErrorIs(t, err, errUnproven, "expected the run stopped at the group")
	require.Equal(t, "the process group "+strconv.Itoa(pids[0])+" still has processes and cannot be told to be a killed run's: end them or remove "+groupFile(s.tree), lastLine(err.Error()), "expected the reason last")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
	requireRunning(t, pids[1:])
	kept, err := os.ReadFile(groupFile(s.tree))
	require.NoError(t, err, "expected the group file kept")
	require.Equal(t, content, string(kept), "expected the group file as it was")
	require.FileExists(t, left, "expected the tree folder left")
}

// The id 1 comes with another start time than its process has, so that nothing
// is signalled also where it is taken for a group's.
func TestLand_stops_at_a_group_file_it_cannot_read_as_a_group(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "an empty file", content: ""},
		{name: "no start time", content: "4321\n"},
		{name: "no number for the id", content: "fonts\n" + otherStart + "\n"},
		{name: "the id 1", content: groupOf(1, otherStart)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			s.leaveGroup(t, tc.content)

			got, err := s.land(t)

			require.ErrorIs(t, err, errUnproven, "expected the run stopped at the file")
			require.Contains(t, lastLine(err.Error()), groupFile(s.tree), "expected the reason to name the file")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
			require.FileExists(t, groupFile(s.tree), "expected the file kept")
		})
	}
}

// lockNow asks for the lock of the file at path, as how says, and says whether it
// was free. A lock it takes is held until the returned file is closed.
func lockNow(t *testing.T, path string, how int) (*os.File, bool) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	require.NoError(t, err, "expected the lock file to be opened")
	t.Cleanup(func() {
		if err := file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Errorf("expected the lock file to be closed: %v", err)
		}
	})
	err = syscall.Flock(int(file.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return file, false
	}
	require.NoError(t, err, "expected the lock to be asked for")
	return file, true
}

func lockIsFree(t *testing.T, path string, how int) bool {
	t.Helper()
	file, free := lockNow(t, path, how)
	require.NoError(t, file.Close(), "expected the lock given up")
	return free
}

// What the other run has: its script/test, the file of it and its worktree.
func TestLand_leaves_everything_to_another_run_that_holds_the_lock(t *testing.T) {
	_, others := startLeft(t, waitingScript)
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(others[0], startTime(t, others[0])))
	left := s.leaveTree(t)
	_, free := lockNow(t, lockFile(s.tree), syscall.LOCK_EX)
	require.True(t, free, "expected the other run's lock taken")

	got, err := s.land(t)

	require.ErrorIs(t, err, errRunning, "expected the run stopped at the lock")
	require.Equal(t, "another land-branches is running for "+mainCheckout, lastLine(err.Error()), "expected the reason last")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
	requireRunning(t, others)
	require.FileExists(t, groupFile(s.tree), "expected the group file kept")
	require.FileExists(t, left, "expected the tree folder left")
}

// A killed run's git still holds its lock, and the run's lock is free.
func TestLand_leaves_everything_to_the_git_that_holds_git_s_lock(t *testing.T) {
	_, others := startLeft(t, waitingScript)
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(others[0], startTime(t, others[0])))
	left := s.leaveTree(t)
	_, free := lockNow(t, gitLockFile(s.tree), syscall.LOCK_EX)
	require.True(t, free, "expected git's lock taken")

	got, err := s.land(t)

	require.ErrorIs(t, err, errGitHeld, "expected the run stopped at git's lock")
	require.Equal(t, "a killed run's git, or something it started, still holds "+gitLockFile(s.tree), lastLine(err.Error()), "expected the reason last")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
	requireRunning(t, others)
	require.FileExists(t, groupFile(s.tree), "expected the group file kept")
	require.FileExists(t, left, "expected the tree folder left")
}

// While the run goes on even a shared lock is refused, which one that the run
// only shares would let through, and with it a second run.
func TestLand_holds_the_lock_until_it_ends(t *testing.T) {
	s := newStandIn(t)
	var free []bool
	check := func(tree, logs string) (verdict, error) {
		free = append(free, lockIsFree(t, lockFile(s.tree), syscall.LOCK_SH))
		return s.check(tree, logs)
	}
	git := s.git(t)
	looking := func(dir string, args ...string) ([]byte, error) {
		if call(dir, args...) == s.call(removeTree, first) {
			free = append(free, lockIsFree(t, lockFile(s.tree), syscall.LOCK_SH))
		}
		return git(dir, args...)
	}

	_, err := land(t.Context(), looking, check, withSignals(s.look), &workLock{}, s.cacheDir, repoDir, "fonts", &s.warn)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, []bool{false, false}, free, "expected the lock held at the check and at the removal of the worktree")
	require.True(t, lockIsFree(t, lockFile(s.tree), syscall.LOCK_EX), "expected the lock free after the run")
}

// denyWrites takes the right to write in the folder for as long as the test runs.
func denyWrites(t *testing.T, folder string) {
	t.Helper()
	require.NoError(t, os.Chmod(folder, 0o500), "expected the folder closed for writing")
	t.Cleanup(func() {
		if err := os.Chmod(folder, 0o700); err != nil {
			t.Errorf("expected the folder opened again: %v", err)
		}
	})
}

func TestLand_stops_when_it_cannot_take_the_lock_or_clear_the_tree_folder(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(t *testing.T, s *standIn)
	}{
		{name: "the lock file cannot be made", leave: func(t *testing.T, s *standIn) {
			t.Helper()
			require.NoError(t, os.MkdirAll(filepath.Dir(s.tree), 0o700), "expected the command's folder")
			denyWrites(t, filepath.Dir(s.tree))
		}},
		{name: "a file of the tree folder cannot be removed", leave: func(t *testing.T, s *standIn) {
			t.Helper()
			denyWrites(t, filepath.Dir(s.leaveTree(t)))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStandIn(t)
			tc.leave(t, s)

			got, err := s.land(t)

			require.ErrorIs(t, err, fs.ErrPermission, "expected the run stopped for want of the right")
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
		})
	}
}

// The group is one a run would end, if it could read the file.
func TestLand_stops_at_a_group_file_it_may_not_read(t *testing.T) {
	_, left := startLeft(t, waitingScript)
	s := newStandIn(t)
	s.leaveGroup(t, groupOf(left[0], startTime(t, left[0])))
	require.NoError(t, os.Chmod(groupFile(s.tree), 0), "expected the file closed for reading")

	got, err := s.land(t)

	require.ErrorIs(t, err, fs.ErrPermission, "expected the read's error")
	require.Contains(t, lastLine(err.Error()), groupFile(s.tree), "expected the reason to name the file")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
	requireRunning(t, left)
	require.FileExists(t, groupFile(s.tree), "expected the file kept")
}

func TestLand_ends_nothing_when_ps_cannot_tell_whose_the_left_group_is(t *testing.T) {
	for _, tc := range []struct {
		name   string
		env    func(t *testing.T) []string
		failed func(t *testing.T, err error)
	}{
		{name: "there is no ps", env: noPs, failed: requireNoPs},
		{name: "ps fails", env: brokenPs, failed: requireBrokenPs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, left := startLeft(t, waitingScript)
			s := newStandIn(t)
			content := groupOf(left[0], startTime(t, left[0]))
			s.leaveGroup(t, content)
			s.look = psLook(tc.env(t))

			got, err := s.land(t)

			tc.failed(t, err)
			require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
			require.Equal(t, outcome{}, got, "expected no outcome")
			require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
			requireRunning(t, left)
			kept, err := os.ReadFile(groupFile(s.tree))
			require.NoError(t, err, "expected the group file kept")
			require.Equal(t, content, string(kept), "expected the group file as it was")
		})
	}
}

// secondLater is the start time a second after start.
func secondLater(t *testing.T, start string) string {
	t.Helper()
	const form = "Mon Jan _2 15:04:05 2006"
	when, err := time.Parse(form, start)
	require.NoError(t, err, "expected a start time, got %q", start)
	return when.Add(time.Second).Format(form)
}

// A wall clock that was stepped, say, makes ps give another time than the one
// noted.
func TestLand_keeps_a_group_file_whose_start_time_is_a_second_off(t *testing.T) {
	_, left := startLeft(t, waitingScript)
	s := newStandIn(t)
	content := groupOf(left[0], secondLater(t, startTime(t, left[0])))
	s.leaveGroup(t, content)

	got, err := s.land(t)

	require.ErrorIs(t, err, errUnproven, "expected the run stopped at the group")
	require.Contains(t, lastLine(err.Error()), groupFile(s.tree), "expected the reason to name the file")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
	requireRunning(t, left)
	kept, err := os.ReadFile(groupFile(s.tree))
	require.NoError(t, err, "expected the group file kept")
	require.Equal(t, content, string(kept), "expected the group file as it was")
}

// joinGroup adds to the group pgid a process, pid, that nobody waits for until
// reap is called, so that once killed it stays in the group until then.
func joinGroup(t *testing.T, pgid int) (pid int, reap func()) {
	t.Helper()
	member := exec.Command("sleep", "60")
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: pgid}
	require.NoError(t, member.Start(), "expected a process to join the group %d", pgid)
	reap = sync.OnceFunc(func() {
		if err := member.Wait(); err == nil {
			t.Errorf("expected the member to have been killed")
		}
	})
	t.Cleanup(func() {
		killLeft(t, member.Process.Pid)
		reap()
	})
	return member.Process.Pid, reap
}

// isZombie says whether ps lists the process pid as ended and not waited for.
func isZombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

// The group's leader is gone, so the member is all the group has.
func TestHasProcesses_counts_a_killed_process_until_it_is_waited_for(t *testing.T) {
	leader := exec.Command("sleep", "60")
	leader.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, leader.Start(), "expected the group's leader to start")
	pid, reap := joinGroup(t, leader.Process.Pid)
	require.NoError(t, leader.Process.Kill(), "expected the leader killed")
	require.Error(t, leader.Wait(), "expected the leader to have been killed")
	killLeft(t, pid)
	require.Eventually(t, func() bool { return isZombie(pid) }, 10*time.Second, 10*time.Millisecond, "expected the member ended")

	before, errBefore := hasProcesses(signalGroup, leader.Process.Pid)
	reap()
	after, errAfter := hasProcesses(signalGroup, leader.Process.Pid)

	require.NoError(t, errors.Join(errBefore, errAfter), "expected the group looked for")
	require.Equal(t, []bool{true, false}, []bool{before, after}, "expected the member counted only until it was waited for")
}

func TestLand_stops_and_keeps_the_group_file_when_the_left_group_outlives_the_kill(t *testing.T) {
	_, left := startLeft(t, waitingScript)
	s := newStandIn(t)
	content := groupOf(left[0], startTime(t, left[0]))
	s.leaveGroup(t, content)

	got, err := land(t.Context(), s.git(t), s.check, outlivesTheKill(), &workLock{}, s.cacheDir, repoDir, "fonts", &s.warn)

	require.ErrorIs(t, err, errStillRunning, "expected the group said to be still there")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, s.calling(first, upTo(started(), listMerges)), s.calls, "expected nothing after the look for a merge commit")
	kept, err := os.ReadFile(groupFile(s.tree))
	require.NoError(t, err, "expected the group file kept")
	require.Equal(t, content, string(kept), "expected the group file as it was")
}

// The group is 4321's. The start time noted for it is across a new year from the
// ones a second off.
func TestJudgeGroup_tells_whether_a_group_is_the_one_noted(t *testing.T) {
	const (
		noted       = "Thu Dec 31 23:59:59 2026"
		secondOn    = "Fri Jan  1 00:00:00 2027"
		secondBack  = "Thu Dec 31 23:59:58 2026"
		anHourOn    = "Fri Jan  1 00:59:59 2027"
		anHourBack  = "Thu Dec 31 22:59:59 2026"
		leader      = 4321
		otherLeader = 99
	)
	for _, tc := range []struct {
		name      string
		noted     string
		now       processLook
		processes bool
		want      groupVerdict
	}{
		{name: "its leader, started when noted", noted: noted, now: processLook{running: true, group: leader, start: noted}, processes: true, want: groupOurs},
		{name: "a leader started a second later", noted: noted, now: processLook{running: true, group: leader, start: secondOn}, processes: true, want: groupUnknown},
		{name: "a leader started a second earlier", noted: noted, now: processLook{running: true, group: leader, start: secondBack}, processes: true, want: groupUnknown},
		{name: "a leader started an hour later", noted: noted, now: processLook{running: true, group: leader, start: anHourOn}, processes: true, want: groupGone},
		{name: "a leader started an hour earlier", noted: noted, now: processLook{running: true, group: leader, start: anHourBack}, processes: true, want: groupGone},
		{name: "a noted time that is none", noted: "yesterday", now: processLook{running: true, group: leader, start: noted}, processes: true, want: groupUnknown},
		{name: "a leader's time that is none", noted: noted, now: processLook{running: true, group: leader, start: "yesterday"}, processes: true, want: groupUnknown},
		{name: "a process in another group", noted: noted, now: processLook{running: true, group: otherLeader, start: anHourOn}, processes: false, want: groupGone},
		{name: "a process in another group, with processes left in this one", noted: noted, now: processLook{running: true, group: otherLeader, start: anHourOn}, processes: true, want: groupUnknown},
		{name: "a process in another group started when noted", noted: noted, now: processLook{running: true, group: otherLeader, start: noted}, processes: false, want: groupGone},
		{name: "a process in another group started when noted, with processes left in this one", noted: noted, now: processLook{running: true, group: otherLeader, start: noted}, processes: true, want: groupUnknown},
		{name: "no process, with processes left in the group", noted: noted, now: processLook{}, processes: true, want: groupUnknown},
		{name: "no process and an empty group", noted: noted, now: processLook{}, processes: false, want: groupGone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := judgeGroup(tc.noted, leader, tc.now, tc.processes)

			require.Equal(t, tc.want, got, "expected the verdict on the group")
		})
	}
}

// The child is in the script's group, so its group is not its own id.
func TestPsLook_says_a_process_s_group_and_its_start_in_UTC(t *testing.T) {
	_, pids := startLeft(t, waitingScript)
	env := []string{"PATH=" + os.Getenv("PATH"), "TZ=JST-9"}

	got, err := psLook(env)(pids[1])

	require.NoError(t, err, "expected the process looked at")
	require.Equal(t, processLook{running: true, group: pids[0], start: startTime(t, pids[1])}, got, "expected the child's group and start")
}

func TestPsLook_finds_no_process_that_has_ended(t *testing.T) {
	ran := exec.CommandContext(t.Context(), "true")
	require.NoError(t, ran.Run(), "expected a process run to its end")

	got, err := realLook()(ran.Process.Pid)

	require.NoError(t, err, "expected no process to be no error")
	require.Equal(t, processLook{}, got, "expected no process")
}

func TestPsLook_fails_when_ps_cannot_tell(t *testing.T) {
	for _, tc := range []struct {
		name   string
		env    func(t *testing.T) []string
		failed func(t *testing.T, err error)
	}{
		{name: "there is no ps", env: noPs, failed: requireNoPs},
		{name: "ps fails", env: brokenPs, failed: requireBrokenPs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := psLook(tc.env(t))(os.Getpid())

			tc.failed(t, err)
			require.Equal(t, processLook{}, got, "expected nothing said of the process")
		})
	}
}

// The ps of the first run says which process it was asked about and does not
// answer, so the run is killed while it names the script's group.
func TestRun_killed_while_it_names_the_script_s_group_never_starts_it(t *testing.T) {
	t.Parallel()
	r, runs := newWorkRepository(t, "")
	dir := t.TempDir()
	asked := filepath.Join(dir, "asked")
	writeProgram(t, filepath.Join(dir, "ps"), fmt.Sprintf("#!/bin/sh\nfor pid; do :; done\necho \"$$ $pid\" >'%[1]s.tmp'\nmv '%[1]s.tmp' '%[1]s'\nexec sleep 30\n", asked))
	killed := startRun(t, askedRun{Repo: r.dir, Cache: t.TempDir(), Env: append(r.env[1:], "PATH="+dir+":"+os.Getenv("PATH"))})
	// The ps, and the script it was asked about.
	pids := readyProcesses(t, asked)

	killRun(t, killed)

	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pids[1], 0), syscall.ESRCH) }, 10*time.Second, 10*time.Millisecond, "expected the script's process to end")
	require.Equal(t, 0, runCount(t, runs), "expected script/test never started")
}

// The hook holds git's merge just before it moves main, and the run is killed
// there.
func TestRun_leaves_everything_to_the_git_of_a_killed_run_that_still_runs(t *testing.T) {
	t.Parallel()
	r, runs := newWorkRepository(t, "")
	dir := t.TempDir()
	held, goOn := filepath.Join(dir, "held"), filepath.Join(dir, "go-on")
	writeProgram(t, filepath.Join(r.dir, ".git", "hooks", "reference-transaction"), fmt.Sprintf(`#!/bin/sh
[ "$1" = prepared ] || exit 0
grep -q refs/heads/main || exit 0
[ -e '%[1]s' ] && exit 0
echo $$ >'%[1]s.tmp'
mv '%[1]s.tmp' '%[1]s'
i=0
while [ ! -e '%[2]s' ] && [ $i -lt 900 ]; do sleep 0.05; i=$((i+1)); done
`, held, goOn))
	onto, cache := r.git(t, "rev-parse", "main"), t.TempDir()
	tree := treeIn(t, cache, r)
	t.Cleanup(func() { writeTo(t, goOn, "") })
	killed := startRun(t, askedRun{Repo: r.dir, Cache: cache, Env: r.env})
	hook := readyProcesses(t, held)
	killRun(t, killed)
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), ample, &stdout, &stderr)

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
	require.Equal(t, "a killed run's git, or something it started, still holds "+gitLockFile(tree), lastLine(stderr.String()), "expected the reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
	require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
	require.Equal(t, 1, runCount(t, runs), "expected script/test run by the first run alone")
	require.DirExists(t, tree, "expected the killed run's worktree left")
	requireRunning(t, hook)
	writeTo(t, goOn, "")
	require.Eventually(t, func() bool { return lockIsFree(t, gitLockFile(tree), syscall.LOCK_EX) }, 30*time.Second, 10*time.Millisecond, "expected the lock free once git has ended")
	require.Equal(t, "fonts", r.git(t, "log", "-1", "--format=%s", "main"), "expected the killed run's git to have moved main, not ended")
}
