package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGitWith_says_why_a_git_that_cannot_be_started_failed(t *testing.T) {
	env := []string{"PATH=" + t.TempDir()}

	_, err := gitWith(t.Context(), env, &gitLock{}, ample.git, signalGroup)("/owner/shop", "rev-parse", "HEAD")

	require.Error(t, err, "expected git to fail with none on PATH")
	require.Contains(t, lastLine(err.Error()), "executable file not found", "expected the reason last")
	require.NotErrorIs(t, err, errStatusOne, "expected no status of a git that did not run")
}

// git's words are read to tell a folder that is in no repository, so a locale
// of the caller's must not translate them.
func TestGitWith_has_git_answer_in_English_in_a_caller_s_locale(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "LANGUAGE=de"}

	got, err := gitWith(t.Context(), env, &gitLock{}, ample.git, signalGroup)(t.TempDir(), "-c", "alias.language=!printenv LANGUAGE", "language")

	require.NoError(t, err, "expected the alias to run")
	require.Equal(t, "en\n", string(got), "expected git's LANGUAGE")
}

func TestGitReason_picks_the_line_that_says_why(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stderr string
		stdout string
		want   string
	}{
		{name: "an error line below others", stderr: "Rebasing (1/2)\nerror: could not apply 1234\nhint: resolve it\n", stdout: "", want: "error: could not apply 1234"},
		{name: "a fatal line below others", stderr: "warning: an error: mentioned\nfatal: not a git repository\n", stdout: "", want: "fatal: not a git repository"},
		{name: "stderr before stdout", stderr: "fatal: from stderr\n", stdout: "error: from stdout\n", want: "fatal: from stderr"},
		{name: "stdout when stderr has neither", stderr: "hint: try again\n", stdout: "error: from stdout\n", want: "error: from stdout"},
		{name: "the first line that is not blank when none has either", stderr: "\n  \nAborting\nhint: try again\n", stdout: "", want: "Aborting"},
		{name: "a line of stdout when stderr is empty", stderr: "", stdout: "CONFLICT in fonts.txt\n", want: "CONFLICT in fonts.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gitReason(tc.stderr, tc.stdout)

			require.Equal(t, tc.want, got, "expected git's reason")
		})
	}
}

// The alias stands for a git that fails with the lines of SAYS on stderr.
func TestGitWith_knows_a_folder_in_no_repository_by_how_the_reason_begins(t *testing.T) {
	for _, tc := range []struct {
		name string
		says string
		want bool
	}{
		{name: "the reason begins with git's words, below another line", says: "warning: x\nfatal: not a git repository (or any of the parent directories): .git", want: true},
		{name: "the reason holds them further on", says: "fatal: cannot change to '/w/not a git repository': No such file or directory", want: false},
		{name: "only a line after the reason begins with them", says: "fatal: bad config\nfatal: not a git repository", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "SAYS=" + tc.says}

			_, err := gitWith(t.Context(), env, &gitLock{}, ample.git, signalGroup)(t.TempDir(), "-c", `alias.stop=!printf '%s\n' "$SAYS" >&2; exit 128`, "stop")

			require.Error(t, err, "expected the alias to fail")
			require.Equal(t, tc.want, errors.Is(err, errNotRepository), "expected whether %v says there is no repository", err)
		})
	}
}

func TestGitWith_names_the_git_command_that_failed_past_an_option_before_it(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}

	_, err := gitWith(t.Context(), env, &gitLock{}, ample.git, signalGroup)(t.TempDir(), "--attr-source=HEAD", "merge-tree", "--write-tree", "main", "fonts")

	require.ErrorIs(t, err, errNotRepository, "expected git to find no repository")
	first, _, _ := strings.Cut(err.Error(), "\n")
	require.Equal(t, "git merge-tree failed:", first, "expected the command named")
}

// git ends with status 1 to say no, as merge-tree does at a conflict, and with
// another when it could not tell.
func TestGitWith_knows_a_git_that_ended_with_status_1(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alias string // the git command that fails
		want  bool
	}{
		{name: "status 1", alias: `alias.stop=!echo 'error: no' >&2; exit 1`, want: true},
		{name: "status 128", alias: `alias.stop=!echo 'error: no' >&2; exit 128`, want: false},
		{name: "status 129", alias: `alias.stop=!echo 'error: no' >&2; exit 129`, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}

			_, err := gitWith(t.Context(), env, &gitLock{}, ample.git, signalGroup)(t.TempDir(), "-c", tc.alias, "stop")

			require.Error(t, err, "expected the alias to fail")
			require.Equal(t, tc.want, errors.Is(err, errStatusOne), "expected whether %v says git ended with status 1", err)
			require.Equal(t, "error: no", lastLine(err.Error()), "expected git's reason still last")
		})
	}
}

// A Ctrl-C at a terminal signals every process of the command's group.
func TestGitWith_runs_git_in_a_process_group_of_its_own(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}

	got, err := gitWith(t.Context(), env, &gitLock{}, ample.git, signalGroup)(t.TempDir(), "-c", "alias.group=!ps -o pgid= -p $$", "group")

	require.NoError(t, err, "expected git to run")
	require.NotEqual(t, strconv.Itoa(syscall.Getpgrp()), strings.TrimSpace(string(got)), "expected git outside the test's process group")
}

// gitResult is what a git wrote and how it ended.
type gitResult struct {
	out []byte
	err error
}

// runLeaving runs a git alias that leaves a child of 30 seconds, which keeps
// git's stderr, and then does then. git has a limit that passes before that
// output is closed. It returns what git gave within 10 seconds, and the child's
// id. The child is killed after the test.
func runLeaving(t *testing.T, then string) (gitResult, []int) {
	t.Helper()
	dir := t.TempDir()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	var running sync.WaitGroup
	t.Cleanup(func() { running.Wait() })
	killListed(t, filepath.Join(dir, "child"))
	gave := make(chan gitResult, 1)
	running.Go(func() {
		out, err := gitWith(t.Context(), env, &gitLock{}, 800*time.Millisecond, signalGroup)(dir, "-c", "alias.leave=!sleep 30 >/dev/null & echo $! >child; "+then, "leave")
		gave <- gitResult{out: out, err: err}
	})
	got := await(t, gave, 10*time.Second)
	return got, readyProcesses(t, filepath.Join(dir, "child"))
}

func TestGitWith_takes_a_git_that_ended_with_0_as_done_though_its_stderr_is_still_held(t *testing.T) {
	t.Parallel()
	got, child := runLeaving(t, "echo said")

	require.NoError(t, got.err, "expected git to have succeeded")
	require.Equal(t, "said\n", string(got.out), "expected what git wrote")
	requireRunning(t, child)
}

func TestGitWith_says_why_a_git_failed_though_its_stderr_is_still_held(t *testing.T) {
	t.Parallel()
	got, child := runLeaving(t, "echo 'error: no' >&2; exit 1")

	require.ErrorIs(t, got.err, errStatusOne, "expected git's status 1")
	require.NotErrorIs(t, got.err, errOverdue, "expected a git that ended within its limit")
	require.Equal(t, "error: no", lastLine(got.err.Error()), "expected git's reason last")
	requireRunning(t, child)
}

// hangingGit is an environment whose git is a stand-in that starts a child with
// the shell child, writes to the file ready which processes the two are and
// waits.
func hangingGit(t *testing.T, child string) (env []string, ready string) {
	t.Helper()
	dir := t.TempDir()
	ready = filepath.Join(dir, "ready")
	writeProgram(t, filepath.Join(dir, "git"), fmt.Sprintf("#!/bin/sh\n%[1]s\necho \"$$ $!\" >'%[2]s.tmp'\nmv '%[2]s.tmp' '%[2]s'\nwait\n", child, ready))
	return []string{"PATH=" + dir + ":" + os.Getenv("PATH")}, ready
}

// startGit runs a git with limit beside the test. What the file ready names is
// killed after the test.
func startGit(t *testing.T, env []string, ready string, limit time.Duration, args ...string) <-chan gitResult {
	t.Helper()
	dir := t.TempDir()
	gave := runBeside(t, func() gitResult {
		out, err := gitWith(t.Context(), env, &gitLock{}, limit, signalGroup)(dir, args...)
		return gitResult{out: out, err: err}
	})
	killListed(t, ready)
	return gave
}

func TestGitWith_ends_a_git_past_its_limit_with_its_group_and_names_the_command_last(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args    []string
		command string
	}{
		{args: []string{"worktree", "add", "--quiet", "tree"}, command: "worktree add"},
		{args: []string{"worktree", "list", "--porcelain"}, command: "worktree list"},
		{args: []string{"status", "--porcelain"}, command: "status"},
		{args: []string{"--attr-source=HEAD", "merge-tree", "--write-tree", "main", "fonts"}, command: "merge-tree"},
		{args: []string{"merge", "--ff-only", "fonts"}, command: "merge"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			env, ready := hangingGit(t, "sleep 60 &")
			gave := startGit(t, env, ready, 2*time.Second, tc.args...)
			pids := readyProcesses(t, ready)

			// Ended at its limit, and well before three times that.
			got := await(t, gave, 5*time.Second)

			require.ErrorIs(t, got.err, errOverdue, "expected git ended at its limit")
			require.Equal(t, "git "+tc.command+" did not end within 2s", lastLine(got.err.Error()), "expected the reason last")
			requireEnded(t, pids)
		})
	}
}

// survivesTheKill signals process groups for real and keeps in sent what it was
// asked to send. A look says that the group is there, and once SIGKILL has been
// sent that it is still there.
func survivesTheKill(sent *[]syscall.Signal) signalFunc {
	return func(pgid int, asked syscall.Signal) (bool, error) {
		if asked != 0 {
			*sent = append(*sent, asked)
			return signalGroup(pgid, asked)
		}
		if slices.Contains(*sent, syscall.SIGKILL) {
			return false, errStillRunning
		}
		return true, nil
	}
}

// Neither the stand-in git nor its child listens to SIGTERM. The child holds
// none of git's output.
func TestGitWith_kills_the_group_of_a_git_past_its_limit_and_tells_when_it_outlives_that(t *testing.T) {
	t.Parallel()
	env, ready := hangingGit(t, "trap '' TERM\nsleep 60 >/dev/null 2>&1 &")
	var sent []syscall.Signal
	dir := t.TempDir()
	gave := runBeside(t, func() gitResult {
		out, err := gitWith(t.Context(), env, &gitLock{}, time.Second, survivesTheKill(&sent))(dir, "status")
		return gitResult{out: out, err: err}
	})
	killListed(t, ready)
	pids := readyProcesses(t, ready)

	got := await(t, gave, 15*time.Second)

	require.ErrorIs(t, got.err, errStillRunning, "expected the group said to be still there")
	require.ErrorIs(t, got.err, errOverdue, "expected git ended at its limit")
	require.Equal(t, []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}, sent, "expected the signals to git's group")
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pids[1], 0), syscall.ESRCH) }, 10*time.Second, 10*time.Millisecond, "expected git's child killed")
}

func TestGitWith_does_not_start_git_with_a_limit_of_zero(t *testing.T) {
	t.Parallel()
	env, ready := hangingGit(t, "sleep 20 &")

	got := await(t, startGit(t, env, ready, 0, "status"), 10*time.Second)

	require.ErrorIs(t, got.err, errOverdue, "expected git ended at its limit")
	require.NoFileExists(t, ready, "expected git not started")
}

// The wait between the two is longer than the limit, which each git returns well
// within.
func TestGitWith_counts_the_limit_from_each_git_it_runs(t *testing.T) {
	t.Parallel()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}
	git, dir := gitWith(t.Context(), env, &gitLock{}, time.Second, signalGroup), t.TempDir()
	_, err := git(dir, "version")
	require.NoError(t, err, "expected the first git to run")
	<-time.After(1100 * time.Millisecond)

	_, err = git(dir, "version")

	require.NoError(t, err, "expected the second git to have a limit of its own")
}

func TestOverdueError_names_a_limit_of_minutes_without_its_zero_seconds(t *testing.T) {
	err := overdueError("/owner/shop", []string{"worktree", "add", "--quiet", "tree"}, 5*time.Minute)

	require.Equal(t, "git worktree add did not end within 5m", lastLine(err.Error()), "expected the reason last")
}
