// The shared tests with the real land-branches, built from cmd/land-branches, on
// repositories made for each case.

package landbranches_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"docket/internal/landbranches"
)

// binaryDir holds the land-branches built once for the whole run.
var binaryDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "landbranches-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "expected a directory for land-branches:", err)
		os.Exit(1)
	}
	binaryDir = dir
	if out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "land-branches"), "docket/cmd/land-branches").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "expected land-branches to build: %v\n%s", err, out)
		removeBinaryDir()
		os.Exit(1)
	}
	// goleak exits the process itself, so the folder is removed in its cleanup.
	goleak.VerifyTestMain(m, goleak.Cleanup(func(code int) {
		removeBinaryDir()
		os.Exit(code)
	}))
}

func removeBinaryDir() {
	if err := os.RemoveAll(binaryDir); err != nil {
		fmt.Fprintln(os.Stderr, "expected the directory of land-branches to be removed:", err)
	}
}

func TestProgram_with_the_real_command(t *testing.T) {
	t.Parallel()
	testLander(t, newRealPlace)
}

// realPlace is a temporary folder that holds the repositories, and the HOME and
// the cache folder of everything run on them.
type realPlace struct{ root string }

func newRealPlace(t *testing.T) place {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temporary folder's real path")
	p := realPlace{root: root}
	write(t, filepath.Join(root, "home", ".gitconfig"), "[user]\n\tname = Shop\n\temail = shop@example.com\n[commit]\n\tgpgsign = false\n", 0o600)
	return p
}

func (p realPlace) env() []string {
	home := filepath.Join(p.root, "home")
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"XDG_CACHE_HOME=" + filepath.Join(p.root, "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL=" + filepath.Join(home, ".gitconfig"),
		"GIT_CONFIG_NOSYSTEM=1",
		// Above a folder that is in no repository, git finds none further up.
		"GIT_CEILING_DIRECTORIES=" + p.root,
	}
}

func (p realPlace) lander() lander {
	return landbranches.Program{Beside: binaryDir, Grace: grace, Environ: p.env()}
}

// git runs git in dir and returns what it wrote, without the last newline.
func (p realPlace) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = p.env()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "setup: git %v, got:\n%s", args, out)
	return strings.TrimSuffix(string(out), "\n")
}

// repository makes a repository on main whose script/test runs checks.
func (p realPlace) repository(t *testing.T, folder, checks string) string {
	t.Helper()
	repo := filepath.Join(p.root, folder)
	p.git(t, p.root, "init", "-q", "-b", "main", repo)
	write(t, filepath.Join(repo, "script", "test"), "#!/bin/sh\n"+checks+"\n", 0o700)
	p.commit(t, repo, "initial")
	return repo
}

func (p realPlace) commit(t *testing.T, repo, subject string) {
	t.Helper()
	p.git(t, repo, "add", "-A")
	p.git(t, repo, "commit", "-q", "-m", subject)
}

// branch makes a branch off main with one commit that writes name, and leaves
// main checked out.
func (p realPlace) branch(t *testing.T, repo, branch, name, content string) {
	t.Helper()
	p.git(t, repo, "switch", "-q", "-c", branch)
	write(t, filepath.Join(repo, name), content, 0o600)
	p.commit(t, repo, "work")
	p.git(t, repo, "switch", "-q", "main")
}

func (p realPlace) passing(t *testing.T, folder, branch string) string {
	t.Helper()
	repo := p.repository(t, folder, "exit 0")
	p.branch(t, repo, branch, "fonts.txt", "serif\n")
	return repo
}

func (p realPlace) head(t *testing.T, repo string) string {
	t.Helper()
	return p.git(t, repo, "rev-parse", "main")
}

// onto is main as it is, which a branch that did not land has not moved.
func (p realPlace) onto(t *testing.T, repo string) string {
	t.Helper()
	return p.head(t, repo)
}

func (p realPlace) refusing(t *testing.T, how way) (string, string) {
	t.Helper()
	switch how {
	case failsItsChecks:
		repo := p.repository(t, "shop", "[ ! -f fonts.txt ]")
		p.branch(t, repo, "fonts", "fonts.txt", "serif\n")
		return repo, "fonts"
	case conflictsWithMain:
		repo := p.repository(t, "shop", "exit 0")
		p.branch(t, repo, "fonts", "fonts.txt", "serif\n")
		write(t, filepath.Join(repo, "fonts.txt"), "mono\n", 0o600)
		p.commit(t, repo, "mono")
		return repo, "fonts"
	case isNotThere:
		return p.repository(t, "shop", "exit 0"), "fonts"
	case isInNoRepository:
		return t.TempDir(), "fonts"
	}
	require.FailNow(t, "setup: no such way", "%d", how)
	return "", ""
}

func (p realPlace) hanging(t *testing.T) (string, string, func() int) {
	t.Helper()
	pidFile := filepath.Join(p.root, "script-pid")
	repo := p.repository(t, "shop", fmt.Sprintf(`echo $$ >'%[1]s.new'; mv '%[1]s.new' '%[1]s'; exec sleep 30`, pidFile))
	p.branch(t, repo, "fonts", "fonts.txt", "serif\n")
	return repo, "fonts", func() int {
		t.Helper()
		var text []byte
		require.Eventually(t, func() bool {
			var err error
			text, err = os.ReadFile(pidFile)
			return err == nil
		}, 10*time.Second, 10*time.Millisecond, "expected script/test to be started")
		pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
		require.NoError(t, err, "expected the process id of script/test")
		return pid
	}
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700), "setup: the folder of %s", path)
	require.NoError(t, os.WriteFile(path, []byte(content), mode), "setup: write %s", path)
}
