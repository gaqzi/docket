// Black-box tests of script/test, run against a temporary copy of the repo
// with stub tools, so the real checks and the real node_modules are never
// touched. The budget is the five acceptance scenarios of dk-5lb.40: the
// happy path, the existing node_modules, the bootstrap failure, and the two
// ignore cases for node_modules.

package script_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// stub is a script that appends its name and arguments to $LOG.
const stub = "#!/bin/sh\necho \"$(basename \"$0\") $*\" | sed 's/ *$//' >> \"$LOG\"\n"

var checksAfterBootstrap = []string{
	"fmt",
	"elm make src/Main.elm --optimize --output=app.js",
	"go vet ./...",
	"go test ./...",
	"elm-test --compiler ../node_modules/.bin/elm",
	"claude plugin test mod",
	"playwright test",
}

// cleanEnv is os.Environ() without any GIT_* variable, which a git rebase exec
// exports and which would point the temporary repos at the real one.
func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return env
}

// git runs git with a clean environment and fails the test on error.
func git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = cleanEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func equal(t *testing.T, want, got any, msg string, args ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf(msg+"\nwant: %v\ngot:  %v", append(args, want, got)...)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o755))
}

func realFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	must(t, err)
	return string(b)
}

// installTools writes stub node_modules binaries under root/node_modules.
func installTools(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"elm", "elm-test", "playwright"} {
		write(t, filepath.Join(root, "node_modules", ".bin", name), stub)
	}
}

// newRepo makes a git repo holding the real script/test, the real
// .gitignore, a stub script/fmt and stub go and claude on PATH. bootstrap
// is the body of the stub script/bootstrap. It returns the repo and the log.
func newRepo(t *testing.T, bootstrap string) (root, log string, env []string) {
	t.Helper()
	root = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls.log")
	bin := t.TempDir()

	git(t, "-C", root, "init", "-q")
	write(t, filepath.Join(root, "script", "test"), realFile(t, "test"))
	write(t, filepath.Join(root, ".gitignore"), realFile(t, "../.gitignore"))
	write(t, filepath.Join(root, "script", "fmt"), stub)
	write(t, filepath.Join(root, "script", "bootstrap"), bootstrap)
	must(t, os.MkdirAll(filepath.Join(root, "web"), 0o755))
	write(t, filepath.Join(bin, "go"), stub)
	write(t, filepath.Join(bin, "claude"), stub)

	env = append(cleanEnv(), "LOG="+log, "PATH="+bin+":"+os.Getenv("PATH"))
	return root, log, env
}

func runTest(t *testing.T, root string, env []string) (string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(root, "script", "test"))
	cmd.Dir = t.TempDir()
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("expected script/test to run, got %v", err)
	}
	return string(out), exitErr.ExitCode()
}

func calls(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	must(t, err)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func nodeModulesStatus(t *testing.T, root string) []string {
	t.Helper()
	out := git(t, "-C", root, "status", "--porcelain", "-uall")
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "node_modules") {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestScriptTest_BootstrapsAFreshWorktreeThenRunsTheChecks(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, "#!/bin/sh\n"+stub[len("#!/bin/sh\n"):]+
		"mkdir -p node_modules/.bin\n"+
		"for n in elm elm-test playwright; do cp script/fmt node_modules/.bin/$n; done\n")

	out, code := runTest(t, root, env)

	equal(t, 0, code, "expected script/test to exit 0 after bootstrapping; output:\n%s", out)
	want := append([]string{"bootstrap"}, checksAfterBootstrap...)
	equal(t, want, calls(t, log), "expected bootstrap first, then every check")
}

func TestScriptTest_LeavesAnExistingNodeModulesAlone(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installTools(t, root)

	out, code := runTest(t, root, env)

	equal(t, 0, code, "expected script/test to exit 0; output:\n%s", out)
	equal(t, checksAfterBootstrap, calls(t, log), "expected the checks without bootstrap")
}

func TestScriptTest_StopsWhenBootstrapFails(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, "#!/bin/sh\necho bootstrap >> \"$LOG\"\necho 'npm exploded: no network' >&2\nexit 1\n")

	out, code := runTest(t, root, env)

	equal(t, 2, code, "expected script/test to exit 2 when bootstrap fails (1 means a check failed); output:\n%s", out)
	if !strings.Contains(out, "npm exploded: no network") {
		t.Fatalf("expected bootstrap's output to be shown; output:\n%s", out)
	}
	equal(t, []string{"bootstrap"}, calls(t, log), "expected no check to run after bootstrap failed")
}

func TestGitignore_IgnoresANodeModulesSymlink(t *testing.T) {
	t.Parallel()
	root, _, _ := newRepo(t, stub)
	target := t.TempDir()
	write(t, filepath.Join(target, "pkg", "index.js"), "x\n")
	must(t, os.Symlink(target, filepath.Join(root, "node_modules")))

	got := nodeModulesStatus(t, root)

	equal(t, []string(nil), got, "expected git status to show nothing for a node_modules symlink")
}

func TestGitignore_IgnoresANodeModulesDirectory(t *testing.T) {
	t.Parallel()
	root, _, _ := newRepo(t, stub)
	write(t, filepath.Join(root, "node_modules", "pkg", "index.js"), "x\n")

	got := nodeModulesStatus(t, root)

	equal(t, []string(nil), got, "expected git status to show nothing for a node_modules directory")
}
