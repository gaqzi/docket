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
// test/script/browser-summary.test.ts's; here one row under 45 s, with
// dk-5lb.116's two runs as the rows over it, shows that script/test prints its
// over-budget line, and names the browser test as failed only over 45 s.
// dk-5lb.116 budgets those two: one on a busy machine, which only warns, and
// one whose load rises while the browser tests run, which fails; its other cases
// are test/script's node tests. The load comes from a stub node, and every other
// run's machine is quiet. The
// budget of dk-zx7 is every acceptance scenario, as script/test is all glue: one
// table of runs with a target (the five targets and a failing check), one of
// refused arguments, and a target run from outside the dev shell. Its run with
// no target is the passing summary above. The budget of dk-w38 is
// test/script/go-summary.test.ts's; here one row over 30 s shows that script/test
// times the go test step, prints the over-budget line made from its output and,
// for dk-109, the load it read as the step started, and names go test as failed;
// one test covers a summary that prints nothing. The time comes from a stub date,
// and every other run's go test takes 1.0 s. The
// file also proves that its own write helper waits for writers (dk-5lb.42),
// which is not about script/test. dk-06b has no black-box budget of its own: its
// two cases, a node_modules holding only a test cache and an elm that is not
// executable, are rows beside the fresh worktree. dk-8lg's budget is the go
// guards' pass, part of the happy path, their failure, a row of the failing
// summaries, and one table of two overlapping runs, as only real runs show that
// they do not fail each other. dk-okyz has no black-box budget of its own: one
// table shows that script/fmt sees the CI script/test was started with, and a
// row of the failing summaries that any non-zero exit of it fails the format.
// The elm-review test check of dk-raw9.8 is part of every passing and failing
// run above and has no black-box test of its own. dk-zizu's budget is every
// acceptance scenario, in the tests above: the guards target is a row of the
// table of targets, the run with no target and the refused arguments changed in
// place, and a full run beside a guards run, the only one of bs-guards-go ci, is
// a row of the overlapping runs. dk-92wf.10.8 has no black-box test of its own
// elsewhere, so its cases are here: one table of the folders
// SCRIPT_TEST_LOG_DIR names, one of the folders that cannot take a log, whose
// first row is dk-5lb.62's log that cannot be created, and, in
// tests above, that neither bootstrap nor a check sees the variable and that it
// is still there after entering the dev shell. A run without it is every other
// run here.

package script_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

// stubHead appends the stub's name and arguments to $LOG, prints them (and
// $NOTE when set) as the tool's output, which script/test keeps in its log. A
// stub that has SCRIPT_TEST_LOG_DIR in its environment also adds them to
// $LOG.saw-log-dir.
const stubHead = "#!/bin/sh\necho \"$(basename \"$0\") $*\" | sed 's/ *$//' >> \"$LOG\"\n" +
	"echo \"$(basename \"$0\") $*\" | sed 's/ *$//'\n" +
	"[ -z \"$NOTE\" ] || echo \"$NOTE\"\n" +
	"[ -z \"$STUB_STDERR\" ] || echo \"$STUB_STDERR\" >&2\n" +
	"[ -z \"${SCRIPT_TEST_LOG_DIR+set}\" ] || echo \"$(basename \"$0\") $*\" >> \"$LOG.saw-log-dir\"\n"

// stubTail fails the stub, printing a failing test, when $STUB_FAIL (a comma
// separated list of "name" or "name firstarg") names it. It exits with
// $STUB_EXIT, 1 when unset.
const stubTail = "n=$(basename \"$0\")\n" +
	"case \",$STUB_FAIL,\" in *\",$n,\"*|*\",$n $1,\"*) echo '--- FAIL: TestBoard'; exit \"${STUB_EXIT:-1}\";; esac\n"

// stub is a script that logs like stubHead and passes unless $STUB_FAIL says so.
const stub = stubHead + stubTail

// nodeStub stands in for the node tests (node --test) and for the command that
// reads the load, and hands every other call, such as the one that reads the
// browser report, to the real node at $REAL_NODE. It answers the load command
// with a load and 16 cores, and does not log it: $MACHINE_LOAD (0.50, a quiet
// machine, when unset) until $LOG shows that go test ran; from then on
// $MACHINE_LOAD_AFTER_GO_TEST (the same load when unset); and once $LOG shows
// that playwright ran, $MACHINE_LOAD_AFTER (the same load when unset).
const nodeStub = "#!/bin/sh\n" +
	"if [ \"$*\" = script/lib/machine-load.ts ]; then\n" +
	"l=${MACHINE_LOAD:-0.50}\n" +
	"! grep -qs '^go test' \"$LOG\" || l=${MACHINE_LOAD_AFTER_GO_TEST:-$l}\n" +
	"! grep -qs '^playwright' \"$LOG\" || l=${MACHINE_LOAD_AFTER:-$l}\n" +
	"echo \"$l 16\"\n" +
	"exit\n" +
	"fi\n" +
	"[ \"$1\" = --test ] || exec \"$REAL_NODE\" \"$@\"\n" +
	stubHead +
	stubTail

// playwrightStub is stub that first writes $PW_REPORT to the file
// $PLAYWRIGHT_JSON_OUTPUT_FILE names, as the json reporter does: a passing
// report when $PW_REPORT is unset, none at all when it is "none".
const playwrightStub = stubHead +
	"r=$PW_REPORT\n" +
	"[ -n \"$r\" ] || r='{\"stats\":{\"expected\":1,\"unexpected\":0,\"flaky\":0,\"skipped\":0,\"duration\":1000}}'\n" +
	"[ \"$PW_REPORT\" = none ] || printf '%s' \"$r\" > \"$PLAYWRIGHT_JSON_OUTPUT_FILE\"\n" +
	stubTail

// goStub stands in for go; its test command also prints $GO_OUTPUT, as go test
// prints its package lines. It prints them before stubHead's lines, as go test
// can print a package line first, so that a summary made from a log read from
// too late a byte loses a package. stubHead's own "#!" line is then a comment.
const goStub = "#!/bin/sh\n" +
	"[ \"$1\" != test ] || [ -z \"$GO_OUTPUT\" ] || printf '%s\\n' \"$GO_OUTPUT\"\n" +
	stubHead +
	stubTail

// dateStub answers date +%s%N, the clock script/test times go test with: one
// time until $LOG shows that go test ran, and from then on a time $GO_TEST_MS
// (1000 when unset) later. Every other call goes to the real date at
// $REAL_DATE.
const dateStub = "#!/bin/sh\n" +
	"[ \"$*\" = +%s%N ] || exec \"$REAL_DATE\" \"$@\"\n" +
	"ms=0\n" +
	"! grep -qs '^go test' \"$LOG\" || ms=${GO_TEST_MS:-1000}\n" +
	"echo $((1700000000000000000 + ms * 1000000))\n"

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
	"fmt --all",
	"elm make src/Main.elm --optimize --output=app.js",
	"go vet ./...",
	"go test ./...",
	"elm-test --compiler ../node_modules/.bin/elm",
	"elm-test --compiler ../../node_modules/.bin/elm",
	"claude plugin test mod",
	"node --test e2e/helpers/*.test.ts test/script/*.test.ts",
	"playwright test --reporter=list,json",
	"go tool bs-guards-go check ./...",
}

// cleanEnv is os.Environ() without any GIT_* variable, which a git rebase exec
// exports and which would point the temporary repos at the real one, and without
// SCRIPT_TEST_LOG_DIR, which would move the logs of the copies.
func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") && !strings.HasPrefix(kv, "SCRIPT_TEST_LOG_DIR=") {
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
	require.NoError(t, err, "expected git %v to succeed; output:\n%s", args, out)
	return string(out)
}

// writeFile writes an executable file and returns once it can be executed.
// msgAndArgs says what was expected, in place of the default message.
func writeFile(t *testing.T, path, content string, msgAndArgs ...any) {
	t.Helper()
	if len(msgAndArgs) == 0 {
		msgAndArgs = []any{"expected to write %s", path}
	}
	require.NoError(t, writeFileHolding(t, path, content, nil), msgAndArgs...)
}

// writeFileHolding is writeFile that calls holding with the file still open
// for writing, so a test can leave a writer behind that the write must wait
// for.
func writeFileHolding(t *testing.T, path, content string, holding func(*os.File)) error {
	t.Helper()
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
	testsetup.WaitForNoWriters(t, path)
	return nil
}

func realFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	require.NoError(t, err, "expected to read %s", rel)
	return string(b)
}

// installTools writes stub node_modules binaries under root/node_modules.
func installTools(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"elm", "elm-test"} {
		writeFile(t, filepath.Join(root, "node_modules", ".bin", name), stub)
	}
	writeFile(t, filepath.Join(root, "node_modules", ".bin", "playwright"), playwrightStub)
}

// newRepo makes a git repo holding the real script/test and its script/lib
// files, the real .gitignore, a stub for script/fmt and stub go,
// claude, node and date on PATH. bootstrap is the body of the stub script/bootstrap. It returns the repo
// and the log.
func newRepo(t *testing.T, bootstrap string) (root, log string, env []string) {
	t.Helper()
	root = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls.log")
	bin := t.TempDir()

	git(t, "-C", root, "init", "-q")
	writeFile(t, filepath.Join(root, "script", "test"), realFile(t, "../../script/test"))
	writeFile(t, filepath.Join(root, "script", "lib", "dev-shell.sh"), realFile(t, "../../script/lib/dev-shell.sh"))
	writeFile(t, filepath.Join(root, "script", "lib", "browser-summary.ts"), realFile(t, "../../script/lib/browser-summary.ts"))
	writeFile(t, filepath.Join(root, "script", "lib", "busy.ts"), realFile(t, "../../script/lib/busy.ts"))
	writeFile(t, filepath.Join(root, "script", "lib", "go-summary.ts"), realFile(t, "../../script/lib/go-summary.ts"))
	writeFile(t, filepath.Join(root, "script", "lib", "seconds.ts"), realFile(t, "../../script/lib/seconds.ts"))
	writeFile(t, filepath.Join(root, ".gitignore"), realFile(t, "../../.gitignore"))
	writeFile(t, filepath.Join(root, "script", "fmt"), stub)
	writeFile(t, filepath.Join(root, "script", "bootstrap"), bootstrap)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "web", "review"), 0o755), "setup: create web/review/")
	writeFile(t, filepath.Join(bin, "go"), goStub)
	writeFile(t, filepath.Join(bin, "date"), dateStub)
	writeFile(t, filepath.Join(bin, "claude"), stub)
	writeFile(t, filepath.Join(bin, "node"), nodeStub)
	realNode, err := exec.LookPath("node")
	require.NoError(t, err, "setup: find node")
	realDate, err := exec.LookPath("date")
	require.NoError(t, err, "setup: find date")

	env = append(cleanEnv(), "LOG="+log, "REAL_NODE="+realNode, "REAL_DATE="+realDate, "FLAKE_DEV_SHELL=docket", "PATH="+bin+":"+os.Getenv("PATH"))
	return root, log, env
}

func runTest(t *testing.T, root string, env []string) (string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(root, "script", "test"))
	cmd.Dir = t.TempDir()
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(out), exitErr.ExitCode()
	}
	require.NoError(t, err, "expected script/test to run")
	return string(out), 0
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
	require.NoError(t, p.cmd.Start(), "expected to start script/test")
	return p
}

func (p *pendingRun) wait(t *testing.T) result {
	t.Helper()
	err := p.cmd.Wait()
	r := result{stdout: p.stdout.String(), stderr: p.stderr.String()}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		r.code = exitErr.ExitCode()
	} else {
		require.NoError(t, err, "expected script/test to run")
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
	require.NoError(t, err, "expected to read the log %s", path)
	var out []section
	for l := range strings.SplitSeq(string(b), "\n") {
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
	resolved, err := filepath.EvalSymlinks(root)
	require.NoError(t, err, "expected to resolve the repo root %s", root)
	return filepath.Join(resolved, "tmp", "test")
}

func assertLogFile(t *testing.T, root, path string) {
	t.Helper()
	require.Equal(t, logDir(t, root), filepath.Dir(path), "expected the log %q in tmp/test of the repo", path)
	require.True(t, filepath.IsAbs(path), "expected an absolute path for the log, got %q", path)
	require.True(t, strings.HasSuffix(path, ".log"), "expected a log path ending in .log, got %q", path)
}

// summaryAt is the stdout of a run with its log at l: the line naming the log,
// then lines, with LOG in them replaced by l.
func summaryAt(l string, lines []string) []string {
	want := []string{"script/test: full output in " + l}
	for _, line := range lines {
		want = append(want, strings.ReplaceAll(line, "LOG", l))
	}
	return want
}

// requireLog fails the test unless the log at path holds the sections in want;
// a nil want leaves the log unchecked.
func requireLog(t *testing.T, path string, want []section) {
	t.Helper()
	if want != nil {
		require.Equal(t, want, sections(t, path), "expected each check's output under its own == line")
	}
}

// prependPath puts dir first on env's PATH, changing env in place, and returns
// env.
func prependPath(env []string, dir string) []string {
	for i, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH="); ok {
			env[i] = "PATH=" + dir + ":" + p
		}
	}
	return env
}

func calls(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err, "expected to read the call log %s", log)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func nodeModulesStatus(t *testing.T, root string) []string {
	t.Helper()
	out := git(t, "-C", root, "status", "--porcelain", "-uall")
	var lines []string
	for l := range strings.SplitSeq(out, "\n") {
		if strings.Contains(l, "node_modules") {
			lines = append(lines, l)
		}
	}
	return lines
}

// The bootstrap stub empties node_modules before it installs, as npm ci does.
func TestScriptTest_BootstrapsThenRunsTheChecks(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
	}{
		{
			name:  "in a fresh worktree",
			setup: func(*testing.T, string) {},
		},
		{
			name: "when node_modules holds only a test cache",
			setup: func(t *testing.T, root string) {
				t.Helper()
				writeFile(t, filepath.Join(root, "node_modules", ".vitest-cache", "results.json"), "{}\n")
			},
		},
		{
			name: "when the installed elm is not executable",
			setup: func(t *testing.T, root string) {
				t.Helper()
				elm := filepath.Join(root, "node_modules", ".bin", "elm")
				installTools(t, root)
				require.NoError(t, os.Chmod(elm, 0o644), "setup: make %s not executable", elm)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, log, env := newRepo(t, "#!/bin/sh\n"+stub[len("#!/bin/sh\n"):]+
				"env | grep '^GIT_' >> \"$SEEN\"\n"+
				"rm -rf node_modules\n"+
				"mkdir -p node_modules/.bin\n"+
				"for n in elm elm-test; do cp script/fmt node_modules/.bin/$n; done\n"+
				"cp script/playwright-stub node_modules/.bin/playwright\n")
			writeFile(t, filepath.Join(root, "script", "playwright-stub"), playwrightStub)
			tt.setup(t, root)
			seen := filepath.Join(t.TempDir(), "seen")
			env = append(env, "GIT_DIR="+filepath.Join(root, ".git"), "SEEN="+seen,
				"SCRIPT_TEST_LOG_DIR="+t.TempDir())

			out, code := runTest(t, root, env)

			require.Equal(t, 0, code, "expected script/test to exit 0 after bootstrapping; output:\n%s", out)
			want := append([]string{"bootstrap"}, checksAfterBootstrap...)
			require.Equal(t, want, calls(t, log), "expected bootstrap first, then every check")
			b, err := os.ReadFile(seen)
			require.NoError(t, err, "expected to read what bootstrap saw")
			require.Empty(t, string(b), "expected no GIT_* variable in bootstrap's environment")
			require.NoFileExists(t, log+".saw-log-dir",
				"expected no SCRIPT_TEST_LOG_DIR in the environment of bootstrap or of any check")
		})
	}
}

func TestScriptTest_LeavesAnExistingNodeModulesAlone(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installTools(t, root)

	out, code := runTest(t, root, env)

	require.Equal(t, 0, code, "expected script/test to exit 0; output:\n%s", out)
	require.Equal(t, checksAfterBootstrap, calls(t, log), "expected the checks without bootstrap")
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
	require.Equal(t, want, got.lines(), "expected only the summary on stdout")
	require.Empty(t, got.stderr, "expected nothing on stderr")
	require.Equal(t, 2, got.code, "expected exit 2 when bootstrap fails (1 means a check failed)")
	b, err := os.ReadFile(l)
	require.NoError(t, err, "expected to read the log %s", l)
	require.Contains(t, string(b), "npm exploded: no network", "expected bootstrap's output in the log")
	require.Equal(t, []string{"bootstrap"}, calls(t, log), "expected no check to run after bootstrap failed")
}

func TestScriptTest_SummarisesPassingChecksAndKeepsTheirOutputInTheLog(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	env = append(env, "PW_REPORT="+pwReport(41, 0, 1, 2))

	got := runSeparately(t, root, env)

	l := got.logPath()
	assertLogFile(t, root, l)
	require.Equal(t, passingSummary(l), got.lines(), "expected only the summary on stdout")
	require.Empty(t, got.stderr, "expected nothing on stderr")
	require.Equal(t, 0, got.code, "expected exit 0")
	require.Equal(t, passingLog, sections(t, l), "expected each check's output under its own == line, in run order")
}

// passingSummary is stdout of a run where every check passed and the browser
// test reported 41 passed, 0 failed, 1 flaky, 2 skipped, with its log at l.
func passingSummary(l string) []string {
	return []string{
		"script/test: full output in " + l,
		"format: ok",
		"elm make: ok",
		"go vet: ok",
		"go test: ok (1.0 s)",
		"elm-test: ok",
		"elm-review test: ok",
		"mod tests: ok",
		"node test: ok",
		"browser test: ok (41 passed, 0 failed, 1 flaky, 2 skipped; 12.3 s)",
		"go guards: ok",
		"script/test: all checks passed; full output in " + l,
	}
}

// outsideTheShell makes env that of a caller outside docket's dev shell, with
// a stub nix first on PATH whose develop runs the command in docket's shell:
// it shifts "develop ROOT -c" away and runs the rest with FLAKE_DEV_SHELL=docket.
func outsideTheShell(t *testing.T, env []string) []string {
	t.Helper()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "nix"), "#!/bin/sh\nshift 3\nexec env FLAKE_DEV_SHELL=docket \"$@\"\n")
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
	require.Equal(t, passingSummary(l), got.lines(), "expected only the summary on stdout")
	require.Empty(t, got.stderr, "expected nothing on stderr")
	require.Equal(t, 0, got.code, "expected exit 0")
	require.Equal(t, passingLog, sections(t, l), "expected each check's output under its own == line, in run order")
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
		"go vet: ok",
		"go test: FAILED (1.0 s)",
		"elm-test: ok",
		"elm-review test: ok",
		"mod tests: ok",
		"node test: ok",
		"browser test: ok (41 passed, 0 failed, 1 flaky, 2 skipped; 12.3 s)",
		"go guards: ok",
		"script/test: failed: go test; full output in " + l,
	}
	require.Equal(t, want, got.lines(), "expected only the summary on stdout")
	require.Empty(t, got.stderr, "expected nothing on stderr")
	require.Equal(t, 1, got.code, "expected exit 1 for a failed check, as outside the dev shell")
}

var passingLog = []section{
	{"format", "fmt --all"},
	{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
	{"go vet", "go vet ./..."},
	{"go test", "go test ./..."},
	{"elm-test", "elm-test --compiler ../node_modules/.bin/elm"},
	{"elm-review test", "elm-test --compiler ../../node_modules/.bin/elm"},
	{"mod tests", "claude plugin test mod"},
	{"node test", "node --test e2e/helpers/*.test.ts test/script/*.test.ts"},
	{"browser test", "playwright test --reporter=list,json"},
	{"go guards", "go tool bs-guards-go check ./..."},
}

func TestScriptTest_GivesScriptFmtTheCIItWasStartedWith(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		ci   []string
		want string
	}{
		{name: "none when started without CI", ci: nil, want: "CI=unset\n"},
		{name: "the value when started with CI set", ci: []string{"CI=woodpecker"}, want: "CI=woodpecker\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, _, env := newRepo(t, stub)
			installTools(t, root)
			writeFile(t, filepath.Join(root, "script", "fmt"), "#!/bin/sh\necho \"CI=${CI-unset}\" > \"$SEEN\"\n")
			seen := filepath.Join(t.TempDir(), "seen")
			env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "CI=") })
			env = append(env, append(tt.ci, "SEEN="+seen)...)

			out, code := runTest(t, root, env)

			require.Equal(t, 0, code, "expected script/test to exit 0; output:\n%s", out)
			b, err := os.ReadFile(seen)
			require.NoError(t, err, "expected to read what script/fmt saw")
			require.Equal(t, tt.want, string(b), "expected script/fmt to see the caller's CI")
		})
	}
}

func TestScriptTest_ReportsEachFailedCheck(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		fail        string
		report      string
		wantLines   []string
		wantLog     []section
		wantCode    int
		stderr      string
		goMs        string
		goOutput    string
		load        string
		loadAfter   string
		loadAfterGo string
		exit        string
	}{
		{
			name:   "a check that also writes to stderr keeps it in the log",
			fail:   "go test",
			report: pwReport(41, 0, 0, 0),
			stderr: "warning: noisy",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: FAILED (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"go guards: ok",
				"script/test: failed: go test; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt --all\nwarning: noisy"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js\nwarning: noisy"},
				{"go vet", "go vet ./...\nwarning: noisy"},
				{"go test", "go test ./...\nwarning: noisy\n--- FAIL: TestBoard"},
				{"elm-test", "elm-test --compiler ../node_modules/.bin/elm\nwarning: noisy"},
				{"elm-review test", "elm-test --compiler ../../node_modules/.bin/elm\nwarning: noisy"},
				{"mod tests", "claude plugin test mod\nwarning: noisy"},
				{"node test", "node --test e2e/helpers/*.test.ts test/script/*.test.ts\nwarning: noisy"},
				{"browser test", "playwright test --reporter=list,json\nwarning: noisy"},
				{"go guards", "go tool bs-guards-go check ./...\nwarning: noisy"},
			},
			wantCode: 1,
		},
		{
			name:   "the formatting exits 2, so it is named and the other checks still run",
			fail:   "fmt",
			exit:   "2",
			report: pwReport(41, 0, 0, 0),
			wantLines: []string{
				"format: FAILED",
				"elm make: ok",
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"go guards: ok",
				"script/test: failed: format; full output in LOG",
			},
			wantCode: 1,
		},
		{
			name:   "the go guards find something in the full run, so they are named and the exit is 1",
			fail:   "go tool",
			report: pwReport(41, 0, 0, 0),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"go guards: FAILED",
				"script/test: failed: go guards; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt --all"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
				{"go vet", "go vet ./..."},
				{"go test", "go test ./..."},
				{"elm-test", "elm-test --compiler ../node_modules/.bin/elm"},
				{"elm-review test", "elm-test --compiler ../../node_modules/.bin/elm"},
				{"mod tests", "claude plugin test mod"},
				{"node test", "node --test e2e/helpers/*.test.ts test/script/*.test.ts"},
				{"browser test", "playwright test --reporter=list,json"},
				{"go guards", "go tool bs-guards-go check ./...\n--- FAIL: TestBoard"},
			},
			wantCode: 1,
		},
		{
			name:   "the browser test passes with a report whose counts are missing",
			report: `{"stats":{}}`,
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (no results)",
				"go guards: ok",
				"script/test: failed: browser test; full output in LOG",
			},
			wantCode: 1,
		},
		{
			name:   "the browser test passes over 45 s on a busy machine, so it only warns",
			report: onePassingTestReport(47200),
			load:   "33.30",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (1 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
				"browser test: over budget (47.2 s > 45 s); slowest: board.spec.ts:99 5.1 s; not failed: load 33.3 > 16, on a 16 core machine",
				"go guards: ok",
				"script/test: all checks passed; full output in LOG",
			},
			wantCode: 0,
		},
		{
			name:      "the load as the browser tests start decides, not the load as they end",
			report:    onePassingTestReport(47200),
			load:      "4.00",
			loadAfter: "33.30",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (1 passed, 0 failed, 0 flaky, 0 skipped; 47.2 s)",
				"browser test: over budget (47.2 s > 45 s); slowest: board.spec.ts:99 5.1 s; load 4.0 < 16, on a 16 core machine",
				"go guards: ok",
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
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (1 passed, 0 failed, 0 flaky, 0 skipped; 30.1 s)",
				"browser test: over budget (30.1 s > 30 s); slowest: board.spec.ts:99 5.1 s",
				"go guards: ok",
				"script/test: all checks passed; full output in LOG",
			},
			wantCode: 0,
		},
		{
			name:   "go test and both runs of elm-test fail, so all three are named and the exit is 1",
			fail:   "go test,elm-test",
			report: pwReport(41, 0, 0, 0),
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: FAILED (1.0 s)",
				"elm-test: FAILED",
				"elm-review test: FAILED",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"go guards: ok",
				"script/test: failed: go test, elm-test, elm-review test; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt --all"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
				{"go vet", "go vet ./..."},
				{"go test", "go test ./...\n--- FAIL: TestBoard"},
				{"elm-test", "elm-test --compiler ../node_modules/.bin/elm\n--- FAIL: TestBoard"},
				{"elm-review test", "elm-test --compiler ../../node_modules/.bin/elm\n--- FAIL: TestBoard"},
				{"mod tests", "claude plugin test mod"},
				{"node test", "node --test e2e/helpers/*.test.ts test/script/*.test.ts"},
				{"browser test", "playwright test --reporter=list,json"},
				{"go guards", "go tool bs-guards-go check ./..."},
			},
			wantCode: 1,
		},
		{
			name:        "go test passes over 30 s on a machine that is quiet as it starts and busy as it ends, so it fails",
			report:      pwReport(41, 0, 0, 0),
			goMs:        "30100",
			loadAfterGo: "33.30",
			goOutput:    "ok  \tdocket/cmd/docket\t9.800s",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go test: FAILED (30.1 s)",
				"go test: over budget (30.1 s > 30 s); slowest: docket/cmd/docket 9.8 s; load 0.5 < 16, on a 16 core machine",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"go guards: ok",
				"script/test: failed: go test; full output in LOG",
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
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: FAILED",
				"browser test: ok (41 passed, 0 failed, 0 flaky, 0 skipped; 12.3 s)",
				"go guards: ok",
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
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (40 passed, 1 failed, 0 flaky, 2 skipped; 12.3 s)",
				"go guards: ok",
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
				"go vet: ok",
				"go test: ok (1.0 s)",
				"elm-test: ok",
				"elm-review test: ok",
				"mod tests: ok",
				"node test: ok",
				"browser test: FAILED (no results)",
				"go guards: ok",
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
			env = append(env, "STUB_FAIL="+c.fail, "PW_REPORT="+c.report, "STUB_STDERR="+c.stderr,
				"GO_TEST_MS="+c.goMs, "GO_OUTPUT="+c.goOutput,
				"MACHINE_LOAD="+c.load, "MACHINE_LOAD_AFTER="+c.loadAfter,
				"MACHINE_LOAD_AFTER_GO_TEST="+c.loadAfterGo, "STUB_EXIT="+c.exit)

			got := runSeparately(t, root, env)

			l := got.logPath()
			assertLogFile(t, root, l)
			require.Equal(t, summaryAt(l, c.wantLines), got.lines(), "expected only the summary on stdout")
			require.Empty(t, got.stderr, "expected nothing on stderr")
			require.Equal(t, c.wantCode, got.code, "expected the exit status")
			requireLog(t, l, c.wantLog)
		})
	}
}

func TestScriptTest_AGoTestSummaryThatPrintsNothingFailsTheCheck(t *testing.T) {
	t.Parallel()
	root, _, env := newRepo(t, stub)
	installTools(t, root)
	writeFile(t, filepath.Join(root, "script", "lib", "go-summary.ts"), "")

	got := runSeparately(t, root, env, "--target=go")

	l := got.logPath()
	want := summaryAt(l, []string{
		"format: ok",
		"elm make: ok",
		"go vet: ok",
		"go guards: ok",
		"go test: FAILED (no results)",
		"script/test: failed: go test; full output in LOG",
	})
	require.Equal(t, want, got.lines(), "expected a go test line saying there are no results")
	require.Equal(t, 1, got.code, "expected exit 1 for a go test step without results")
}

func TestScriptTest_ATargetRunsItsOwnChecksAndNoOthers(t *testing.T) {
	t.Parallel()
	elmCalls := []string{
		"fmt",
		"elm make src/Main.elm --optimize --output=app.js",
		"elm-test --compiler ../node_modules/.bin/elm",
		"elm-test --compiler ../../node_modules/.bin/elm",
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
			name:   "elm compiles, then runs elm-test and elm-review's tests",
			target: "elm",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"elm-test: ok",
				"elm-review test: ok",
				"script/test: elm checks passed; full output in LOG",
			},
			wantCalls: elmCalls,
		},
		{
			name:   "go builds the page, then vets, guards and tests",
			target: "go",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go vet: ok",
				"go guards: ok",
				"go test: ok (1.0 s)",
				"script/test: go checks passed; full output in LOG",
			},
			wantCalls: []string{
				"fmt",
				"elm make src/Main.elm --optimize --output=app.js",
				"go vet ./...",
				"go tool bs-guards-go check ./...",
				"go test ./...",
			},
		},
		{
			name:   "guards builds the page, then runs all the Go guards and no other check",
			target: "guards",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"go guards: ok",
				"script/test: guards checks passed; full output in LOG",
			},
			wantCalls: []string{
				"fmt",
				"elm make src/Main.elm --optimize --output=app.js",
				"go tool bs-guards-go ci ./...",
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
				"node --test e2e/helpers/*.test.ts test/script/*.test.ts",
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
				"elm-test: FAILED",
				"elm-review test: FAILED",
				"script/test: failed: elm-test, elm-review test; full output in LOG",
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
			require.Equal(t, summaryAt(l, c.wantLines), got.lines(), "expected only the target's summary on stdout")
			assertLogFile(t, root, l)
			require.Equal(t, c.wantCalls, calls(t, log), "expected only the target's checks to run")
			require.Empty(t, got.stderr, "expected nothing on stderr")
			require.Equal(t, c.wantCode, got.code, "expected the exit status")
		})
	}
}

// In value and wantFolder, OUT is a folder outside the repo and ROOT the repo's
// root with symlinks resolved. The caller's current folder is neither.
func TestScriptTest_PutsTheLogInTheNamedFolder(t *testing.T) {
	t.Parallel()
	passing := []string{
		"format: ok",
		"elm make: ok",
		"mod tests: ok",
		"node test: ok",
		"script/test: node checks passed; full output in LOG",
	}
	passingSections := []section{
		{"format", "fmt"},
		{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
		{"mod tests", "claude plugin test mod"},
		{"node test", "node --test e2e/helpers/*.test.ts test/script/*.test.ts"},
	}
	cases := []struct {
		name       string
		value      string
		fail       string
		wantFolder string
		wantLines  []string
		wantLog    []section
		wantCode   int
	}{
		{
			name:       "a missing folder is made with its parents and keeps a failed check's output",
			value:      "OUT/x/logs",
			fail:       "node",
			wantFolder: "OUT/x/logs",
			wantLines: []string{
				"format: ok",
				"elm make: ok",
				"mod tests: ok",
				"node test: FAILED",
				"script/test: failed: node test; full output in LOG",
			},
			wantLog: []section{
				{"format", "fmt"},
				{"elm make", "elm make src/Main.elm --optimize --output=app.js"},
				{"mod tests", "claude plugin test mod"},
				{"node test", "node --test e2e/helpers/*.test.ts test/script/*.test.ts\n--- FAIL: TestBoard"},
			},
			wantCode: 1,
		},
		{
			name:       "a path with a space",
			value:      "OUT/kept logs",
			wantFolder: "OUT/kept logs",
			wantLines:  passing,
			wantLog:    passingSections,
		},
		{
			name:       "a relative path is taken from the repo root",
			value:      "kept/logs",
			wantFolder: "ROOT/kept/logs",
			wantLines:  passing,
			wantLog:    passingSections,
		},
		{
			name:       "an empty value leaves the log where a run without it does",
			value:      "",
			wantFolder: "ROOT/tmp/test",
			wantLines:  passing,
			wantLog:    passingSections,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _, env := newRepo(t, stub)
			installTools(t, root)
			resolved, err := filepath.EvalSymlinks(root)
			require.NoError(t, err, "setup: resolve the repo root %s", root)
			places := strings.NewReplacer("OUT", t.TempDir(), "ROOT", resolved)
			env = append(env, "SCRIPT_TEST_LOG_DIR="+places.Replace(c.value), "STUB_FAIL="+c.fail)

			got := runSeparately(t, root, env, "--target=node")

			l := got.logPath()
			require.Equal(t, places.Replace(c.wantFolder), filepath.Dir(l), "expected the log %q in the folder; stderr:\n%s", l, got.stderr)
			require.Equal(t, summaryAt(l, c.wantLines), got.lines(), "expected the first and last line to name the log")
			require.Empty(t, got.stderr, "expected nothing on stderr")
			require.Equal(t, c.wantCode, got.code, "expected the exit status")
			requireLog(t, l, c.wantLog)
			inTmpTest, err := filepath.Glob(filepath.Join(logDir(t, root), "*"))
			require.NoError(t, err, "expected to list tmp/test")
			require.Subset(t, []string{l}, inTmpTest, "expected nothing in tmp/test but a log that belongs there")
		})
	}
}

// The repo has no node_modules, so a script that goes on without a log runs
// bootstrap and shows it in the calls. A stub mktemp stands in for a folder that
// cannot be written, as permissions do not stop root.
func TestScriptTest_StopsWhenItsFolderCannotTakeALog(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(t *testing.T, root string, env []string) (string, []string)
	}{
		{
			name: "tmp is a file, without the variable",
			setup: func(t *testing.T, root string, env []string) (string, []string) {
				t.Helper()
				folder := logDir(t, root)
				writeFile(t, filepath.Join(root, "tmp"), "not a directory\n")
				return folder, env
			},
		},
		{
			name: "a parent of the named folder is a file",
			setup: func(t *testing.T, _ string, env []string) (string, []string) {
				t.Helper()
				file := filepath.Join(t.TempDir(), "file")
				writeFile(t, file, "")
				folder := filepath.Join(file, "logs")
				return folder, append(env, "SCRIPT_TEST_LOG_DIR="+folder)
			},
		},
		{
			name: "no file can be made in the named folder",
			setup: func(t *testing.T, _ string, env []string) (string, []string) {
				t.Helper()
				bin := t.TempDir()
				writeFile(t, filepath.Join(bin, "mktemp"), "#!/bin/sh\necho 'mktemp: Permission denied' >&2\nexit 1\n")
				folder := filepath.Join(t.TempDir(), "logs")
				return folder, append(prependPath(env, bin), "SCRIPT_TEST_LOG_DIR="+folder)
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, log, env := newRepo(t, stub)
			folder, env := c.setup(t, root, env)

			got := runSeparately(t, root, env, "--target=node")

			require.Equal(t, "script/test: cannot create a log file under "+folder+"\n", got.stderr, "expected only the reason on stderr")
			require.Empty(t, got.stdout, "expected nothing on stdout")
			require.Equal(t, 2, got.code, "expected exit 2 without a log")
			require.Equal(t, []string(nil), calls(t, log), "expected neither bootstrap nor a check to run")
		})
	}
}

// The repo has no node_modules and the caller is outside the dev shell with no
// way into it, so a script that bootstraps, enters the shell or creates its log
// before it checks the arguments shows it.
func TestScriptTest_RefusesBadArgumentsBeforeDoingAnything(t *testing.T) {
	t.Parallel()
	const usage = "usage: script/test [--target=elm|go|guards|node|browser]\n"
	cases := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{
			name:       "an unknown target",
			args:       []string{"--target=css"},
			wantStderr: "script/test: unknown target \"css\"; valid targets: elm, go, guards, node, browser\n",
		},
		{
			name:       "two targets in one value",
			args:       []string{"--target=elm,go"},
			wantStderr: "script/test: unknown target \"elm,go\"; valid targets: elm, go, guards, node, browser\n",
		},
		{
			name:       "an empty target",
			args:       []string{"--target="},
			wantStderr: "script/test: unknown target \"\"; valid targets: elm, go, guards, node, browser\n",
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

			require.Equal(t, c.wantStderr, got.stderr, "expected only the refusal on stderr")
			require.Empty(t, got.stdout, "expected nothing on stdout")
			require.Equal(t, 2, got.code, "expected exit 2 for a bad argument")
			require.Equal(t, []string(nil), calls(t, log), "expected neither bootstrap nor a check to run")
			_, err := os.Stat(logDir(t, root))
			require.True(t, os.IsNotExist(err), "expected no log directory to be created, stat: %v", err)
		})
	}
}

func TestScriptTest_ATargetReachesTheDevShell(t *testing.T) {
	t.Parallel()
	root, log, env := newRepo(t, stub)
	installTools(t, root)
	folder := t.TempDir()
	env = outsideTheShell(t, append(env, "SCRIPT_TEST_LOG_DIR="+folder))

	got := runSeparately(t, root, env, "--target=go")

	l := got.logPath()
	require.Equal(t, folder, filepath.Dir(l), "expected SCRIPT_TEST_LOG_DIR to reach the run inside the dev shell")
	want := []string{
		"script/test: full output in " + l,
		"format: ok",
		"elm make: ok",
		"go vet: ok",
		"go guards: ok",
		"go test: ok (1.0 s)",
		"script/test: go checks passed; full output in " + l,
	}
	require.Equal(t, want, got.lines(), "expected only the target's summary on stdout")
	require.Equal(t, []string{
		"fmt",
		"elm make src/Main.elm --optimize --output=app.js",
		"go vet ./...",
		"go tool bs-guards-go check ./...",
		"go test ./...",
	}, calls(t, log), "expected only the target's checks to run")
	require.Empty(t, got.stderr, "expected nothing on stderr")
	require.Equal(t, 0, got.code, "expected exit 0")
}

// exclusiveGoStub is goStub whose tool command, like golangci-lint, refuses to
// run while another one holds its temp folder, $TMPDIR or /tmp: it takes the
// directory $LOCK there, and adds the folder to the file $TEMP_FOLDERS. With
// $HELD set it creates that file once it holds the folder, and keeps holding
// until the file $RELEASE exists, failing after 60 s without it. goStub's own
// "#!" line is then a comment.
const exclusiveGoStub = "#!/bin/sh\n" +
	"if [ \"$1\" = tool ]; then\n" +
	"  tmp=${TMPDIR:-/tmp}\n" +
	"  echo \"$tmp\" >> \"$TEMP_FOLDERS\"\n" +
	"  mkdir \"$tmp/$LOCK\" || { echo 'Error: parallel golangci-lint is running'; exit 2; }\n" +
	"  n=0\n" +
	"  while [ -n \"$HELD\" ] && [ ! -e \"$RELEASE\" ]; do\n" +
	"    : > \"$HELD\"\n" +
	"    n=$((n + 1))\n" +
	"    [ $n -le 600 ] || { rmdir \"$tmp/$LOCK\"; echo 'never released'; exit 1; }\n" +
	"    sleep 0.1\n" +
	"  done\n" +
	"  rmdir \"$tmp/$LOCK\"\n" +
	"fi\n" +
	goStub

// sharingATMPDIR gives env one TMPDIR, which every run with env inherits.
func sharingATMPDIR(t *testing.T, env []string) []string {
	t.Helper()
	return append(env, "TMPDIR="+t.TempDir())
}

// withoutTMPDIR is env with no TMPDIR, as in some agent sessions.
func withoutTMPDIR(t *testing.T, env []string) []string {
	t.Helper()
	return slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "TMPDIR=") })
}

// requireNoneLeft fails the test if a folder named in the file at list still
// exists.
func requireNoneLeft(t *testing.T, list string) {
	t.Helper()
	for dir := range strings.SplitSeq(strings.TrimSpace(realFile(t, list)), "\n") {
		require.NoDirExists(t, dir, "expected the temp folder of a run to be removed after it")
	}
}

// requireAllOutside fails the test if a folder named in the file at list is
// inside the repo at root: the guards of bs-guards-go read every file under
// the repo, so their own scripts too when the temp folder is there.
func requireAllOutside(t *testing.T, root, list string) {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(root)
	require.NoError(t, err, "expected to resolve the repo root %s", root)
	for dir := range strings.SplitSeq(strings.TrimSpace(realFile(t, list)), "\n") {
		require.True(t, filepath.IsAbs(dir), "expected the temp folder of a run to be an absolute path, got %q", dir)
		require.NotContains(t, dir+"/", resolved+"/", "expected the temp folder of a run to be outside the repo")
	}
}

// The first run is held inside its go guards check while the second runs from
// start to end, so the two checks overlap however fast the machine is. A run
// that waits for the other one cannot end, and fails the first one's check.
func TestScriptTest_OverlappingRunsBothPassTheGoGuards(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		tmpdir     func(t *testing.T, env []string) []string
		firstArgs  []string
		secondArgs []string
		wantFirst  func(l string) []string
		wantSecond func(l string) []string
	}{
		{
			name:       "two go runs with one TMPDIR between them",
			tmpdir:     sharingATMPDIR,
			firstArgs:  []string{"--target=go"},
			secondArgs: []string{"--target=go"},
			wantFirst:  passingGoSummary,
			wantSecond: passingGoSummary,
		},
		{
			name:       "two go runs with TMPDIR unset",
			tmpdir:     withoutTMPDIR,
			firstArgs:  []string{"--target=go"},
			secondArgs: []string{"--target=go"},
			wantFirst:  passingGoSummary,
			wantSecond: passingGoSummary,
		},
		{
			name:       "a full run and a guards run with one TMPDIR between them",
			tmpdir:     sharingATMPDIR,
			firstArgs:  nil,
			secondArgs: []string{"--target=guards"},
			wantFirst:  passingSummary,
			wantSecond: passingGuardsSummary,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, log, env := newRepo(t, stub)
			installTools(t, root)
			bin, state := t.TempDir(), t.TempDir()
			writeFile(t, filepath.Join(bin, "go"), exclusiveGoStub)
			held, release := filepath.Join(state, "held"), filepath.Join(state, "release")
			folders := filepath.Join(state, "temp-folders")
			// The lock's name is this test's own, as /tmp is everyone's.
			lock := "docket-guards-" + filepath.Base(filepath.Dir(root))
			env = c.tmpdir(t, prependPath(append(env, "LOCK="+lock, "TEMP_FOLDERS="+folders, "PW_REPORT="+pwReport(41, 0, 1, 2)), bin))
			// Each run has its own call log, which the stub date reads.
			firstEnv := append(slices.Clone(env), "LOG="+log+".first", "HELD="+held, "RELEASE="+release)

			first := startRun(t, root, firstEnv, c.firstArgs...)
			t.Cleanup(func() { writeFile(t, release, "") })
			require.Eventually(t, func() bool { _, err := os.Stat(held); return err == nil },
				30*time.Second, 10*time.Millisecond, "expected the first run to reach its go guards check")
			second := runSeparately(t, root, env, c.secondArgs...)
			writeFile(t, release, "")
			firstResult := first.wait(t)

			require.Equal(t, c.wantSecond(second.logPath()), second.lines(), "expected the run started during the other's go guards to pass")
			require.Equal(t, c.wantFirst(firstResult.logPath()), firstResult.lines(), "expected the run that was overlapped to pass")
			requireNoneLeft(t, folders)
			requireAllOutside(t, root, folders)
		})
	}
}

// passingGoSummary is stdout of a passing --target=go run with its log at l.
func passingGoSummary(l string) []string {
	return summaryAt(l, []string{
		"format: ok",
		"elm make: ok",
		"go vet: ok",
		"go guards: ok",
		"go test: ok (1.0 s)",
		"script/test: go checks passed; full output in LOG",
	})
}

// passingGuardsSummary is stdout of a passing --target=guards run with its log
// at l.
func passingGuardsSummary(l string) []string {
	return summaryAt(l, []string{
		"format: ok",
		"elm make: ok",
		"go guards: ok",
		"script/test: guards checks passed; full output in LOG",
	})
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
	require.NoError(t, err, "setup: find mktemp")
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "mktemp"), exclusiveMktemp)
	writeFile(t, filepath.Join(bin, "date"), "#!/bin/sh\necho 20260101T000000Z\n")
	env = prependPath(append(env, "REAL_MKTEMP="+realMktemp), bin)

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
	require.NotEqual(t, a.logPath(), b.logPath(), "expected two runs to write two logs")
	entries, err := os.ReadDir(logDir(t, root))
	require.NoError(t, err, "expected to list tmp/test")
	require.Len(t, entries, 2, "expected exactly the two logs to be left in tmp/test")
	for _, c := range []struct{ path, note, other string }{
		{a.logPath(), "first run", "second run"},
		{b.logPath(), "second run", "first run"},
	} {
		got, err := os.ReadFile(c.path)
		require.NoError(t, err, "expected to read the log %s", c.path)
		require.Contains(t, string(got), c.note, "expected %s to hold the %s output", c.path, c.note)
		require.NotContains(t, string(got), c.other, "expected %s to hold only the %s output", c.path, c.note)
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
	require.NoError(t, err, "setup: find mktemp")
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "mktemp"), logOnlyMktemp)
	env = prependPath(append(env, "REAL_MKTEMP="+realMktemp, "TMPDIR=/nonexistent-dk62"), bin)

	got := runSeparately(t, root, env)

	last := got.lines()[len(got.lines())-1]
	require.NotEqual(t, got.lines()[0], last, "expected a last stdout line after the one naming the log; stdout:\n%s", got.stdout)
	require.True(t, strings.HasPrefix(last, "script/test: "), "expected the last stdout line to be from script/test; stdout:\n%s", got.stdout)
	require.Contains(t, last, "tmp/test", "expected the last stdout line to name the path under tmp/test it could not create; stdout:\n%s", got.stdout)
	require.Empty(t, got.stderr, "expected no unprefixed mktemp message on stderr")
	require.Equal(t, 2, got.code, "expected exit 2 for a failure of script/test itself")
}

func TestGitignore_IgnoresANodeModulesSymlink(t *testing.T) {
	t.Parallel()
	root, _, _ := newRepo(t, stub)
	target := t.TempDir()
	writeFile(t, filepath.Join(target, "pkg", "index.js"), "x\n")
	require.NoError(t, os.Symlink(target, filepath.Join(root, "node_modules")), "setup: link node_modules")

	got := nodeModulesStatus(t, root)

	require.Equal(t, []string(nil), got, "expected git status to show nothing for a node_modules symlink")
}

func TestGitignore_IgnoresANodeModulesDirectory(t *testing.T) {
	t.Parallel()
	root, _, _ := newRepo(t, stub)
	writeFile(t, filepath.Join(root, "node_modules", "pkg", "index.js"), "x\n")

	got := nodeModulesStatus(t, root)

	require.Equal(t, []string(nil), got, "expected git status to show nothing for a node_modules directory")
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

// installGitInitGo puts gitInitStub first on env's PATH as go, ahead of the
// stub go.
func installGitInitGo(t *testing.T, env []string) {
	t.Helper()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "go"), gitInitStub)
	prependPath(env, bin)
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
		{"all the variables a rebase sets", func(_ *testing.T, root string) []string { return rebaseEnv(root) }},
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

			require.Equal(t, 0, code, "expected script/test to exit 0 with GIT_* set; output:\n%s", out)
			require.Equal(t, "false", coreBare(t, root), "expected the real repo's core.bare to stay false")
			_, err := os.Stat(filepath.Join(other, ".git"))
			require.NoError(t, err, "expected git init to have run in INIT_DIR")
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

	require.Equal(t, checksAfterBootstrap, calls(t, log), "expected every check to have run")
	b, err := os.ReadFile(seen)
	require.NoError(t, err, "expected to read what the checks saw")
	require.Empty(t, string(b), "expected no GIT_* variable in any check's environment")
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
	writeFile(t, filepath.Join(root, "two"), "2\n")
	git(t, append(ident, "add", "-A")...)
	git(t, append(ident, "commit", "-q", "-m", "two")...)
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, "-C", root, "worktree", "add", "-q", "-b", "linked", linked)
	installTools(t, linked)
	require.NoError(t, os.MkdirAll(filepath.Join(linked, "web", "review"), 0o755), "setup: create web/review/ in the linked worktree")

	cmd := exec.Command("git", "-C", linked, "rebase", "--root", "--exec", "script/test")
	cmd.Env = env
	out, err := cmd.CombinedOutput()

	require.NoError(t, err, "expected the rebase running script/test to succeed; output:\n%s", out)
	want := append(append([]string(nil), checksAfterBootstrap...), checksAfterBootstrap...)
	require.Equal(t, want, calls(t, log), "expected every check to run once per commit; output:\n%s", out)
	require.Equal(t, "false", coreBare(t, root), "expected the main repo's core.bare unchanged after a rebase in a linked worktree")
	_, err = os.Stat(filepath.Join(other, ".git"))
	require.NoError(t, err, "expected git init to have run in INIT_DIR")
}

// heldWrite is what was seen of a write while a writer held its file.
type heldWrite struct {
	exec     error
	returned bool
	close    error
}

// observeHeldWrite execs path while holder has it open for writing and, once
// the time given has passed, records whether the write had returned and closes
// holder.
func observeHeldWrite(path string, holder *os.File, written *atomic.Bool, after time.Duration) heldWrite {
	seen := heldWrite{exec: exec.Command(path).Run()}
	<-time.After(after)
	seen.returned = written.Load()
	seen.close = holder.Close()
	return seen
}

func TestWrite_WaitsForAWriterOpenedWhileItWrites(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tool")
	var written atomic.Bool
	observed := make(chan heldWrite, 1)
	var wg sync.WaitGroup

	err := writeFileHolding(t, path, stub, func(f *os.File) {
		// A dup shares the open file, as a forked child's copy does, so it
		// outlives the writer's own Close.
		fd, err := syscall.Dup(int(f.Fd()))
		require.NoError(t, err, "expected to hold the file open while write has it")
		holder := os.NewFile(uintptr(fd), path)
		wg.Go(func() { observed <- observeHeldWrite(path, holder, &written, 50*time.Millisecond) })
	})
	written.Store(true)

	require.NoError(t, err, "expected write to succeed once the writer closed")
	seen := <-observed
	wg.Wait()
	require.ErrorIs(t, seen.exec, syscall.ETXTBSY, "expected the exec to fail with ETXTBSY while a writer is open")
	require.False(t, seen.returned, "expected write to wait while a writer holds the file")
	require.NoError(t, seen.close, "expected to close the held file")

	cmd := exec.Command(path)
	cmd.Env = append(cleanEnv(), "LOG="+filepath.Join(t.TempDir(), "log"))
	require.NoError(t, cmd.Run(), "expected the written file to run")
}
