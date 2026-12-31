// The black-box cases of the land-branches command live here, each running the
// built binary on a throwaway repository: a branch that passes lands, one that
// fails does not, one that conflicts with main is named with its files, one
// that is not there is refused, and a run stopped with SIGTERM leaves nothing
// running. The file is small because the rest is tested in
// the package: the ways script/test can end in check_test.go, the command line,
// its usage, a missing cache folder and an unwritable stdout in run_test.go,
// the other refusals, uncommitted work in the main checkout and what git itself
// does, rerere and rebase.updateRefs among it, in repo_test.go, which paths are
// in the way in uncommitted_test.go, the steps of a
// landing in land_test.go, git's reason, also of a git that cannot be started,
// and the language it answers in, in reason_test.go and the environments in
// env_test.go. What else a stop does is in check_test.go, land_test.go and
// repo_test.go, and which signals stop a run, SIGINT among them, in
// run_test.go. How runs take turns is in turn_test.go, and what a run finds that
// a killed one left, git's lock among it, in leftover_test.go.

package main_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

// landBinary is the path of the land-branches binary, built once for the whole
// run.
var landBinary string

func TestMain(m *testing.M) {
	dir, err := buildBinary()
	if err != nil {
		fmt.Fprintln(os.Stderr, "expected the binary to build:", err)
		removeBinaryDir(dir)
		os.Exit(1)
	}
	// goleak exits the process itself, so the folder is removed in its cleanup.
	goleak.VerifyTestMain(m, goleak.Cleanup(func(code int) {
		removeBinaryDir(dir)
		os.Exit(code)
	}))
}

// buildBinary builds land-branches into a new folder, which it returns also
// when the build fails.
func buildBinary() (string, error) {
	dir, err := os.MkdirTemp("", "land-branches-bin-")
	if err != nil {
		return "", fmt.Errorf("make a directory for it: %w", err)
	}
	landBinary = filepath.Join(dir, "land-branches")
	if out, err := exec.Command("go", "build", "-o", landBinary, ".").CombinedOutput(); err != nil {
		return dir, fmt.Errorf("%w\n%s", err, out)
	}
	return dir, nil
}

func removeBinaryDir(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, "expected the binary's directory to be removed:", err)
	}
}

// shop is a repository in a temporary folder that also holds the HOME and the
// cache folder of everything run on it. Its main checkout is in shop, on main,
// and the branch fonts has two commits made before main's newest one, checked
// out in the worktree home/fonts.
type shop struct {
	root  string
	main  string
	fonts string
}

// recordRun is the start of every script/test: it adds a line to the file runs,
// outside the repository, saying how it was started and on which commit.
const recordRun = `#!/bin/sh
stdin=$(cat)
gitvars=$(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p' | tr '\n' ' ')
echo "head=$(git rev-parse HEAD) args=$# cwd=$(pwd -P) CI=${CI-unset} stdin=[$stdin] git=[$gitvars]" >>'%s'
`

// newShop makes a shop whose script/test records its run and then does checks.
func newShop(t *testing.T, checks string) shop {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temporary folder's real path")
	s := shop{root: root, main: filepath.Join(root, "shop"), fonts: filepath.Join(root, "home", "fonts")}
	writeFile(t, filepath.Join(root, "home", ".gitconfig"), "[user]\n\tname = Shop\n\temail = shop@example.com\n[commit]\n\tgpgsign = false\n", 0o600)

	s.git(t, root, "init", "-q", "-b", "main", s.main)
	writeFile(t, filepath.Join(s.main, "script", "test"), fmt.Sprintf(recordRun, filepath.Join(root, "runs"))+checks+"\n", 0o700)
	writeFile(t, filepath.Join(s.main, "prices.txt"), "apple 1\n", 0o600)
	s.commit(t, s.main, "initial")

	s.git(t, s.main, "worktree", "add", "-q", "-b", "fonts", s.fonts)
	writeFile(t, filepath.Join(s.fonts, "fonts.txt"), "serif\n", 0o600)
	s.commit(t, s.fonts, "fonts one")
	writeFile(t, filepath.Join(s.fonts, "fonts.txt"), "serif\nsans\n", 0o600)
	s.commit(t, s.fonts, "fonts two")

	writeFile(t, filepath.Join(s.main, "prices.txt"), "apple 2\n", 0o600)
	s.commit(t, s.main, "newest")
	return s
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	require.NoError(t, err, "expected the folder of %s", path)
	err = os.WriteFile(path, []byte(content), mode)
	require.NoError(t, err, "expected %s to be written", path)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err, "expected %s to be read", path)
	return string(content)
}

// env keeps git, and whatever the command starts, away from the user's and the
// machine's files and from any GIT_DIR of a surrounding hook.
func (s shop) env() []string {
	home := filepath.Join(s.root, "home")
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"XDG_CACHE_HOME=" + filepath.Join(s.root, "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL=" + filepath.Join(home, ".gitconfig"),
		"GIT_CONFIG_NOSYSTEM=1",
	}
}

// git runs git in dir and returns what it wrote, without the last newline.
func (s shop) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = s.env()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "expected git %v to succeed, got:\n%s", args, out)
	return strings.TrimSuffix(string(out), "\n")
}

func (s shop) commit(t *testing.T, dir, subject string) {
	t.Helper()
	s.git(t, dir, "add", "-A")
	s.git(t, dir, "commit", "-q", "-m", subject)
}

// rev is the full id of the commit a name points at.
func (s shop) rev(t *testing.T, name string) string {
	t.Helper()
	return s.git(t, s.main, "rev-parse", name)
}

// history is the subjects of main's commits, newest first.
func (s shop) history(t *testing.T) []string {
	t.Helper()
	return strings.Split(s.git(t, s.main, "log", "--format=%s", "main"), "\n")
}

// work is the folder the command keeps for this repository.
func (s shop) work() string {
	sum := sha256.Sum256([]byte(filepath.Join(s.main, ".git")))
	return filepath.Join(s.root, "cache", "land-branches", "shop-"+hex.EncodeToString(sum[:])[:8])
}

// logs is the paths of the files in the command's folder of logs.
func (s shop) logs(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(s.work(), "logs", "*"))
	require.NoError(t, err, "expected the logs to be listed")
	return paths
}

// runs is the lines script/test added, one per run.
func (s shop) runs(t *testing.T) []string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(s.root, "runs"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	require.NoError(t, err, "expected the runs to be read")
	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

// untouched is what a run of the command must leave as it was. Worktrees lacks
// the commit of each, as main's moves when a branch lands.
type untouched struct {
	Fonts     string
	Worktrees []string
	Branches  string
}

func (s shop) untouched(t *testing.T) untouched {
	t.Helper()
	var worktrees []string
	for line := range strings.Lines(s.git(t, s.main, "worktree", "list", "--porcelain")) {
		worktrees = appendUnlessHead(worktrees, strings.TrimSpace(line))
	}
	return untouched{Fonts: s.rev(t, "fonts"), Worktrees: worktrees, Branches: s.git(t, s.main, "branch")}
}

func appendUnlessHead(lines []string, line string) []string {
	if strings.HasPrefix(line, "HEAD ") {
		return lines
	}
	return append(lines, line)
}

// leaveUncommitted changes a tracked file of fonts' worktree and adds one.
func (s shop) leaveUncommitted(t *testing.T) {
	t.Helper()
	writeFile(t, filepath.Join(s.fonts, "fonts.txt"), "serif\nsans\nmono\n", 0o600)
	writeFile(t, filepath.Join(s.fonts, "notes.txt"), "kerning\n", 0o600)
}

func (s shop) requireUncommittedKept(t *testing.T) {
	t.Helper()
	require.Equal(t, " M fonts.txt\n?? notes.txt", s.git(t, s.fonts, "status", "--porcelain"), "expected the worktree of fonts as it was")
	require.Equal(t, "serif\nsans\nmono\n", readFile(t, filepath.Join(s.fonts, "fonts.txt")), "expected the uncommitted change kept")
	require.Equal(t, "kerning\n", readFile(t, filepath.Join(s.fonts, "notes.txt")), "expected the untracked file kept")
}

type result struct {
	stdout string
	stderr string
	status int
}

// land runs the binary in dir, with something on its stdin, and returns what it
// wrote.
func (s shop) land(t *testing.T, dir string, extraEnv []string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, landBinary, args...)
	cmd.Dir = dir
	cmd.Env = append(s.env(), extraEnv...)
	cmd.Stdin = strings.NewReader("typed by the caller\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	status := 0
	if err != nil {
		exit, ok := errors.AsType[*exec.ExitError](err)
		require.True(t, ok, "expected the binary to run, got %v", err)
		status = exit.ExitCode()
	}
	return result{stdout: stdout.String(), stderr: stderr.String(), status: status}
}

// outcome is the one JSON line the command wrote on stdout.
func outcome(t *testing.T, got result) map[string]any {
	t.Helper()
	require.Regexp(t, `\A[^\n]+\n\z`, got.stdout, "expected one line on stdout, stderr %q", got.stderr)
	var line map[string]any
	err := json.Unmarshal([]byte(got.stdout), &line)
	require.NoError(t, err, "expected JSON on stdout, got %q", got.stdout)
	return line
}

func TestLandBranches_lands_a_branch_that_passes(t *testing.T) {
	t.Parallel()
	s := newShop(t, "echo 'all tests passed'\necho 'one warning' >&2")
	s.leaveUncommitted(t)
	before := s.untouched(t)
	hook := []string{"GIT_DIR=" + filepath.Join(s.root, "elsewhere"), "GIT_WORK_TREE=" + s.root, "GIT_AUTHOR_NAME=Hook"}

	got := s.land(t, s.fonts, hook, "fonts")

	require.Equal(t, 0, got.status, "expected exit status 0, stderr %q", got.stderr)
	landed := s.rev(t, "main")
	require.Equal(t, map[string]any{"outcome": "landed", "branch": "fonts", "commit": landed, "tests": 1.0}, outcome(t, got), "expected the landed line")
	require.Equal(t, []string{"fonts two", "fonts one", "newest", "initial"}, s.history(t), "expected fonts' commits on main's newest, with no merge commit")
	require.Empty(t, s.git(t, s.main, "status", "--porcelain"), "expected the files of the main checkout to be those of main")
	require.Equal(t, []string{"head=" + landed + " args=0 cwd=" + filepath.Join(s.work(), "tree") + " CI=1 stdin=[] git=[]"}, s.runs(t), "expected one run, of the commit that landed, in the command's worktree")
	require.Len(t, s.logs(t), 1, "expected one log")
	log := readFile(t, s.logs(t)[0])
	require.Contains(t, log, "all tests passed\n", "expected script/test's stdout in the log")
	require.Contains(t, log, "one warning\n", "expected script/test's stderr in the log")
	require.Equal(t, before, s.untouched(t), "expected fonts, the worktrees and the branches as they were")
	s.requireUncommittedKept(t)
	require.NoDirExists(t, filepath.Join(s.work(), "tree"), "expected the command's worktree removed")
}

func TestLandBranches_does_not_land_a_branch_that_fails(t *testing.T) {
	t.Parallel()
	s := newShop(t, "if [ -e fonts.txt ]; then echo '3 tests failed'; exit 1; fi")
	s.leaveUncommitted(t)
	before := s.untouched(t)
	onto := s.rev(t, "main")

	got := s.land(t, s.fonts, nil, "fonts")

	require.Equal(t, 1, got.status, "expected exit status 1, stderr %q", got.stderr)
	require.Equal(t, onto, s.rev(t, "main"), "expected main where it was")
	require.Len(t, s.runs(t), 1, "expected script/test to have run once")
	require.Len(t, s.logs(t), 1, "expected one log")
	first := s.logs(t)[0]
	require.Equal(t, map[string]any{"outcome": "failed", "branch": "fonts", "onto": onto, "log": first, "tests": 1.0}, outcome(t, got), "expected the failed line")
	require.Contains(t, readFile(t, first), "3 tests failed", "expected what script/test printed in the log")
	require.Equal(t, before, s.untouched(t), "expected fonts, the worktrees and the branches as they were")
	s.requireUncommittedKept(t)
	require.NoDirExists(t, filepath.Join(s.work(), "tree"), "expected the command's worktree removed")

	again := s.land(t, s.fonts, nil, "fonts")

	require.NotEqual(t, first, outcome(t, again)["log"], "expected a new log for the next run")
	require.Len(t, s.logs(t), 2, "expected the first run's log still there")
}

func TestLandBranches_names_the_files_a_branch_conflicts_with_main_in(t *testing.T) {
	t.Parallel()
	s := newShop(t, "exit 0")
	writeFile(t, filepath.Join(s.main, "a.txt"), "one\n", 0o600)
	writeFile(t, filepath.Join(s.main, "docs", "b c.txt"), "one\n", 0o600)
	s.commit(t, s.main, "both files")
	s.git(t, s.fonts, "rebase", "-q", "main")
	writeFile(t, filepath.Join(s.fonts, "a.txt"), "serif\n", 0o600)
	writeFile(t, filepath.Join(s.fonts, "docs", "b c.txt"), "serif\n", 0o600)
	s.commit(t, s.fonts, "serif")
	writeFile(t, filepath.Join(s.main, "a.txt"), "slab\n", 0o600)
	writeFile(t, filepath.Join(s.main, "docs", "b c.txt"), "slab\n", 0o600)
	s.commit(t, s.main, "slab")
	before := s.untouched(t)
	onto := s.rev(t, "main")

	got := s.land(t, s.main, nil, "fonts")

	require.Equal(t, 1, got.status, "expected exit status 1, stderr %q", got.stderr)
	require.Equal(t, map[string]any{"outcome": "conflict", "branch": "fonts", "onto": onto, "files": []any{"a.txt", "docs/b c.txt"}, "tests": 0.0}, outcome(t, got), "expected the conflict line")
	require.Empty(t, s.runs(t), "expected script/test not run")
	require.Equal(t, onto, s.rev(t, "main"), "expected main where it was")
	require.Equal(t, before, s.untouched(t), "expected fonts, the worktrees and the branches as they were")
	require.NoDirExists(t, filepath.Join(s.work(), "tree"), "expected the command's worktree removed")
}

func TestLandBranches_refuses_a_branch_that_is_not_there(t *testing.T) {
	t.Parallel()
	s := newShop(t, "exit 0")
	before := s.untouched(t)

	got := s.land(t, s.main, nil, "nope")

	require.Equal(t, 2, got.status, "expected exit status 2, stderr %q", got.stderr)
	require.Regexp(t, `(\A|\n)there is no branch nope\n\z`, got.stderr, "expected the reason last on stderr")
	require.Empty(t, got.stdout, "expected nothing on stdout")
	require.Empty(t, s.runs(t), "expected script/test not run")
	require.Equal(t, before, s.untouched(t), "expected fonts, the worktrees and the branches as they were")
	require.NoDirExists(t, filepath.Join(s.work(), "tree"), "expected no worktree made")
	require.NoDirExists(t, filepath.Join(s.work(), "logs"), "expected no log")
}

// The script/test starts a child, says which processes they are and waits.
func TestLandBranches_stopped_with_SIGTERM_ends_its_checks_and_leaves_main(t *testing.T) {
	t.Parallel()
	s := newShop(t, `sleep 30 &
echo "$$ $!" >"$HOME/ready.tmp"
mv "$HOME/ready.tmp" "$HOME/ready"
wait`)
	before := s.untouched(t)
	onto := s.rev(t, "main")
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, landBinary, "fonts")
	cmd.Dir = s.main
	cmd.Env = s.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Start(), "expected the binary to start")
	pids := startedProcesses(t, filepath.Join(s.root, "home", "ready"))

	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM), "expected the binary to be signalled")
	err := cmd.Wait()

	exit, ok := errors.AsType[*exec.ExitError](err)
	require.True(t, ok, "expected a status other than 0, got %v", err)
	require.Equal(t, 4, exit.ExitCode(), "expected exit status 4, got %v, stderr %q", err, stderr.String())
	require.Regexp(t, `(\A|\n)stopped\n\z`, stderr.String(), "expected the reason last on stderr")
	require.Equal(t, []string{"stopped"}, regexp.MustCompile(`\bstopped\b`).FindAllString(stderr.String(), -1), "expected stopped said once, got %q", stderr.String())
	require.Empty(t, stdout.String(), "expected nothing on stdout")
	requireGone(t, pids)
	require.Equal(t, onto, s.rev(t, "main"), "expected main where it was")
	require.Equal(t, before, s.untouched(t), "expected fonts, the worktrees and the branches as they were")
	require.NoDirExists(t, filepath.Join(s.work(), "tree"), "expected the command's worktree removed")
}

// requireGone looks once, at once: the command exits only when they are gone.
func requireGone(t *testing.T, pids []int) {
	t.Helper()
	for _, pid := range pids {
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected process %d of script/test to have ended", pid)
	}
}

// startedProcesses waits for the file ready and returns the process ids in it,
// which are killed after the test if they still run.
func startedProcesses(t *testing.T, ready string) []int {
	t.Helper()
	require.Eventually(t, func() bool { _, err := os.Stat(ready); return err == nil }, 30*time.Second, 10*time.Millisecond, "expected script/test to say it is ready")
	var pids []int
	for field := range strings.FieldsSeq(readFile(t, ready)) {
		pid, err := strconv.Atoi(field)
		require.NoError(t, err, "expected a process id in %s", ready)
		pids = append(pids, pid)
		t.Cleanup(func() {
			if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				t.Errorf("expected process %d to be killed: %v", pid, err)
			}
		})
	}
	return pids
}
