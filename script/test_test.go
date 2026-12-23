// Black-box tests of script/test, run against a temporary copy of the repo
// with stub tools, so the real checks and the real node_modules are never
// touched. The budget is the five acceptance scenarios of dk-5lb.40: the
// happy path, the existing node_modules, the bootstrap failure, and the two
// ignore cases for node_modules; and three of dk-5lb.41: a rebase's GIT_*
// variables cannot reach another repo, no check sees a GIT_* variable, and
// the script runs under git rebase --exec. Its fourth scenario, a plain run
// unchanged, is the happy path above. The summary of dk-5lb.62 adds the
// passing summary, a table of the failing ones, one log per run, and the log
// that cannot be created. The budget of dk-2wu.5 is
// script/lib/browser-summary.test.ts's; here one row on each side of 45 s shows
// that script/test prints its over-budget line, and names the browser test as
// failed only over 45 s. The budget of dk-059.1 is two: a passing lint is part
// of the happy path, and a failing one is a row of the failing summaries. The
// budget of dk-zx7 is every acceptance scenario, as script/test is all glue: one
// table of runs with a target (the four targets and a failing check), one of
// refused arguments, and a target run from outside the dev shell. Its run with
// no target is the passing summary above. The file also proves that its own
// write helper waits for writers (dk-5lb.42), which is not about script/test.

package script_test

import (
	"bytes"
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

// stubHead appends the stub's name and arguments to $LOG, prints them (and
// $NOTE when set) as the tool's output, which script/test keeps in its log.
const stubHead = "#!/bin/sh\necho \"$(basename \"$0\") $*\" | sed 's/ *$//' >> \"$LOG\"\n" +
	"echo \"$(basename \"$0\") $*\" | sed 's/ *$//'\n" +
	"[ -z \"$NOTE\" ] || echo \"$NOTE\"\n" +
	"[ -z \"$STUB_STDERR\" ] || echo \"$STUB_STDERR\" >&2\n"

// stubTail fails the stub, printing a failing test, when $STUB_FAIL (a comma
// separated list of "name" or "name firstarg") names it.
const stubTail = "n=$(basename \"$0\")\n" +
	"case \",$STUB_FAIL,\" in *\",$n,\"*|*\",$n $1,\"*) echo '--- FAIL: TestBoard'; exit 1;; esac\n"

// stub is a script that logs like stubHead and passes unless $STUB_FAIL says so.
const stub = stubHead + stubTail

// nodeStub stands in for the node tests (node --test) and hands every other
// call, such as the one that reads the browser report, to the real node at
// $REAL_NODE.
const nodeStub = "#!/bin/sh\n[ \"$1\" = --test ] || exec \"$REAL_NODE\" \"$@\"\n" + stubHead + stubTail

// playwrightStub is stub that first writes $PW_REPORT to the file
// $PLAYWRIGHT_JSON_OUTPUT_FILE names, as the json reporter does: a passing
// report when $PW_REPORT is unset, none at all when it is "none".
const playwrightStub = stubHead +
	"r=$PW_REPORT\n" +
	"[ -n \"$r\" ] || r='{\"stats\":{\"expected\":1,\"unexpected\":0,\"flaky\":0,\"skipped\":0,\"duration\":1000}}'\n" +
	"[ \"$PW_REPORT\" = none ] || printf '%s' \"$r\" > \"$PLAYWRIGHT_JSON_OUTPUT_FILE\"\n" +
	stubTail

// pwReport is a report of a run that took 12.3 s.
func pwReport(passed, failed, flaky, skipped int) string {
	return fmt.Sprintf(`{"stats":{"expected":%d,"unexpected":%d,"flaky":%d,"skipped":%d,"duration":12345.6}}`, passed, failed, flaky, skipped)
}

// onePassingTestReport is a report of a passing run of one test that took
// durationMs.
func onePassingTestReport(durationMs int) string {
	return fmt.Sprintf(`{"suites":[{"title":"board.spec.ts","file":"board.spec.ts","specs":[`+
		`{"title":"a card","file":"board.spec.ts","line":99,"tests":[{"results":[{"duration":5116}]}]}]}],`+
		`"stats":{"expected":1,"unexpected":0,"flaky":0,"skipped":0,"duration":%d}}`, durationMs)
}

var checksAfterBootstrap = []string{
	"fmt",
	"elm make src/Main.elm --optimize --output=app.js",
	"lint",
	"go vet ./...",
	"go test ./...",
	"elm-test --compiler ../node_modules/.bin/elm",
	"claude plugin test mod",
	"node --test e2e/*.test.ts script/lib/*.test.ts",
	"playwright test --reporter=list,json",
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
	for _, name := range []string{"elm", "elm-test"} {
		write(t, filepath.Join(root, "node_modules", ".bin", name), stub)
	}
	write(t, filepath.Join(root, "node_modules", ".bin", "playwright"), playwrightStub)
}

// newRepo makes a git repo holding the real script/test and its script/lib
// files, the real .gitignore, stubs for script/fmt and script/lint and stub go,
// claude and node on PATH. bootstrap is the body of the stub script/bootstrap. It returns the repo
// and the log.
func newRepo(t *testing.T, bootstrap string) (root, log string, env []string) {
	t.Helper()
	root = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls.log")
	bin := t.TempDir()

	git(t, "-C", root, "init", "-q")
	write(t, filepath.Join(root, "script", "test"), realFile(t, "test"))
	write(t, filepath.Join(root, "script", "lib", "dev-shell.sh"), realFile(t, "lib/dev-shell.sh"))
	write(t, filepath.Join(root, "script", "lib", "browser-summary.ts"), realFile(t, "lib/browser-summary.ts"))
	write(t, filepath.Join(root, ".gitignore"), realFile(t, "../.gitignore"))
	write(t, filepath.Join(root, "script", "fmt"), stub)
	write(t, filepath.Join(root, "script", "lint"), stub)
	write(t, filepath.Join(root, "script", "bootstrap"), bootstrap)
	must(t, os.MkdirAll(filepath.Join(root, "web"), 0o755))
	write(t, filepath.Join(bin, "go"), stub)
	write(t, filepath.Join(bin, "claude"), stub)
	write(t, filepath.Join(bin, "node"), nodeStub)
	realNode, err := exec.LookPath("node")
	must(t, err)

	env = append(cleanEnv(), "LOG="+log, "REAL_NODE="+realNode, "FLAKE_DEV_SHELL=docket", "PATH="+bin+":"+os.Getenv("PATH"))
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

// result is what a finished run of script/test left.
type result struct {
	stdout, stderr string
	code           int
}

// lines are stdout's lines.
func (r result) lines() []string {
	return strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
}

// logPath is the path the first stdout line names.
func (r result) logPath() string {
	path, _ := strings.CutPrefix(r.lines()[0], "script/test: full output in ")
	return path
}

type pendingRun struct {
	cmd            *exec.Cmd
	stdout, stderr *bytes.Buffer
}

func startRun(t *testing.T, root string, env []string, args ...string) *pendingRun {
	t.Helper()
	p := &pendingRun{cmd: exec.Command(filepath.Join(root, "script", "test"), args...), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
	p.cmd.Dir = t.TempDir()
	p.cmd.Env = env
	p.cmd.Stdout = p.stdout
	p.cmd.Stderr = p.stderr
	must(t, p.cmd.Start())
	return p
}

func (p *pendingRun) wait(t *testing.T) result {
	t.Helper()
	err := p.cmd.Wait()
	r := result{stdout: p.stdout.String(), stderr: p.stderr.String()}
	if exitErr, ok := err.(*exec.ExitError); ok {
		r.code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("expected script/test to run, got %v", err)
	}
	return r
}

func runSeparately(t *testing.T, root string, env []string, args ...string) result {
	t.Helper()
	return startRun(t, root, env, args...).wait(t)
}

// section is one check's part of the log: a "== name" line and the text up to
// the next such line or the end.
type section struct{ name, body string }

func sections(t *testing.T, path string) []section {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	var out []section
	for _, l := range strings.Split(string(b), "\n") {
		if name, ok := strings.CutPrefix(l, "== "); ok {
			out = append(out, section{name: name})
		} else if len(out) > 0 {
			out[len(out)-1].body += l + "\n"
		}
	}
	for i := range out {
		out[i].body = strings.TrimSpace(out[i].body)
	}
	return out
}

// logDir is where script/test must put its logs, with symlinks resolved.
func logDir(t *testing.T, root string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(root)
	must(t, err)
	return filepath.Join(real, "tmp", "test")
}

func assertLogFile(t *testing.T, root, path string) {
	t.Helper()
	equal(t, logDir(t, root), filepath.Dir(path), "expected the log %q in tmp/test of the repo", path)
	if !filepath.IsAbs(path) || !strings.HasSuffix(path, ".log") {
		t.Fatalf("expected an absolute path ending in .log, got %q", path)
	}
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
		"for n in elm elm-test; do cp script/fmt node_modules/.bin/$n; done\n"+
		"cp script/playwright-stub node_modules/.bin/playwright\n")
	write(t, filepath.Join(root, "script", "playwright-stub"), playwrightStub)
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

	got := runSeparately(t, root, env)

	l := got.logPath()
	assertLogFile(t, root, l)
	want := []string{
		"script/test: full output in " + l,
		"script/test: node_modules is missing; running script/bootstrap",
		"script/test: script/bootstrap failed; no checks run; full output in " + l,
	}
	equal(t, want, got.lines(), "expected only the summary on stdout")
	equal(t, "", got.stderr, "expected nothing on stderr")
	equal(t, 2, got.code, "expected exit 2 when bootstrap fails (1 means a check failed)")
	b, err := os.ReadFile(l)
	must(t, err)
	if !strings.Contains(string(b), "npm exploded: no network") {
		t.Fatalf("expected bootstrap's output in the log; log:\n%s", b)
	}
	equal(t, []string{"bootstrap"}, calls(t, log), "expected no check to run after bootstrap failed")
}

func TestScriptTest_SummarisesPassingChecksAndKeepsTheirOutputInTheLog(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	env = append(env, "PW_REPORT="+pwReport(41, 0, 1, 2))

	got := runSeparately(t, root, env)

	l := got.logPath()
	assertLogFile(t, root, l)
	equal(t, passingSummary(l), got.lines(), "expected only the summary on stdout")
	equal(t, "", got.stderr, "expected nothing on stderr")
	equal(t, 0, got.code, "expected exit 0")
	equal(t, passingLog, sections(t, l), "expected each check's output under its own == line, in run order")
}

// passingSummary is stdout of a run where every check passed and the browser
// test reported 41 passed, 0 failed, 1 flaky, 2 skipped, with its log at l.
func passingSummary(l string) []string {
	return []string{
		"script/test: full output in " + l,
		"format: ok",
		"elm make: ok",
		"lint: ok",
		"go vet: ok",
		"go test: ok",
		"elm-test: ok",
		"mod tests: ok",
		"node test: ok",
		"browser test: ok (41 passed, 0 failed, 1 flaky, 2 skipped; 12.3 s)",
		"script/test: all checks passed; full output in " + l,
	}
}

// outsideTheShell makes env that of a caller outside docket's dev shell, with
// a stub nix first on PATH whose develop runs the command in docket's shell:
// it shifts "develop ROOT -c" away and runs the rest with FLAKE_DEV_SHELL=docket.
func outsideTheShell(t *testing.T, env []string) []string {
	t.Helper()
	bin := t.TempDir()
	write(t, filepath.Join(bin, "nix"), "#!/bin/sh\nshift 3\nexec env FLAKE_DEV_SHELL=docket \"$@\"\n")
	var out []string
	for _, kv := range env {
		switch {
		case strings.HasPrefix(kv, "FLAKE_DEV_SHELL="), strings.HasPrefix(kv, "DOCKET_DEV_SHELL_ENTERED="):
		case strings.HasPrefix(kv, "PATH="):
			out = append(out, "PATH="+bin+":"+strings.TrimPrefix(kv, "PATH="))
		default:
			out = append(out, kv)
		}
	}
	return out
}

func TestScriptTest_OutsideTheDevShellEntersItAndEndsWithTheSummary(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	env = outsideTheShell(t, append(env, "PW_REPORT="+pwReport(41, 0, 1, 2)))

	got := runSeparately(t, root, env)

	l := got.logPath()
	assertLogFile(t, root, l)
	equal(t, passingSummary(l), got.lines(), "expected only the summary on stdout")
	equal(t, "", got.stderr, "expected nothing on stderr")
	equal(t, 0, got.code, "expected exit 0")
	equal(t, passingLog, sections(t, l), "expected each check's output under its own == line, in run order")
}

func TestScriptTest_KeepsItsExitStatusAfterEnteringTheDevShell(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	env = outsideTheShell(t, append(env, "PW_REPORT="+pwReport(41, 0, 1, 2), "STUB_FAIL=go test"))

	got := runSeparately(t, root, env)

	l := got.logPath()
	assertLogFile(t, root, l)
	want := []string{
		"script/test: full output in " + l,
		"format: ok",
		"elm make: ok",
		"lint: ok",
		"go vet: ok",
		"go test: FAILED",
		"elm-test: ok",
		"mod tests: ok",
		"node test: ok",
		"browser test: ok (41 passed, 0 failed, 1 flaky, 2 skipped; 12.3 s)",
		"script/test: failed: go test; full output in " + l,
	}
	equal(t, want, got.lines(), "expected only the summary on stdout")
	equal(t, "", got.stderr, "expected nothing on stderr")
	equal(t, 1, got.code, "expected exit 1 for a failed check, as outside the dev shell")
}

var passingLog = []section{
	{"format", "fmt"},
	{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
	{"lint", "lint"},
	{"go vet", "go vet ./..."},
	{"go test", "go test ./..."},
	{"elm-test", "elm-test --compiler ../node_modules/.bin/elm"},
	{"mod tests", "claude plugin test mod"},
	{"node test", "node --test e2e/*.test.ts script/lib/*.test.ts"},
	{"browser test", "playwright test --reporter=list,json"},
}

func TestScriptTest_ReportsEachFailedCheck(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		fail      string
		report    string
		wantLines []string
		wantLog   []section
		wantCode  int
		stderr    string
	}{
		{
			name:   "a check that also writes to stderr keeps it in the log",
			fail:   "go test",
			report: pwReport(41, 0, 0, 0),
			stderr: "warning: noisy",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: FAILED",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"script/test: failed: go test; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt\nwarning: noisy"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js\nwarning: noisy"},
				{"lint", "lint\nwarning: noisy"},
				{"go vet", "go vet ./...\nwarning: noisy"},
				{"go test", "go test ./...\nwarning: noisy\n--- FAIL: TestBoard"},
				{"elm-test", "elm-test --compiler ../node_modules/.bin/elm\nwarning: noisy"},
				{"mod tests", "claude plugin test mod\nwarning: noisy"},
				{"node test", "node --test e2e/*.test.ts script/lib/*.test.ts\nwarning: noisy"},
				{"browser test", "playwright test --reporter=list,json\nwarning: noisy"},
			},
			wantCode: 1,
		},
		{
			name:   "lint finds something, so it alone is named and the other checks still run",
			fail:   "lint",
			report: pwReport(41, 0, 0, 0),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: FAILED",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"script/test: failed: lint; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
				{"lint", "lint\n--- FAIL: TestBoard"},
				{"go vet", "go vet ./..."},
				{"go test", "go test ./..."},
				{"elm-test", "elm-test --compiler ../node_modules/.bin/elm"},
				{"mod tests", "claude plugin test mod"},
				{"node test", "node --test e2e/*.test.ts script/lib/*.test.ts"},
				{"browser test", "playwright test --reporter=list,json"},
			},
			wantCode: 1,
		},
		{
			name:   "the browser test passes with a report whose counts are missing",
			report: `{"stats":{}}`,
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (no results)",
				"script/test: failed: browser test; full output in LOG",
			},
			wantCode: 1,
		},
		{
			name:   "the browser test passes but takes over 45 s",
			report: onePassingTestReport(47200),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (1 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
				"browser test: over budget (47.2 s > 45 s); slowest: board.spec.ts:99 5.1 s",
				"script/test: failed: browser test; full output in LOG",
			},
			wantCode: 1,
		},
		{
			name:   "the browser test passes over 30 s, so it is not named as failed",
			report: onePassingTestReport(30050),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (1 passed, 0 failed, 0 flaky, 0 skipped; 30.1 s)",
				"browser test: over budget (30.1 s > 30 s); slowest: board.spec.ts:99 5.1 s",
				"script/test: all checks passed; full output in LOG",
			},
			wantCode: 0,
		},
		{
			name:   "go test and elm-test fail, so both are named and the exit is 1",
			fail:   "go test,elm-test",
			report: pwReport(41, 0, 0, 0),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: FAILED",
				"elm-test: FAILED",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"script/test: failed: go test, elm-test; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
				{"lint", "lint"},
				{"go vet", "go vet ./..."},
				{"go test", "go test ./...\n--- FAIL: TestBoard"},
				{"elm-test", "elm-test --compiler ../node_modules/.bin/elm\n--- FAIL: TestBoard"},
				{"mod tests", "claude plugin test mod"},
				{"node test", "node --test e2e/*.test.ts script/lib/*.test.ts"},
				{"browser test", "playwright test --reporter=list,json"},
			},
			wantCode: 1,
		},
		{
			name:   "the node test fails",
			fail:   "node",
			report: pwReport(41, 0, 0, 0),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: FAILED",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"script/test: failed: node test; full output in LOG",
			},
			wantCode: 1,
		},
		{
			name:   "the browser test fails with counts",
			fail:   "playwright",
			report: pwReport(40, 1, 0, 2),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (40 passed, 1 failed, 0 flaky, 2 skipped; 12.3 s)",
				"script/test: failed: browser test; full output in LOG",
			},
			wantCode: 1,
		},
		{
			name:   "the browser test fails without a report",
			fail:   "playwright",
			report: "none",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"go vet: ok",
				"go test: ok",
				"elm-test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (no results)",
				"script/test: failed: browser test; full output in LOG",
			},
			wantCode: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _, env := newRepo(t, stub)
			installTools(t, root)
			env = append(env, "STUB_FAIL="+c.fail, "PW_REPORT="+c.report, "STUB_STDERR="+c.stderr)

			got := runSeparately(t, root, env)

			l := got.logPath()
			assertLogFile(t, root, l)
			want := []string{"script/test: full output in " + l}
			for _, line := range c.wantLines {
				want = append(want, strings.ReplaceAll(line, "LOG", l))
			}
			equal(t, want, got.lines(), "expected only the summary on stdout")
			equal(t, "", got.stderr, "expected nothing on stderr")
			equal(t, c.wantCode, got.code, "expected the exit status")
			if c.wantLog != nil {
				equal(t, c.wantLog, sections(t, l), "expected each check's output under its own == line")
			}
		})
	}
}

func TestScriptTest_ATargetRunsItsOwnChecksAndNoOthers(t *testing.T) {
	t.Parallel()
	elmCalls := []string{
		"fmt",
		"elm make src/Main.elm --optimize --output=app.js",
		"lint",
		"elm-test --compiler ../node_modules/.bin/elm",
	}
	cases := []struct {
		name      string
		target    string
		fail      string
		wantLines []string
		wantCalls []string
		wantCode  int
	}{
		{
			name:   "elm compiles, lints and runs elm-test",
			target: "elm",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"elm-test: ok",
				"script/test: elm checks passed; full output in LOG",
			},
			wantCalls: elmCalls,
		},
		{
			name:   "go builds the page, then vets and tests",
			target: "go",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: ok",
				"script/test: go checks passed; full output in LOG",
			},
			wantCalls: []string{
				"fmt",
				"elm make src/Main.elm --optimize --output=app.js",
				"go vet ./...",
				"go test ./...",
			},
		},
		{
			name:   "node builds the page, then runs the mod and node tests",
			target: "node",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"mod tests: ok",
				"node test: ok",
				"script/test: node checks passed; full output in LOG",
			},
			wantCalls: []string{
				"fmt",
				"elm make src/Main.elm --optimize --output=app.js",
				"claude plugin test mod",
				"node --test e2e/*.test.ts script/lib/*.test.ts",
			},
		},
		{
			name:   "browser builds the page, then runs the browser test",
			target: "browser",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"browser test: ok (1 passed, 0 failed, 0 flaky, 0 skipped; 1.0 s)",
				"script/test: browser checks passed; full output in LOG",
			},
			wantCalls: []string{
				"fmt",
				"elm make src/Main.elm --optimize --output=app.js",
				"playwright test --reporter=list,json",
			},
		},
		{
			name:   "a failed check fails the target's run",
			target: "elm",
			fail:   "elm-test",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"lint: ok",
				"elm-test: FAILED",
				"script/test: failed: elm-test; full output in LOG",
			},
			wantCalls: elmCalls,
			wantCode:  1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, log, env := newRepo(t, stub)
			installTools(t, root)
			env = append(env, "STUB_FAIL="+c.fail)

			got := runSeparately(t, root, env, "--target="+c.target)

			l := got.logPath()
			want := []string{"script/test: full output in " + l}
			for _, line := range c.wantLines {
				want = append(want, strings.ReplaceAll(line, "LOG", l))
			}
			equal(t, want, got.lines(), "expected only the target's summary on stdout")
			assertLogFile(t, root, l)
			equal(t, c.wantCalls, calls(t, log), "expected only the target's checks to run")
			equal(t, "", got.stderr, "expected nothing on stderr")
			equal(t, c.wantCode, got.code, "expected the exit status")
		})
	}
}

// The repo has no node_modules and the caller is outside the dev shell with no
// way into it, so a script that bootstraps, enters the shell or creates its log
// before it checks the arguments shows it.
func TestScriptTest_RefusesBadArgumentsBeforeDoingAnything(t *testing.T) {
	t.Parallel()
	const usage = "usage: script/test [--target=elm|go|node|browser]\n"
	cases := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{
			name:       "an unknown target",
			args:       []string{"--target=css"},
			wantStderr: "script/test: unknown target \"css\"; valid targets: elm, go, node, browser\n",
		},
		{
			name:       "two targets in one value",
			args:       []string{"--target=elm,go"},
			wantStderr: "script/test: unknown target \"elm,go\"; valid targets: elm, go, node, browser\n",
		},
		{
			name:       "an empty target",
			args:       []string{"--target="},
			wantStderr: "script/test: unknown target \"\"; valid targets: elm, go, node, browser\n",
		},
		{
			name:       "a target name without the flag",
			args:       []string{"elm"},
			wantStderr: usage,
		},
		{
			name:       "the flag and its value as two arguments",
			args:       []string{"--target", "elm"},
			wantStderr: usage,
		},
		{
			name:       "the flag twice",
			args:       []string{"--target=elm", "--target=go"},
			wantStderr: usage,
		},
		{
			name:       "an empty argument",
			args:       []string{""},
			wantStderr: usage,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, log, env := newRepo(t, stub)
			env = append(env, "FLAKE_DEV_SHELL=", "DOCKET_DEV_SHELL_ENTERED=1")

			got := runSeparately(t, root, env, c.args...)

			equal(t, c.wantStderr, got.stderr, "expected only the refusal on stderr")
			equal(t, "", got.stdout, "expected nothing on stdout")
			equal(t, 2, got.code, "expected exit 2 for a bad argument")
			equal(t, []string(nil), calls(t, log), "expected neither bootstrap nor a check to run")
			_, err := os.Stat(logDir(t, root))
			equal(t, true, os.IsNotExist(err), "expected no log directory to be created, stat: %v", err)
		})
	}
}

func TestScriptTest_ATargetReachesTheDevShell(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installTools(t, root)
	env = outsideTheShell(t, env)

	got := runSeparately(t, root, env, "--target=go")

	l := got.logPath()
	want := []string{
		"script/test: full output in " + l,
		"format: ok",
		"elm make: ok",
		"go vet: ok",
		"go test: ok",
		"script/test: go checks passed; full output in " + l,
	}
	equal(t, want, got.lines(), "expected only the target's summary on stdout")
	equal(t, []string{
		"fmt",
		"elm make src/Main.elm --optimize --output=app.js",
		"go vet ./...",
		"go test ./...",
	}, calls(t, log), "expected only the target's checks to run")
	equal(t, "", got.stderr, "expected nothing on stderr")
	equal(t, 0, got.code, "expected exit 0")
}

func TestScriptTest_KeepsOneLogPerRun(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)

	first := startRun(t, root, append(env, "NOTE=first run"))
	second := startRun(t, root, append(env, "NOTE=second run"))
	a, b := first.wait(t), second.wait(t)

	assertOwnLogs(t, root, a, b)
}

// exclusiveMktemp is a stub mktemp that, for a log template under tmp/test,
// emulates GNU mktemp's exclusive create from the fixed candidates aaaaaa then
// bbbbbb in place of XXXXXX, honouring --suffix=S; any other template goes to
// the real mktemp at $REAL_MKTEMP. A stub date fixes the time part of the name.
const exclusiveMktemp = "#!/bin/sh\n" +
	"suffix=\n" +
	"for a in \"$@\"; do case \"$a\" in --suffix=*) suffix=${a#--suffix=};; *) tmpl=$a;; esac; done\n" +
	"case \"$tmpl\" in */tmp/test/*) ;; *) exec \"$REAL_MKTEMP\" \"$@\";; esac\n" +
	"base=${tmpl%XXXXXX}\n" +
	"for c in aaaaaa bbbbbb; do\n" +
	"  p=$base$c$suffix\n" +
	"  if ( set -C; : > \"$p\" ) 2>/dev/null; then echo \"$p\"; exit 0; fi\n" +
	"done\n" +
	"exit 1\n"

func TestScriptTest_TwoRunsInTheSameSecondKeepTwoLogs(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	realMktemp, err := exec.LookPath("mktemp")
	must(t, err)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "mktemp"), exclusiveMktemp)
	write(t, filepath.Join(bin, "date"), "#!/bin/sh\necho 20260101T000000Z\n")
	env = append(env, "REAL_MKTEMP="+realMktemp)
	for i, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			env[i] = "PATH=" + bin + ":" + p
		}
	}

	a := runSeparately(t, root, append(env, "NOTE=first run"))
	b := runSeparately(t, root, append(env, "NOTE=second run"))

	assertOwnLogs(t, root, a, b)
}

// assertOwnLogs checks that a ran first and b second, that they wrote two
// distinct logs, the only ones in tmp/test, and that each holds only its own
// run's output (the NOTE "first run" or "second run").
func assertOwnLogs(t *testing.T, root string, a, b result) {
	t.Helper()
	assertLogFile(t, root, a.logPath())
	assertLogFile(t, root, b.logPath())
	if a.logPath() == b.logPath() {
		t.Fatalf("expected two runs to write two logs, both wrote %s", a.logPath())
	}
	entries, err := os.ReadDir(logDir(t, root))
	must(t, err)
	equal(t, 2, len(entries), "expected exactly the two logs to be left in tmp/test")
	for _, c := range []struct{ path, note, other string }{
		{a.logPath(), "first run", "second run"},
		{b.logPath(), "second run", "first run"},
	} {
		got, err := os.ReadFile(c.path)
		must(t, err)
		if !strings.Contains(string(got), c.note) || strings.Contains(string(got), c.other) {
			t.Fatalf("expected %s to hold only the %s output; log:\n%s", c.path, c.note, got)
		}
	}
}

func TestScriptTest_ExitsTwoWithoutChecksWhenItCannotCreateItsLog(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installTools(t, root)
	write(t, filepath.Join(root, "tmp"), "not a directory\n")

	got := runSeparately(t, root, env)

	equal(t, 2, got.code, "expected exit 2 when the log cannot be created")
	equal(t, "", got.stdout, "expected nothing on stdout")
	equal(t, []string(nil), calls(t, log), "expected no check to run")
	tried := filepath.Dir(logDir(t, root))
	if !strings.Contains(got.stderr, tried) {
		t.Fatalf("expected stderr to name the path it tried under %s; stderr:\n%s", tried, got.stderr)
	}
}

// logOnlyMktemp is a stub mktemp that creates the log, the one template given
// with --suffix=.log, with the real mktemp at $REAL_MKTEMP and fails any other
// with a message of its own on stderr.
const logOnlyMktemp = "#!/bin/sh\n" +
	"case \"$*\" in *--suffix=.log*) exec \"$REAL_MKTEMP\" \"$@\";; esac\n" +
	"echo 'mktemp: failed to create file via template' >&2\n" +
	"exit 1\n"

func TestScriptTest_NamesTheFileItCannotCreateForThePlaywrightReport(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	realMktemp, err := exec.LookPath("mktemp")
	must(t, err)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "mktemp"), logOnlyMktemp)
	env = append(env, "REAL_MKTEMP="+realMktemp, "TMPDIR=/nonexistent-dk62")
	for i, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			env[i] = "PATH=" + bin + ":" + p
		}
	}

	got := runSeparately(t, root, env)

	last := got.lines()[len(got.lines())-1]
	if last == got.lines()[0] || !strings.HasPrefix(last, "script/test: ") || !strings.Contains(last, "tmp/test") {
		t.Fatalf("expected a last stdout line from script/test naming the path under tmp/test it could not create; stdout:\n%s", got.stdout)
	}
	equal(t, "", got.stderr, "expected no unprefixed mktemp message on stderr")
	equal(t, 2, got.code, "expected exit 2 for a failure of script/test itself")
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
