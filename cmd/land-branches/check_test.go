package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestScriptTest_fails_the_check_at_any_end_but_status_0(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		mode   os.FileMode
		runs   int
		reason string
	}{
		{name: "exits with status 2", script: "#!/bin/sh\necho 'no checks ran'; exit 2\n", mode: 0o700, runs: 1, reason: "no checks ran"},
		{name: "is killed", script: "#!/bin/sh\necho 'out of memory'; kill -KILL $$\n", mode: 0o700, runs: 1, reason: "out of memory"},
		{name: "may not be run", script: "#!/bin/sh\nexit 0\n", mode: 0o600, runs: 0, reason: "permission denied"},
		{name: "names an interpreter that is not there", script: "#!/nowhere/sh\nexit 0\n", mode: 0o700, runs: 0, reason: "no such file or directory"},
		{name: "has no line naming its interpreter", script: "exit 0\n", mode: 0o700, runs: 0, reason: "exec format error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, logs := t.TempDir(), t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(tree, "script"), 0o700), "expected the script folder")
			require.NoError(t, os.WriteFile(filepath.Join(tree, "script", "test"), []byte(tc.script), tc.mode), "expected script/test")

			got, err := scriptTest(t.Context(), []string{}, withSignals(realLook()), ample.script)(tree, logs)

			require.NoError(t, err, "expected a failed check to be no error")
			written, err := filepath.Glob(filepath.Join(logs, "*"))
			require.NoError(t, err, "expected the logs to be listed")
			require.Len(t, written, 1, "expected one log")
			require.Equal(t, verdict{passed: false, log: written[0], runs: tc.runs}, got, "expected a failed verdict")
			content, err := os.ReadFile(written[0])
			require.NoError(t, err, "expected the log to be read")
			require.Contains(t, string(content), tc.reason, "expected the reason in the log")
		})
	}
}

// realLook looks at processes with the ps of the test's PATH.
func realLook() lookFunc {
	return psLook([]string{"PATH=" + os.Getenv("PATH")})
}

// withSignals looks at processes with look and signals their groups for real.
func withSignals(look lookFunc) processControl {
	return processControl{look: look, signal: signalGroup}
}

// The script is an awk program because a shell would correct PWD itself.
func TestScriptTest_gives_the_script_the_tree_as_PWD_and_no_OLDPWD(t *testing.T) {
	const script = `#!/usr/bin/env -S awk -f
BEGIN {
	print "PWD=" ENVIRON["PWD"]
	print "OLDPWD=" (("OLDPWD" in ENVIRON) ? ENVIRON["OLDPWD"] : "unset")
}
`
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{name: "the caller's env holds both", env: []string{"PWD=/owner/fonts", "OLDPWD=/owner/shop"}},
		{name: "the caller's env holds neither", env: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, logs := t.TempDir(), t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(tree, "script"), 0o700), "expected the script folder")
			require.NoError(t, os.WriteFile(filepath.Join(tree, "script", "test"), []byte(script), 0o700), "expected script/test")
			env := append([]string{"PATH=" + os.Getenv("PATH")}, tc.env...)

			got, err := scriptTest(t.Context(), env, withSignals(realLook()), ample.script)(tree, logs)

			require.NoError(t, err, "expected script/test to be run")
			content, err := os.ReadFile(got.log)
			require.NoError(t, err, "expected the log to be read")
			require.Equal(t, "PWD="+tree+"\nOLDPWD=unset\n", string(content), "expected the script's PWD and OLDPWD")
		})
	}
}

func TestScriptTest_gives_the_script_the_folder_of_logs_as_SCRIPT_TEST_LOG_DIR(t *testing.T) {
	const script = `echo "$SCRIPT_TEST_LOG_DIR"
[ -d "$SCRIPT_TEST_LOG_DIR" ] && echo 'is a folder'
`
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{name: "the caller's env has none", env: []string{}},
		{name: "the caller's env has one of its own", env: []string{"SCRIPT_TEST_LOG_DIR=/owner/logs"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, made := newTree(t, script)
			logs := filepath.Join(made, "logs")

			got, err := scriptTest(t.Context(), tc.env, withSignals(realLook()), ample.script)(tree, logs)

			require.NoError(t, err, "expected script/test to be run")
			content, err := os.ReadFile(got.log)
			require.NoError(t, err, "expected the log to be read")
			require.Equal(t, logs+"\nis a folder\n", string(content), "expected the folder of logs in SCRIPT_TEST_LOG_DIR")
		})
	}
}

// listeningChild is shell that starts a child which, told to stop with SIGTERM,
// takes half a second before it leaves the file cleaned and ends. It goes on
// once the child listens.
const listeningChild = `sh -c 'trap ": >told; sleep 0.5; : >cleaned; exit 0" TERM
: >listening
i=0
while [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done' &
while [ ! -e listening ]; do sleep 0.01; done
`

// sayReady is shell that writes the process ids of the script and of its last
// child to the file ready, all at once.
const sayReady = `echo "$$ $!" >ready.tmp
mv ready.tmp ready
`

// newTree is a tree whose script/test is the shell script, and a folder for its
// logs.
func newTree(t *testing.T, script string) (tree, logs string) {
	t.Helper()
	tree, logs = t.TempDir(), t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(tree, "script"), 0o700), "expected the script folder")
	// No fork while the script is open for writing: a child of a test beside
	// this one would keep it open, and the script then cannot be started.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	require.NoError(t, os.WriteFile(filepath.Join(tree, "script", "test"), []byte("#!/bin/sh\n"+script), 0o700), "expected script/test")
	return tree, logs
}

// checked is what a check returned.
type checked struct {
	got verdict
	err error
}

// runBeside does do beside the test, which does not end before do has returned,
// and gives what it returned.
func runBeside[T any](t *testing.T, do func() T) <-chan T {
	t.Helper()
	var running sync.WaitGroup
	t.Cleanup(func() { running.Wait() })
	ended := make(chan T, 1)
	running.Go(func() { ended <- do() })
	return ended
}

// checking runs check of the tree and returns what it returned.
func checking(check checkFunc, tree, logs string) func() checked {
	return func() checked {
		got, err := check(tree, logs)
		return checked{got: got, err: err}
	}
}

// realCheck is the check of script/test as the command runs it, with limit.
func realCheck(ctx context.Context, limit time.Duration) checkFunc {
	return scriptTest(ctx, []string{"PATH=" + os.Getenv("PATH")}, withSignals(realLook()), limit)
}

// await is what ended gives within limit.
func await[T any](t *testing.T, ended <-chan T, limit time.Duration) T {
	t.Helper()
	select {
	case got := <-ended:
		return got
	case <-time.After(limit):
		require.FailNow(t, "expected it to have ended", "still running after %s", limit)
		panic("unreachable")
	}
}

func requireNotEnded[T any](t *testing.T, ended <-chan T, during time.Duration) {
	t.Helper()
	select {
	case got := <-ended:
		require.FailNow(t, "expected it to still run", "ended within %s with %+v", during, got)
	case <-time.After(during):
	}
}

// readyProcesses waits for the file ready in the tree and returns the process
// ids in it, which are killed after the test if they still run.
func readyProcesses(t *testing.T, path string) []int {
	t.Helper()
	requireFileSoon(t, path)
	content, err := os.ReadFile(path)
	require.NoError(t, err, "expected %s to be read", path)
	var pids []int
	for field := range strings.FieldsSeq(string(content)) {
		pid, err := strconv.Atoi(field)
		require.NoError(t, err, "expected a process id in %s", path)
		pids = append(pids, pid)
		t.Cleanup(func() { killLeft(t, pid) })
	}
	return pids
}

func requireFileSoon(t *testing.T, path string) {
	t.Helper()
	require.Eventually(t, func() bool { _, err := os.Stat(path); return err == nil }, 30*time.Second, 10*time.Millisecond, "expected the file %s", path)
}

func killLeft(t *testing.T, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		t.Errorf("expected process %d to be killed: %v", pid, err)
	}
}

func requireRunning(t *testing.T, pids []int) {
	t.Helper()
	for _, pid := range pids {
		require.NoError(t, syscall.Kill(pid, 0), "expected process %d to still run", pid)
	}
}

// requireEnded looks once, at once: what was killed is gone, not on its way.
func requireEnded(t *testing.T, pids []int) {
	t.Helper()
	for _, pid := range pids {
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected process %d to have ended", pid)
	}
}

// The file is there while the group is being ended too, so that a run killed
// then leaves it. It holds the start time in UTC whatever the time zone is.
func TestScriptTest_names_the_script_s_group_beside_the_tree_until_the_group_has_ended(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		end   string // what the script does once it has said it is ready
		begin func(stop context.CancelFunc)
		want  error
	}{
		{name: "a stopped script", end: "wait\n", begin: func(stop context.CancelFunc) { stop() }, want: errStopped},
		{name: "a script that ended and left a child", end: "while [ ! -e go-on ]; do sleep 0.01; done\n", begin: func(context.CancelFunc) {}, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, logs := newTree(t, listeningChild+sayReady+tc.end)
			ctx, stop := context.WithCancel(t.Context())
			t.Cleanup(stop)
			env := []string{"PATH=" + os.Getenv("PATH"), "TZ=JST-9"}
			ended := runBeside(t, checking(scriptTest(ctx, env, withSignals(psLook(env)), ample.script), tree, logs))
			pids := readyProcesses(t, filepath.Join(tree, "ready"))
			requireFileSoon(t, groupFile(tree))
			named, err := os.ReadFile(groupFile(tree))
			require.NoError(t, err, "expected the group file to be read")
			require.Equal(t, groupOf(pids[0], startTime(t, pids[0])), string(named), "expected the script's id and start time")

			require.NoError(t, os.WriteFile(filepath.Join(tree, "go-on"), nil, 0o600), "expected the script told to go on")
			tc.begin(stop)
			requireFileSoon(t, filepath.Join(tree, "told"))

			require.FileExists(t, groupFile(tree), "expected the file while the group is being ended")
			got := await(t, ended, 4*time.Second)
			require.ErrorIs(t, got.err, tc.want, "expected the check's end")
			require.NoFileExists(t, groupFile(tree), "expected the file removed")
		})
	}
}

func TestScriptTest_does_not_start_the_script_once_stopped(t *testing.T) {
	tree, logs := newTree(t, ": >started\n")
	ctx, stop := context.WithCancel(t.Context())
	stop()

	got, err := scriptTest(ctx, []string{"PATH=" + os.Getenv("PATH")}, withSignals(realLook()), ample.script)(tree, logs)

	require.ErrorIs(t, err, errStopped, "expected the check stopped")
	require.Equal(t, verdict{}, got, "expected no verdict")
	require.NoFileExists(t, filepath.Join(tree, "started"), "expected script/test not started")
}

// The script and its child end with status 0 when told to, which is no pass.
func TestScriptTest_tells_the_script_and_its_child_to_end_when_stopped(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, `trap ': >script-told; exit 0' TERM
`+listeningChild+sayReady+"wait\n")
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	ended := runBeside(t, checking(realCheck(ctx, ample.script), tree, logs))
	pids := readyProcesses(t, filepath.Join(tree, "ready"))

	stop()
	got := await(t, ended, 4*time.Second)

	require.ErrorIs(t, got.err, errStopped, "expected the check stopped")
	require.Equal(t, verdict{}, got.got, "expected no verdict")
	require.FileExists(t, filepath.Join(tree, "script-told"), "expected SIGTERM to the script")
	require.FileExists(t, filepath.Join(tree, "cleaned"), "expected SIGTERM to the child, and its end waited for")
	requireEnded(t, pids)
}

func TestScriptTest_kills_a_stopped_script_that_does_not_listen_after_5_seconds(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, "trap '' TERM\nsleep 30 &\n"+sayReady+"wait\n")
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	ended := runBeside(t, checking(realCheck(ctx, ample.script), tree, logs))
	pids := readyProcesses(t, filepath.Join(tree, "ready"))

	stop()
	requireNotEnded(t, ended, 4*time.Second)
	requireRunning(t, pids)
	got := await(t, ended, 2*time.Second)

	require.ErrorIs(t, got.err, errStopped, "expected the check stopped")
	requireEnded(t, pids)
}

func TestScriptTest_ends_what_the_script_left_running_and_keeps_the_verdict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		end    string
		passed bool
	}{
		{name: "after a pass", end: "exit 0\n", passed: true},
		{name: "after a fail", end: "exit 1\n", passed: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tree, logs := newTree(t, listeningChild+sayReady+tc.end)
			ended := runBeside(t, checking(realCheck(t.Context(), ample.script), tree, logs))
			// The script's own id is of a process that has ended by then.
			left := readyProcesses(t, filepath.Join(tree, "ready"))[1:]

			got := await(t, ended, 4*time.Second)

			require.NoError(t, got.err, "expected the check run")
			written, err := filepath.Glob(filepath.Join(logs, "*"))
			require.NoError(t, err, "expected the logs to be listed")
			require.Len(t, written, 1, "expected one log")
			require.Equal(t, verdict{passed: tc.passed, log: written[0], runs: 1}, got.got, "expected the script's verdict")
			require.FileExists(t, filepath.Join(tree, "cleaned"), "expected SIGTERM to the child, and its end waited for")
			requireEnded(t, left)
		})
	}
}

func TestScriptTest_kills_what_the_script_left_running_that_does_not_listen_after_5_seconds(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, "trap '' TERM\nsleep 30 &\n"+sayReady+"exit 0\n")
	// The limit passes while what the script left is being ended.
	ended := runBeside(t, checking(realCheck(t.Context(), 2*time.Second), tree, logs))
	left := readyProcesses(t, filepath.Join(tree, "ready"))[1:]

	requireNotEnded(t, ended, 4*time.Second)
	requireRunning(t, left)
	got := await(t, ended, 2*time.Second)

	require.NoError(t, got.err, "expected the check run")
	require.True(t, got.got.passed, "expected the pass to stand")
	requireEnded(t, left)
}

func TestScriptTest_is_stopped_by_a_stop_while_it_ends_what_the_script_left(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, listeningChild+sayReady+"exit 0\n")
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	ended := runBeside(t, checking(realCheck(ctx, ample.script), tree, logs))
	left := readyProcesses(t, filepath.Join(tree, "ready"))[1:]
	requireFileSoon(t, filepath.Join(tree, "told"))

	stop()
	got := await(t, ended, 4*time.Second)

	require.ErrorIs(t, got.err, errStopped, "expected the check stopped")
	require.Equal(t, verdict{}, got.got, "expected no verdict")
	requireEnded(t, left)
}

// writeProgram writes the program content to path.
func writeProgram(t *testing.T, path, content string) {
	t.Helper()
	// No fork while the program is open for writing, as in newTree.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o700), "expected the program %s", path)
}

// brokenPs is an environment whose PATH has a ps that fails, saying why.
func brokenPs(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	writeProgram(t, filepath.Join(dir, "ps"), "#!/bin/sh\necho 'ps: cannot read the process table' >&2\nexit 1\n")
	return []string{"PATH=" + dir}
}

// noPs is an environment whose PATH has no ps.
func noPs(t *testing.T) []string {
	t.Helper()
	return []string{"PATH=" + t.TempDir()}
}

// newTreeInFolder is newTree with the tree in a folder that holds nothing else
// but what a run puts beside it.
func newTreeInFolder(t *testing.T, script string) (tree, logs string) {
	t.Helper()
	made, logs := newTree(t, script)
	tree = filepath.Join(t.TempDir(), "tree")
	require.NoError(t, os.Rename(made, tree), "expected the tree in a folder of its own")
	return tree, logs
}

// lingering is shell that leaves the file ran, and keeps the script and a
// subshell of it running. Both are listed under the script's path.
const lingering = `: >ran
(i=0; while [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done) &
wait
`

// listed is the ids of the processes that ps lists with text in their command
// line.
func listed(t *testing.T, text string) []int {
	t.Helper()
	out, err := exec.Command("ps", "-A", "-ww", "-o", "pid=,args=").Output()
	require.NoError(t, err, "expected the processes to be listed")
	var pids []int
	for line := range strings.Lines(string(out)) {
		if !strings.Contains(line, text) {
			continue
		}
		pid, err := strconv.Atoi(strings.Fields(line)[0])
		require.NoError(t, err, "expected a process id in %q", line)
		pids = append(pids, pid)
	}
	return pids
}

// newLingeringTree is a tree whose script/test is lingering, and what is left of
// it is killed after the test.
func newLingeringTree(t *testing.T) (tree, logs string) {
	t.Helper()
	tree, logs = newTreeInFolder(t, lingering)
	t.Cleanup(func() {
		for _, pid := range listed(t, tree) {
			killLeft(t, pid)
		}
	})
	return tree, logs
}

// checkWithin runs the check of the tree with look, which has limit to end.
func checkWithin(t *testing.T, limit time.Duration, look lookFunc, tree, logs string) checked {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	ended := runBeside(t, checking(scriptTest(ctx, []string{"PATH=" + os.Getenv("PATH")}, withSignals(look), ample.script), tree, logs))
	t.Cleanup(stop)
	return await(t, ended, limit)
}

// requireNotStarted expects nothing of the lingering script to be left, and it
// never to have run.
func requireNotStarted(t *testing.T, tree string) {
	t.Helper()
	require.Empty(t, listed(t, tree), "expected nothing of script/test left running")
	require.NoFileExists(t, filepath.Join(tree, "ran"), "expected script/test not to have run")
}

// The script would take 30 seconds.
func TestScriptTest_does_not_start_the_script_when_it_cannot_write_the_group_file(t *testing.T) {
	t.Parallel()
	tree, logs := newLingeringTree(t)
	denyWrites(t, filepath.Dir(tree))

	got := checkWithin(t, 10*time.Second, realLook(), tree, logs)

	require.ErrorIs(t, got.err, fs.ErrPermission, "expected the write's error")
	require.Equal(t, verdict{}, got.got, "expected no verdict")
	requireNotStarted(t, tree)
}

func TestScriptTest_does_not_start_the_script_when_ps_cannot_tell_when_it_started(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		env    func(t *testing.T) []string
		failed func(t *testing.T, err error)
	}{
		{name: "there is no ps", env: noPs, failed: requireNoPs},
		{name: "ps fails", env: brokenPs, failed: requireBrokenPs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, logs := newLingeringTree(t)

			got := checkWithin(t, 10*time.Second, psLook(tc.env(t)), tree, logs)

			tc.failed(t, got.err)
			require.Equal(t, verdict{}, got.got, "expected no verdict")
			requireNotStarted(t, tree)
			require.NoFileExists(t, groupFile(tree), "expected no group file left")
		})
	}
}

func requireNoPs(t *testing.T, err error) {
	t.Helper()
	require.ErrorIs(t, err, exec.ErrNotFound, "expected ps not found")
}

func requireBrokenPs(t *testing.T, err error) {
	t.Helper()
	require.ErrorContains(t, err, "cannot read the process table", "expected what ps wrote")
}

// The look takes a while, in which a script that did not wait would have run.
// The script keeps what it finds in the group file when it starts.
func TestScriptTest_starts_the_script_only_once_its_group_is_named(t *testing.T) {
	t.Parallel()
	tree, logs := newTreeInFolder(t, "cat ../group >noted\n")
	var asked int
	var said processLook
	var early []string
	slow := func(pid int) (processLook, error) {
		<-time.After(500 * time.Millisecond)
		found, err := filepath.Glob(filepath.Join(tree, "noted"))
		if err != nil {
			return processLook{}, err
		}
		asked, early = pid, found
		said, err = realLook()(pid)
		return said, err
	}

	got, err := scriptTest(t.Context(), []string{"PATH=" + os.Getenv("PATH")}, withSignals(slow), ample.script)(tree, logs)

	require.NoError(t, err, "expected the check run")
	require.True(t, got.passed, "expected a pass")
	require.Empty(t, early, "expected the script not started while its group was being named")
	noted, err := os.ReadFile(filepath.Join(tree, "noted"))
	require.NoError(t, err, "expected what the script found")
	require.Equal(t, groupOf(asked, said.start), string(noted), "expected the group named when the script started")
}

// The script takes from the run the right to write beside the tree.
func TestScriptTest_says_why_the_group_file_of_a_passed_script_could_not_be_removed(t *testing.T) {
	t.Parallel()
	tree, logs := newTreeInFolder(t, "chmod 500 ..\n")
	t.Cleanup(func() {
		if err := os.Chmod(filepath.Dir(tree), 0o700); err != nil {
			t.Errorf("expected the folder opened again: %v", err)
		}
	})

	got := checkWithin(t, 10*time.Second, realLook(), tree, logs)

	require.ErrorIs(t, got.err, fs.ErrPermission, "expected the removal's error")
	require.NotContains(t, got.err.Error(), "left running", "expected nothing said of the script's processes")
	require.Equal(t, verdict{}, got.got, "expected no verdict")
}

// outlivesTheKill looks at processes for real, and its signal says at once, to
// anything but a look, that the group is still there. It kills the group, so
// that nothing is left running or waited for. How long endGroup waits before it
// says so is in TestEndGroup_kills_after_5_seconds_and_gives_up_after_10.
func outlivesTheKill() processControl {
	signal := func(pgid int, asked syscall.Signal) (bool, error) {
		if asked == 0 {
			return signalGroup(pgid, 0)
		}
		if _, err := signalGroup(pgid, syscall.SIGKILL); err != nil {
			return false, err
		}
		return false, errStillRunning
	}
	return processControl{look: realLook(), signal: signal}
}

func TestScriptTest_gives_no_verdict_and_keeps_the_group_file_when_the_group_outlives_the_kill(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		then    string
		begin   func(stop context.CancelFunc)
		stopped bool
		said    []string // each time the word stopped is in the error
	}{
		{name: "a script that passed", then: "exit 0\n", begin: func(context.CancelFunc) {}, stopped: false, said: nil},
		{name: "a stopped run", then: "exec sleep 30\n", begin: func(stop context.CancelFunc) { stop() }, stopped: true, said: []string{"stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tree, logs := newTreeInFolder(t, ": >ready\n"+tc.then)
			ctx, stop := context.WithCancel(t.Context())
			t.Cleanup(stop)
			ended := runBeside(t, checking(scriptTest(ctx, []string{"PATH=" + os.Getenv("PATH")}, outlivesTheKill(), ample.script), tree, logs))
			requireFileSoon(t, filepath.Join(tree, "ready"))

			tc.begin(stop)
			got := await(t, ended, 4*time.Second)

			require.ErrorIs(t, got.err, errStillRunning, "expected the group said to be still there")
			require.Equal(t, tc.stopped, errors.Is(got.err, errStopped), "expected the stop told beside it, got %v", got.err)
			require.Equal(t, tc.said, saidStopped(got.err.Error()), "expected how often stopped is said, got %q", got.err)
			require.Equal(t, tc.stopped, lastLine(got.err.Error()) == "stopped", "expected stopped alone on the last line only after a stop, got %q", got.err)
			require.Equal(t, verdict{}, got.got, "expected no verdict")
			require.FileExists(t, groupFile(tree), "expected the group file kept")
		})
	}
}

// sent is a signal to a group, and how long after the start it was sent.
type sent struct {
	signal syscall.Signal
	after  time.Duration
}

// groupEnding is what endGroup did: the signals it sent, looks left out, and how long
// it took.
type groupEnding struct {
	sent []sent
	took time.Duration
}

func TestEndGroup_kills_after_5_seconds_and_gives_up_after_10(t *testing.T) {
	signals := []sent{{signal: syscall.SIGTERM, after: 0}, {signal: syscall.SIGKILL, after: 5 * time.Second}}
	for _, tc := range []struct {
		name   string
		goneAt time.Duration
		err    error
		want   groupEnding
	}{
		{name: "gone a second after the kill", goneAt: 6 * time.Second, err: nil, want: groupEnding{sent: signals, took: 6 * time.Second}},
		{name: "never gone", goneAt: time.Hour, err: errStillRunning, want: groupEnding{sent: signals, took: 10 * time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var got groupEnding
				start := time.Now()
				signal := func(_ int, asked syscall.Signal) (bool, error) {
					if asked != 0 {
						got.sent = append(got.sent, sent{signal: asked, after: time.Since(start)})
					}
					return time.Since(start) < tc.goneAt, nil
				}

				err := endGroup(signal, 4321)
				got.took = time.Since(start)

				require.ErrorIs(t, err, tc.err, "expected how the group ended")
				require.Equal(t, tc.want, got, "expected the signals and how long it took")
			})
		})
	}
}

// The stop comes while the group is being noted. The signal keeps SIGTERM from
// the group, so that a script that was let start would run to its end.
func TestScriptTest_does_not_start_the_script_when_stopped_while_it_names_the_group(t *testing.T) {
	t.Parallel()
	tree, logs := newTreeInFolder(t, ": >ran\n")
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	stopping := func(pid int) (processLook, error) {
		stop()
		return realLook()(pid)
	}
	noSIGTERM := func(pgid int, asked syscall.Signal) (bool, error) {
		if asked == syscall.SIGTERM {
			asked = 0
		}
		return signalGroup(pgid, asked)
	}

	got, err := scriptTest(ctx, []string{"PATH=" + os.Getenv("PATH")}, processControl{look: stopping, signal: noSIGTERM}, ample.script)(tree, logs)

	require.ErrorIs(t, err, errStopped, "expected the check stopped")
	require.Equal(t, verdict{}, got, "expected no verdict")
	require.NoFileExists(t, filepath.Join(tree, "ran"), "expected script/test never to have run")
}

// sessionOf is the id of the session the process pid is in.
func sessionOf(t *testing.T, pid int) int {
	t.Helper()
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	require.Zero(t, errno, "expected the session of process %d", pid)
	return int(sid)
}

// In a session of its own the script has no terminal to stop at.
func TestScriptTest_runs_the_script_in_a_session_of_its_own(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, "sleep 30 &\n"+sayReady+"wait\n")
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	ended := runBeside(t, checking(realCheck(ctx, ample.script), tree, logs))
	pids := readyProcesses(t, filepath.Join(tree, "ready"))

	session := sessionOf(t, pids[0])

	require.NotEqual(t, sessionOf(t, os.Getpid()), session, "expected another session than the test's")
	stop()
	await(t, ended, 10*time.Second)
}

// A script that writes to /dev/stdout or /dev/stderr by path opens the log
// anew, with an offset of its own.
func TestSayEnded_says_on_a_line_of_its_own_that_script_test_was_ended(t *testing.T) {
	const ended = "land-branches: ended script/test after 2s\n"
	for _, tc := range []struct {
		name    string
		limit   time.Duration
		written string // what script/test has written to the log it was given
		flags   int    // how it then opens the log's name, if it does
		anew    string // what it writes there
		want    string
	}{
		{name: "after a whole line", limit: 2 * time.Second, written: "waiting for the port\n", flags: 0, anew: "", want: "waiting for the port\n" + ended},
		{name: "after a line that has no newline", limit: 2 * time.Second, written: "waiting for the port", flags: 0, anew: "", want: "waiting for the port\n" + ended},
		{name: "in an empty log", limit: 2 * time.Second, written: "", flags: 0, anew: "", want: ended},
		{name: "after a line written to the log opened anew", limit: 2 * time.Second, written: "", flags: os.O_WRONLY, anew: "waiting for the port\n", want: "waiting for the port\n" + ended},
		{name: "after the log was emptied by opening it anew", limit: 2 * time.Second, written: "installing the tools of the shop\n", flags: os.O_WRONLY | os.O_TRUNC, anew: "waiting for the port\n", want: "waiting for the port\n" + ended},
		{name: "at a limit of minutes", limit: 30 * time.Minute, written: "", flags: 0, anew: "", want: "land-branches: ended script/test after 30m\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := t.TempDir()
			log, err := newLog(logs)
			require.NoError(t, err, "expected a log")
			t.Cleanup(func() { require.NoError(t, log.Close(), "expected the log closed") })
			_, err = log.WriteString(tc.written)
			require.NoError(t, err, "expected the log written")
			writeAnew(t, filepath.Join(logs, filepath.Base(log.Name())), tc.flags, tc.anew)

			err = sayEnded(log, tc.limit)

			require.NoError(t, err, "expected the line written")
			content, err := os.ReadFile(log.Name())
			require.NoError(t, err, "expected the log to be read")
			require.Equal(t, tc.want, string(content), "expected the log")
		})
	}
}

// writeAnew opens the file at path once more, with flags, and writes content
// through that. With no content it leaves the file alone.
func writeAnew(t *testing.T, path string, flags int, content string) {
	t.Helper()
	if content == "" {
		return
	}
	file, err := os.OpenFile(path, flags, 0)
	require.NoError(t, err, "expected %s opened anew", path)
	_, err = file.WriteString(content)
	require.NoError(t, err, "expected %s written anew", path)
	require.NoError(t, file.Close(), "expected %s closed", path)
}

func TestNewLog_makes_a_log_in_the_folder_of_logs_that_only_its_owner_may_read(t *testing.T) {
	logs := filepath.Join(t.TempDir(), "logs")

	log, err := newLog(logs)

	require.NoError(t, err, "expected a log")
	t.Cleanup(func() { require.NoError(t, log.Close(), "expected the log closed") })
	found, err := filepath.Glob(filepath.Join(logs, "*.log"))
	require.NoError(t, err, "expected the logs to be listed")
	require.Equal(t, []string{log.Name()}, found, "expected the log in the folder, named *.log")
	info, err := log.Stat()
	require.NoError(t, err, "expected the log's mode")
	require.Equal(t, os.FileMode(0o600), info.Mode(), "expected a file only its owner may read and write")
}

// The script waits for longer than the test does, unless it is ended.
func TestScriptTest_fails_a_script_past_its_limit_though_it_exits_with_status_0_when_told_to_end(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, "trap 'exit 0' TERM\necho 'waiting for the port'\nsleep 60 &\n"+sayReady+"wait\n")
	ended := runBeside(t, checking(realCheck(t.Context(), 2*time.Second), tree, logs))
	pids := readyProcesses(t, filepath.Join(tree, "ready"))

	// Ended at its limit, and well before three times that.
	got := await(t, ended, 5*time.Second)

	require.NoError(t, got.err, "expected a failed check to be no error")
	require.Equal(t, verdict{passed: false, log: got.got.log, runs: 1}, got.got, "expected a failed verdict")
	content, err := os.ReadFile(got.got.log)
	require.NoError(t, err, "expected the log to be read")
	require.Equal(t, "waiting for the port\nland-branches: ended script/test after 2s\n", string(content), "expected the log")
	requireEnded(t, pids)
}

// What writes later is in a session of its own, so that ending the script's
// group leaves it running, with the log the script wrote to.
func TestScriptTest_keeps_the_line_of_its_limit_whole_when_what_left_its_group_writes_later(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, `echo 'waiting for the port'
setsid sh -c 'echo $$ >ready.tmp; mv ready.tmp ready
i=0; while [ ! -e go-on ] && [ $i -lt 600 ]; do sleep 0.05; i=$((i+1)); done
echo still trying; : >wrote' &
sleep 60
`)
	ended := runBeside(t, checking(realCheck(t.Context(), time.Second), tree, logs))
	readyProcesses(t, filepath.Join(tree, "ready"))
	got := await(t, ended, 10*time.Second)
	require.NoError(t, got.err, "expected the check run")

	writeTo(t, filepath.Join(tree, "go-on"), "")
	requireFileSoon(t, filepath.Join(tree, "wrote"))

	content, err := os.ReadFile(got.got.log)
	require.NoError(t, err, "expected the log to be read")
	require.Equal(t, "waiting for the port\nland-branches: ended script/test after 1s\nstill trying\n", string(content), "expected the log")
}

// The look takes longer than the limit by itself, so that a limit counted from
// any time before the script is let start would end it.
func TestScriptTest_counts_its_limit_from_each_time_it_lets_the_script_start(t *testing.T) {
	t.Parallel()
	tree, logs := newTree(t, "sleep 0.2\n")
	slow := func(pid int) (processLook, error) {
		<-time.After(1100 * time.Millisecond)
		return realLook()(pid)
	}
	check := scriptTest(t.Context(), []string{"PATH=" + os.Getenv("PATH")}, withSignals(slow), time.Second)

	first := await(t, runBeside(t, checking(check, tree, logs)), 20*time.Second)
	second := await(t, runBeside(t, checking(check, tree, logs)), 20*time.Second)

	require.NoError(t, first.err, "expected the first check run")
	require.NoError(t, second.err, "expected the second check run")
	require.Equal(t, []bool{true, true}, []bool{first.got.passed, second.got.passed}, "expected both to pass")
}

// atSIGTERM signals process groups for real, and does do before a SIGTERM.
func atSIGTERM(do func()) processControl {
	signal := func(pgid int, asked syscall.Signal) (bool, error) {
		if asked == syscall.SIGTERM {
			do()
		}
		return signalGroup(pgid, asked)
	}
	return processControl{look: realLook(), signal: signal}
}

// The SIGTERM that ends the script is sent for the one of the two that came
// first, and the other comes before it reaches the script.
func TestScriptTest_is_stopped_when_a_stop_and_the_limit_fall_together(t *testing.T) {
	t.Parallel()
	const limit = time.Second
	for _, tc := range []struct {
		name    string
		atReady func(stop context.CancelFunc) // once the script runs
		atTERM  func(stop context.CancelFunc)
	}{
		{name: "a stop once the limit has passed", atReady: func(context.CancelFunc) {}, atTERM: func(stop context.CancelFunc) { stop() }},
		{name: "a limit that passes once stopped", atReady: func(stop context.CancelFunc) { stop() }, atTERM: func(context.CancelFunc) { <-time.After(limit) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tree, logs := newTree(t, "sleep 60 &\n"+sayReady+"wait\n")
			ctx, stop := context.WithCancel(t.Context())
			t.Cleanup(stop)
			check := scriptTest(ctx, []string{"PATH=" + os.Getenv("PATH")}, atSIGTERM(func() { tc.atTERM(stop) }), limit)
			ended := runBeside(t, checking(check, tree, logs))
			pids := readyProcesses(t, filepath.Join(tree, "ready"))

			tc.atReady(stop)
			got := await(t, ended, 10*time.Second)

			require.ErrorIs(t, got.err, errStopped, "expected the check stopped")
			require.Equal(t, []string{"stopped"}, strings.Split(got.err.Error(), "\n"), "expected no other reason")
			require.Equal(t, verdict{}, got.got, "expected no verdict")
			requireEnded(t, pids)
		})
	}
}
