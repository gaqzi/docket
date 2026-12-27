// The black-box cases of the sniff command live here: the tree, the hotspots and
// the pairs of a small repo and the mistyped folder, each by running the built
// binary in a git repo made in a temp dir. The counting, the kinds, the rows, the
// ranking, the cutoffs, the layout, the reading of git's output, the modes, the
// paths, --since and the refusals are unit tests in count_test.go,
// tree_test.go, hot_test.go, pairs_test.go, git_test.go, run_test.go and
// since_test.go, so this file stays small.

package main_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// sniffBinary is the path of the sniff binary, built once for the whole run.
var sniffBinary string

func TestMain(m *testing.M) {
	os.Exit(runWithBinary(m))
}

func runWithBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "sniff-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "expected a directory for the binary:", err)
		return 1
	}
	defer removeBinaryDir(dir)
	sniffBinary = filepath.Join(dir, "sniff")
	if out, err := exec.Command("go", "build", "-o", sniffBinary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "expected the binary to build: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

func removeBinaryDir(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, "expected the binary's directory to be removed:", err)
	}
}

type result struct {
	stdout string
	stderr string
	status int
}

// bareEnv keeps git, the test's and the binary's, away from the user's and the
// machine's config and from any GIT_DIR of a surrounding hook.
func bareEnv(home string) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	}
}

// sniff runs the binary in dir and returns what it wrote.
func sniff(t *testing.T, dir string, args ...string) result {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), sniffBinary, args...)
	cmd.Dir = dir
	cmd.Env = bareEnv(t.TempDir())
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

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	settings := []string{"-c", "user.name=Sniff", "-c", "user.email=sniff@example.com", "-c", "commit.gpgsign=false"}
	cmd := exec.CommandContext(t.Context(), "git", append(settings, args...)...)
	cmd.Dir = dir
	cmd.Env = bareEnv(dir)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "expected git %v to succeed, got:\n%s", args, out)
}

// writeLines writes a file of n lines whose first line differs per revision.
func writeLines(t *testing.T, root, path string, n, revision int) {
	t.Helper()
	full := filepath.Join(root, path)
	err := os.MkdirAll(filepath.Dir(full), 0o700)
	require.NoError(t, err, "expected the folder of %s", path)
	content := fmt.Sprintf("// revision %d\n", revision) + strings.Repeat("//\n", n-1)
	err = os.WriteFile(full, []byte(content), 0o600)
	require.NoError(t, err, "expected %s to be written", path)
}

func commit(t *testing.T, root string) {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "change")
}

// boardAndServer is a repo where six commits changed both board.go and
// server.go, the first adding server_test.go, and two more only board.go.
func boardAndServer(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q")
	writeLines(t, root, "internal/server/server_test.go", 500, 0)
	for revision := range 6 {
		writeLines(t, root, "internal/board/board.go", 300, revision)
		writeLines(t, root, "internal/server/server.go", 200, revision)
		commit(t, root)
	}
	for revision := 6; revision < 8; revision++ {
		writeLines(t, root, "internal/board/board.go", 300, revision)
		commit(t, root)
	}
	return root
}

func TestSniff_shows_how_much_a_folder_holds_and_how_often_it_changed(t *testing.T) {
	t.Parallel()
	root := boardAndServer(t)

	got := sniff(t, root)

	require.Equal(t, 0, got.status, "expected exit status 0, stderr %q", got.stderr)
	require.Regexp(t, `(?m)^ *200 +500 +0 +2 +6 +internal/server +`, got.stdout, "expected the tree row of internal/server")
	require.Regexp(t, `(?m)^HOTSPOTS\ncommits +lines +path\n +8 +300 +internal/board/board\.go$`, got.stdout, "expected board.go first among the hotspots")
	require.Regexp(t, `(?m)^FILE PAIRS\nshared +percent +a +b\n +6 +86% +internal/board/board\.go +internal/server/server\.go$`, got.stdout, "expected board.go and server.go as a file pair")
	require.Regexp(t, `(?m)^FOLDER PAIRS\nshared +percent +a +b\n +6 +86% +internal/board +internal/server$`, got.stdout, "expected board and server as a folder pair")
}

func TestSniff_refuses_a_mistyped_folder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	git(t, root, "init", "-q")
	writeLines(t, root, "internal/server/server.go", 1, 0)
	commit(t, root)

	got := sniff(t, root, "internal/sever")

	require.Equal(t, 1, got.status, "expected exit status 1, stderr %q", got.stderr)
	require.Contains(t, got.stderr, "internal/sever", "expected stderr to name the folder")
	require.Empty(t, got.stdout, "expected nothing on stdout")
}
