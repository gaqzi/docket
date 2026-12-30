// What a run of git gives back, and how a failed one says why, for each way a
// caller tells apart.

package git_test

import (
	"context"
	"errors"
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

	"docket/internal/git"
	"docket/internal/testsetup"
)

// standIn is a git that runs body, under a limit it keeps well within unless
// body waits.
func standIn(t *testing.T, body string) git.Program {
	t.Helper()
	path := filepath.Join(t.TempDir(), "git")
	testsetup.WriteScript(t, path, "#!/bin/sh\n"+body+"\n")
	return git.Program{Path: path, Limit: 5 * time.Second}
}

func TestProgram_Run_returns_what_git_wrote_to_stdout(t *testing.T) {
	program := standIn(t, "echo web/cart.go\necho 'warning: slow' >&2")

	out, err := program.Run(t.Context(), t.TempDir(), "ls-files")

	require.NoError(t, err, "expected the run to succeed")
	require.Equal(t, "web/cart.go\n", string(out), "expected stdout alone")
}

func TestProgram_Run_keeps_the_reason_git_gave_on_stderr_with_its_exit(t *testing.T) {
	program := standIn(t, "echo 'fatal: bad revision' >&2\nexit 128")

	_, err := program.Run(t.Context(), t.TempDir(), "ls-files")

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	var exited *exec.ExitError
	require.ErrorAs(t, err, &exited, "expected the exit of git")
	require.Equal(t, "fatal: bad revision\n", failed.Stderr, "expected what git wrote to stderr")
	require.False(t, failed.NotRepository(), "expected a failure other than no repository")
}

func TestProgram_Run_tells_apart_a_folder_in_no_repository(t *testing.T) {
	dir := t.TempDir()
	// git stops looking here, wherever the temporary folders are.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	program := git.Program{Path: "git", Limit: 5 * time.Second}

	_, err := program.Run(t.Context(), dir, "ls-files")

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	var exited *exec.ExitError
	require.ErrorAs(t, err, &exited, "expected the exit of git")
	require.True(t, failed.NotRepository(), "expected no repository, got: %s", failed.Stderr)
}

func TestProgram_Run_ends_a_git_past_its_limit_and_says_it_did_not_answer(t *testing.T) {
	program := standIn(t, "exec sleep 10")
	program.Limit = 100 * time.Millisecond

	start := time.Now()
	_, err := program.Run(t.Context(), t.TempDir(), "ls-files")
	took := time.Since(start)

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.ErrorIs(t, err, context.DeadlineExceeded, "expected the limit to be the cause")
	require.Equal(t, "git did not answer in time", failed.Stderr, "expected the words for a git with no answer")
	require.False(t, failed.NotRepository(), "expected a failure other than no repository")
	require.Less(t, took, 3*time.Second, "expected the run to end soon after its limit")
}

func TestProgram_Run_names_a_folder_that_is_gone(t *testing.T) {
	program := standIn(t, ":")
	gone := filepath.Join(t.TempDir(), "gone")

	_, err := program.Run(t.Context(), gone, "ls-files")

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.ErrorContains(t, err, "chdir "+gone+": no such file or directory", "expected the folder that is gone to be named")
}

// endProcessNamedIn ends the process whose id is in file, when there is one.
func endProcessNamedIn(t *testing.T, file string) {
	t.Helper()
	said, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	require.NoError(t, err, "cleanup: the child's process id")
	pid, err := strconv.Atoi(strings.TrimSpace(string(said)))
	require.NoError(t, err, "cleanup: the child's process id")
	_ = syscall.Kill(pid, syscall.SIGKILL) //nolint:errcheck // the process has ended already unless the test failed (agreed cleanup-failure-dropped)
}

func TestProgram_Run_ends_what_git_started_when_git_is_cut_off(t *testing.T) {
	t.Parallel()
	// The child's id is moved into place, so the file is never half written.
	program := standIn(t, "sleep 30 &\necho $! >child.tmp\nmv child.tmp child\nwait")
	// Only the cancel is to end this run.
	program.Limit = time.Minute
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	t.Cleanup(func() { endProcessNamedIn(t, child) })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var run sync.WaitGroup
	var err error

	run.Go(func() {
		_, err = program.Run(ctx, dir, "ls-files")
	})
	require.Eventually(t, func() bool { _, err := os.Stat(child); return err == nil },
		10*time.Second, 10*time.Millisecond, "setup: expected git's child to say that it runs")
	cancel()
	run.Wait()

	require.ErrorIs(t, err, context.Canceled, "expected the cancel to end the run")
	said, err := os.ReadFile(child)
	require.NoError(t, err, "setup: the child's process id")
	pid, err := strconv.Atoi(strings.TrimSpace(string(said)))
	require.NoError(t, err, "setup: the child's process id")
	require.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) },
		5*time.Second, 10*time.Millisecond, "expected git's child, process %d, to have ended", pid)
}

func TestProgram_Run_tells_a_caller_that_cancels_apart_from_the_limit(t *testing.T) {
	program := standIn(t, "exec sleep 10")
	ctx, cancel := context.WithCancel(t.Context())
	// The outcome is the same when the cancel comes before git has started.
	time.AfterFunc(100*time.Millisecond, cancel)

	_, err := program.Run(ctx, t.TempDir(), "ls-files")

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.ErrorIs(t, err, context.Canceled, "expected the caller to be the cause")
	require.Equal(t, "git did not answer in time", failed.Stderr, "expected the words for a git with no answer")
	require.False(t, failed.NotRepository(), "expected a failure other than no repository")
}

func TestProgram_Run_keeps_from_git_what_points_it_at_another_repository(t *testing.T) {
	t.Setenv("GIT_DIR", "set")
	t.Setenv("GIT_WORK_TREE", "set")
	t.Setenv("GIT_COMMON_DIR", "set")
	t.Setenv("GIT_INDEX_FILE", "set")
	t.Setenv("GIT_OBJECT_DIRECTORY", "set")
	t.Setenv("GIT_NAMESPACE", "set")
	t.Setenv("GIT_ALTERNATE_OBJECT_DIRECTORIES", "set")
	t.Setenv("GIT_AUTHOR_NAME", "set")
	program := standIn(t, `echo "GIT_DIR ${GIT_DIR-dropped}"
echo "GIT_WORK_TREE ${GIT_WORK_TREE-dropped}"
echo "GIT_COMMON_DIR ${GIT_COMMON_DIR-dropped}"
echo "GIT_INDEX_FILE ${GIT_INDEX_FILE-dropped}"
echo "GIT_OBJECT_DIRECTORY ${GIT_OBJECT_DIRECTORY-dropped}"
echo "GIT_NAMESPACE ${GIT_NAMESPACE-dropped}"
echo "GIT_ALTERNATE_OBJECT_DIRECTORIES ${GIT_ALTERNATE_OBJECT_DIRECTORIES-dropped}"
echo "GIT_AUTHOR_NAME ${GIT_AUTHOR_NAME-dropped}"`)

	out, err := program.Run(t.Context(), t.TempDir(), "ls-files")

	require.NoError(t, err, "expected the run to succeed")
	require.Equal(t, `GIT_DIR dropped
GIT_WORK_TREE dropped
GIT_COMMON_DIR dropped
GIT_INDEX_FILE dropped
GIT_OBJECT_DIRECTORY dropped
GIT_NAMESPACE dropped
GIT_ALTERNATE_OBJECT_DIRECTORIES dropped
GIT_AUTHOR_NAME set
`, string(out), "expected the rest of the environment alone")
}

// runGit runs the real git in dir with no configuration but a name, and returns
// what it wrote, without the last newline.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "setup: git %v, got: %s", args, out)
	return strings.TrimSuffix(string(out), "\n")
}

// repository is a main checkout with the branch fonts, one commit ahead of main
// and checked out in the worktree beside it, and the tag v1.
func repository(t *testing.T) (main, worktree string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: the temporary folder's real path")
	main, worktree = filepath.Join(root, "Björn's shop"), filepath.Join(root, "Björn's fonts")
	runGit(t, root, "init", "-q", "-b", "main", main)
	require.NoError(t, os.Mkdir(filepath.Join(main, "web"), 0o700), "setup: a folder")
	require.NoError(t, os.WriteFile(filepath.Join(main, "web", "prices.txt"), []byte("apple 1\n"), 0o600), "setup: a file")
	runGit(t, main, "add", ".")
	runGit(t, main, "commit", "-q", "-m", "initial")
	runGit(t, main, "tag", "v1")
	runGit(t, main, "worktree", "add", "-q", "-b", "fonts", worktree)
	runGit(t, worktree, "commit", "-q", "--allow-empty", "-m", "fonts")
	return main, worktree
}

func TestProgram_MainCheckout_is_the_same_from_every_folder_of_the_repository(t *testing.T) {
	t.Parallel()
	main, worktree := repository(t)
	program := git.Program{Path: "git", Limit: 5 * time.Second}
	for _, tc := range []struct{ name, dir string }{
		{name: "from its root", dir: main},
		{name: "from a folder in it", dir: filepath.Join(main, "web")},
		{name: "from a worktree", dir: worktree},
		{name: "from a folder in a worktree", dir: filepath.Join(worktree, "web")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := program.MainCheckout(t.Context(), tc.dir)

			require.NoError(t, err, "expected the main checkout of %s", tc.dir)
			require.Equal(t, main, got, "expected the main checkout")
		})
	}
}

func TestProgram_MainCheckout_fails_in_no_repository(t *testing.T) {
	t.Parallel()

	_, err := git.Program{Path: "git", Limit: 5 * time.Second}.MainCheckout(t.Context(), t.TempDir())

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.True(t, failed.NotRepository(), "expected no repository, got: %s", failed.Stderr)
}

func TestProgram_BranchCommit_is_the_full_id_of_the_branch(t *testing.T) {
	t.Parallel()
	main, _ := repository(t)
	// A tag of the same name is what git would take for the bare name.
	runGit(t, main, "tag", "fonts", "main")
	want := runGit(t, main, "rev-parse", "refs/heads/fonts")

	got, err := git.Program{Path: "git", Limit: 5 * time.Second}.BranchCommit(t.Context(), filepath.Join(main, "web"), "fonts")

	require.NoError(t, err, "expected the commit of fonts")
	require.Equal(t, want, got, "expected the branch's commit, not the tag's")
}

func TestProgram_BranchCommit_fails_with_a_reason_for_what_is_no_branch(t *testing.T) {
	t.Parallel()
	main, _ := repository(t)
	program := git.Program{Path: "git", Limit: 5 * time.Second}
	for _, tc := range []struct{ name, branch string }{
		{name: "a name no branch has", branch: "cart"},
		{name: "a blank name", branch: ""},
		{name: "revision syntax on a branch", branch: "fonts~1"},
		{name: "a branch's commit by a peel", branch: "fonts^{commit}"},
		{name: "HEAD", branch: "HEAD"},
		{name: "a tag", branch: "v1"},
		{name: "a ref in full", branch: "refs/heads/fonts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := program.BranchCommit(t.Context(), main, tc.branch)

			var failed *git.Error
			require.ErrorAs(t, err, &failed, "expected %q to be no branch, got %q", tc.branch, got)
			require.NotEmpty(t, strings.TrimSpace(failed.Stderr), "expected a reason from git")
		})
	}
}
