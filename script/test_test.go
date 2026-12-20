// Black-box tests of script/test, run against a temporary copy of the repo
// with stub tools, so the real checks and the real node_modules are never
// touched. The budget is the five acceptance scenarios of dk-5lb.40: the
// happy path, the existing node_modules, the bootstrap failure, and the two
// ignore cases for node_modules; and three of dk-5lb.41: a rebase's GIT_*
// variables cannot reach another repo, no check sees a GIT_* variable, and
// the script runs under git rebase --exec. Its fourth scenario, a plain run
// unchanged, is the happy path above. The file also proves that its own write
// helper waits for writers (dk-5lb.42), which is not about script/test.

package script_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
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
	must(t, writeFile(path, content))
}

// writeFile writes an executable file and returns once it can be executed.
func writeFile(path, content string) error {
	return writeFileHolding(path, content, nil)
}

// writeFileHolding is writeFile that calls holding with the file still open
// for writing, so a test can leave a writer behind that write must wait for.
func writeFileHolding(path, content string, holding func(*os.File)) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if holding != nil {
		holding(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return waitForNoWriters(path)
}

// waitForNoWriters returns once no process holds path open for writing. A
// parallel test's fork inherits the write descriptor until its own exec, and
// exec of path fails with ETXTBSY while any holder is left. After the writer
// has closed its descriptor no new holder can appear, so the wait only
// shrinks. The probe is a read lease, which the kernel refuses with EAGAIN
// exactly while a writer exists; closing the file releases it, so it blocks
// no one.
func waitForNoWriters(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_SETLEASE, syscall.F_RDLCK)
		if errno == 0 {
			return nil
		}
		if errno != syscall.EAGAIN || time.Now().After(deadline) {
			return fmt.Errorf("waiting for writers of %s to close: %v", path, errno)
		}
		time.Sleep(time.Millisecond)
	}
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
		"env | grep '^GIT_' >> \"$SEEN\"\n"+
		"mkdir -p node_modules/.bin\n"+
		"for n in elm elm-test playwright; do cp script/fmt node_modules/.bin/$n; done\n")
	seen := filepath.Join(t.TempDir(), "seen")
	env = append(env, "GIT_DIR="+filepath.Join(root, ".git"), "SEEN="+seen)

	out, code := runTest(t, root, env)

	equal(t, 0, code, "expected script/test to exit 0 after bootstrapping; output:\n%s", out)
	want := append([]string{"bootstrap"}, checksAfterBootstrap...)
	equal(t, want, calls(t, log), "expected bootstrap first, then every check")
	b, err := os.ReadFile(seen)
	must(t, err)
	equal(t, "", string(b), "expected no GIT_* variable in bootstrap's environment")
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

// gitInitStub is a stub go that logs like stub, runs git init in $INIT_DIR and prints every
// GIT_* variable it sees to $SEEN, as a check that touches git would.
const gitInitStub = stub +
	"env | grep '^GIT_' >> \"$SEEN\"\n" +
	"git -C \"$INIT_DIR\" init -q\n"

// rebaseEnv is the GIT_* environment a git rebase --exec gives its command for
// the repo at root.
func rebaseEnv(root string) []string {
	return []string{
		"GIT_DIR=" + filepath.Join(root, ".git"),
		"GIT_WORK_TREE=" + root,
		"GIT_INDEX_FILE=" + filepath.Join(root, ".git", "index"),
	}
}

// installGitInitGo replaces the stub go on env's PATH with gitInitStub.
func installGitInitGo(t *testing.T, env []string) {
	t.Helper()
	path := env[len(env)-1]
	bin := strings.SplitN(strings.TrimPrefix(path, "PATH="), ":", 2)[0]
	write(t, filepath.Join(bin, "go"), gitInitStub)
}

func coreBare(t *testing.T, root string) string {
	t.Helper()
	return strings.TrimSpace(git(t, "-C", root, "config", "core.bare"))
}

func TestScriptTest_RebaseGitVariablesCannotReachTheRealRepo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		vars func(t *testing.T, root string) []string
	}{
		{"all the variables a rebase sets", func(t *testing.T, root string) []string { return rebaseEnv(root) }},
		{"GIT_DIR alone, as a rebase in a linked worktree sets it", func(t *testing.T, root string) []string {
			t.Helper()
			ident := []string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com"}
			git(t, append(ident, "add", "-A")...)
			git(t, append(ident, "commit", "-q", "-m", "one")...)
			git(t, "-C", root, "worktree", "add", "-q", "-b", "linked", filepath.Join(t.TempDir(), "linked"))
			return []string{"GIT_DIR=" + filepath.Join(root, ".git", "worktrees", "linked")}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _, env := newRepo(t, stub)
			installTools(t, root)
			installGitInitGo(t, env)
			other := t.TempDir()
			seen := filepath.Join(t.TempDir(), "seen")
			env = append(env, c.vars(t, root)...)
			env = append(env, "INIT_DIR="+other, "SEEN="+seen)

			out, code := runTest(t, root, env)

			equal(t, 0, code, "expected script/test to exit 0 with GIT_* set; output:\n%s", out)
			equal(t, "false", coreBare(t, root), "expected the real repo's core.bare to stay false")
			_, err := os.Stat(filepath.Join(other, ".git"))
			must(t, err)
		})
	}
}

func TestScriptTest_NoGitVariableReachesAnyCheck(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installTools(t, root)
	installGitInitGo(t, env)
	other := t.TempDir()
	seen := filepath.Join(t.TempDir(), "seen")
	env = append(env, rebaseEnv(root)...)
	env = append(env, "GIT_FOO=bar", "GIT_Foo_0=1", "INIT_DIR="+other, "SEEN="+seen)

	runTest(t, root, env)

	equal(t, checksAfterBootstrap, calls(t, log), "expected every check to have run")
	b, err := os.ReadFile(seen)
	must(t, err)
	equal(t, "", string(b), "expected no GIT_* variable in any check's environment")
}

func TestScriptTest_RunsUnderGitRebaseExec(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installGitInitGo(t, env)
	other := t.TempDir()
	seen := filepath.Join(t.TempDir(), "seen")
	env = append(env, "INIT_DIR="+other, "SEEN="+seen)
	ident := []string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com"}
	git(t, append(ident, "add", "-A")...)
	git(t, append(ident, "commit", "-q", "-m", "one")...)
	write(t, filepath.Join(root, "two"), "2\n")
	git(t, append(ident, "add", "-A")...)
	git(t, append(ident, "commit", "-q", "-m", "two")...)
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, "-C", root, "worktree", "add", "-q", "-b", "linked", linked)
	installTools(t, linked)
	must(t, os.MkdirAll(filepath.Join(linked, "web"), 0o755))

	cmd := exec.Command("git", "-C", linked, "rebase", "--root", "--exec", "script/test")
	cmd.Env = env
	out, err := cmd.CombinedOutput()

	if err != nil {
		t.Fatalf("%v; output:\n%s", err, out)
	}
	want := append(append([]string(nil), checksAfterBootstrap...), checksAfterBootstrap...)
	equal(t, want, calls(t, log), "expected every check to run once per commit; output:\n%s", out)
	equal(t, "false", coreBare(t, root), "expected the main repo's core.bare unchanged after a rebase in a linked worktree")
	_, err = os.Stat(filepath.Join(other, ".git"))
	must(t, err)
}

func TestWrite_WaitsForAWriterOpenedWhileItWrites(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tool")
	held := make(chan *os.File, 1)
	result := make(chan error, 1)
	go func() {
		result <- writeFileHolding(path, stub, func(f *os.File) {
			// A dup shares the open file, as a forked child's copy does,
			// so it outlives the writer's own Close.
			fd, err := syscall.Dup(int(f.Fd()))
			if err != nil {
				held <- nil
				return
			}
			held <- os.NewFile(uintptr(fd), path)
		})
	}()
	holder := <-held
	if holder == nil {
		t.Fatal("expected to hold the file open while write has it")
	}
	if err := exec.Command(path).Run(); !errors.Is(err, syscall.ETXTBSY) {
		t.Fatalf("expected the exec to fail with ETXTBSY while a writer is open, got %v", err)
	}

	select {
	case err := <-result:
		t.Fatalf("expected write to wait while a writer holds the file, returned %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	must(t, holder.Close())
	select {
	case err := <-result:
		must(t, err)
	case <-time.After(15 * time.Second):
		t.Fatal("expected write to return once the writer closed")
	}

	cmd := exec.Command(path)
	cmd.Env = append(cleanEnv(), "LOG="+filepath.Join(t.TempDir(), "log"))
	must(t, cmd.Run())
}
