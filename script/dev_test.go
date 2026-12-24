// Black-box tests of script/dev, run against a temporary copy of the repo
// with the real script/dev, a stub node_modules/.bin/elm, a stub go and a stub
// docket, so nothing is built and no network is used. Every scenario of
// dk-5lb.29 is here because script/dev is all glue; the two outlines are
// tables. The stub docket stands for "answers GET /api/board": while it runs
// it holds a lock directory (so a second one started before the first exited
// fails and leaves a marker) and a file, "serving", that names its pid, the
// time its build started, its arguments and the log it replayed. The stub go
// stamps each binary with the nanosecond its build started, so "built after
// the save" is a comparison of two numbers.

package script_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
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

const devDocketTemplate = `#!/bin/sh
stamp=@STAMP@
if ! mkdir "$STATE/bound" 2>/dev/null; then echo "$$" > "$STATE/conflict"; exit 1; fi
mkdir -p "$STATE/runs"
{
	echo "pid=$$"
	echo "stamp=$stamp"
	echo "args=$*"
	echo "board=$(tr '\n' ',' < "$STATE/log" 2>/dev/null)"
} > "$STATE/runs/$$"
cp "$STATE/runs/$$" "$STATE/serving.tmp" && mv "$STATE/serving.tmp" "$STATE/serving"
down() {
	[ -n "$sp" ] && kill "$sp" 2>/dev/null
	sleep 0.3
	rm -f "$STATE/serving"
	rmdir "$STATE/bound"
	mkdir -p "$STATE/exited" && touch "$STATE/exited/$$"
	exit 0
}
trap down TERM INT
while :; do sleep 1 & sp=$!; wait $sp; done
`

const devStubGo = `#!/bin/sh
echo "go $*" >> "$STATE/go.log"
pwd -P >> "$STATE/go.pwd"
if [ $# -ne 4 ] || [ "$1" != build ] || [ "$2" != -o ] || [ "$4" != ./cmd/docket ]; then
	echo "stub go: unexpected arguments: $*" >&2
	exit 3
fi
out=$3
stamp=$(date +%s%N)
mkdir "$STATE/inbuild" 2>/dev/null || touch "$STATE/overlap"
trap 'rmdir "$STATE/inbuild" 2>/dev/null' EXIT
if grep -q SYNTAX_ERROR internal/server/server.go; then
	echo "internal/server/server.go:1:1: syntax error: unexpected SYNTAX_ERROR" >&2
	exit 1
fi
while [ -e "$STATE/hold" ]; do touch "$STATE/building"; sleep 0.05; done
sed "s/@STAMP@/$stamp/" "$STATE/docket.tmpl" > "$out" && chmod +x "$out"
`

const devStubElm = `#!/bin/sh
echo "$(date +%s%N) $*" >> "$STATE/elm.log"
if [ "$*" != "make src/Main.elm --optimize --output=app.js" ]; then
	echo "stub elm: unexpected arguments: $*" >&2
	exit 3
fi
if grep -q ELM_ERROR src/Main.elm; then
	echo "-- ERROR in src/Main.elm: ELM_ERROR" >&2
	exit 1
fi
echo "// app $(date +%s%N)" > app.js
`

// devFiles are the files every temporary repo starts with, one per row of
// the two outlines plus the stubs' inputs.
var devFiles = []string{
	"cmd/docket/main.go",
	"internal/server/server.go",
	"internal/server/server_test.go",
	"web/embed.go",
	"web/style.css",
	"web/manifest.webmanifest",
	"web/sw.js",
	"web/icon-192.png",
	"web/src/Main.elm",
	"web/elm.json",
	"web/tests/MainTest.elm",
	"e2e/board.spec.ts",
	"mod/package.json",
	"README.md",
	"go.mod",
	"go.sum",
	"node_modules/x/index.js",
	".claude/worktrees/dk-x/internal/server/a.go",
}

type devRun struct {
	root, state, out string
	cmd              *exec.Cmd
	done             chan struct{}
}

type serving struct {
	pid   int
	stamp int64
	args  string
	board string
}

// devRepo makes the temporary repo with the real script/dev and the stubs,
// and returns it with its environment; node_modules/.bin/elm is left out when
// withElm is false.
func devRepo(t *testing.T, withElm bool) (root, state string, env []string) {
	t.Helper()
	root = t.TempDir()
	state = t.TempDir()
	bin := t.TempDir()

	require.NoError(t, writeFile(filepath.Join(root, "script", "dev"), realFile(t, "dev")), "setup: copy script/dev")
	require.NoError(t, writeFile(filepath.Join(root, "script", "lib", "dev-shell.sh"), realFile(t, "lib/dev-shell.sh")), "setup: copy script/lib/dev-shell.sh")
	for _, f := range devFiles {
		require.NoError(t, writeFile(filepath.Join(root, f), "// "+f+"\n"), "setup: write %s", f)
	}
	if withElm {
		require.NoError(t, writeFile(filepath.Join(root, "node_modules", ".bin", "elm"), devStubElm), "setup: write the stub elm")
	}
	require.NoError(t, writeFile(filepath.Join(bin, "go"), devStubGo), "setup: write the stub go")
	require.NoError(t, writeFile(filepath.Join(state, "docket.tmpl"), devDocketTemplate), "setup: write the stub docket")

	env = append(cleanEnv(), "FLAKE_DEV_SHELL=docket", "STATE="+state, "PATH="+bin+":"+os.Getenv("PATH"))
	return root, state, env
}

// startDev starts script/dev in its own process group with the flags given
// and stops everything it started when the test ends.
func startDev(t *testing.T, root, state string, env []string, flags ...string) *devRun {
	t.Helper()
	return startDevFrom(t, root, root, state, env, flags...)
}

// startDevFrom is startDev run from the directory caller.
func startDevFrom(t *testing.T, caller, root, state string, env []string, flags ...string) *devRun {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "output.log")
	out, err := os.Create(outPath)
	require.NoError(t, err, "setup: create the file for the output of script/dev")

	cmd := exec.Command(filepath.Join(root, "script", "dev"), flags...)
	cmd.Dir = caller
	cmd.Env = env
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, cmd.Start(), "setup: start script/dev")
	d := &devRun{root: root, state: state, out: outPath, cmd: cmd, done: make(chan struct{})}
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(d.done)
		// The test kills script/dev or interrupts it, so an exit status
		// is expected.
		var exitErr *exec.ExitError
		if err := cmd.Wait(); err != nil && !errors.As(err, &exitErr) {
			t.Errorf("expected to wait for script/dev, got %v", err)
		}
	})
	t.Cleanup(func() {
		errs := []error{killProcess(-cmd.Process.Pid)}
		for _, pid := range d.runPids(t) {
			errs = append(errs, killProcess(pid))
		}
		wg.Wait()
		require.NoError(t, errors.Join(errs...), "cleanup: expected script/dev and every docket to be killed or gone")
	})
	// The child has its own handle once started.
	require.NoError(t, out.Close(), "setup: close the parent's handle on the output file")
	return d
}

// killProcess kills pid, or the process group -pid; one that is already gone
// is not an error.
func killProcess(pid int) error {
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("kill %d: %w", pid, err)
	}
	return nil
}

// output, serving, runPids and elmRuns are also called from the conditions of
// require.Eventually and require.Never, which run on another goroutine, so
// they report with t.Errorf.
func (d *devRun) output(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(d.out)
	if err != nil {
		t.Errorf("expected to read the output of script/dev: %v", err)
	}
	return string(b)
}

func parseServing(t *testing.T, path string) (serving, bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return serving{}, false
	}
	if err != nil {
		t.Errorf("expected to read the serving file: %v", err)
		return serving{}, false
	}
	var s serving
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		k, v, _ := strings.Cut(line, "=")
		switch k {
		case "pid":
			if s.pid, err = strconv.Atoi(v); err != nil {
				t.Errorf("expected a pid in the serving file: %v", err)
			}
		case "stamp":
			if s.stamp, err = strconv.ParseInt(v, 10, 64); err != nil {
				t.Errorf("expected a build stamp in the serving file: %v", err)
			}
		case "args":
			s.args = v
		case "board":
			s.board = v
		}
	}
	return s, s.pid != 0
}

// serving is the docket answering now, if any.
func (d *devRun) serving(t *testing.T) (serving, bool) {
	t.Helper()
	return parseServing(t, filepath.Join(d.state, "serving"))
}

// runPids are the pids of every stub docket that ever started.
func (d *devRun) runPids(t *testing.T) []int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(d.state, "runs"))
	// There is no runs directory until a docket has started.
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected to list the docket runs: %v", err)
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			t.Errorf("expected a pid as the name of a docket run: %v", err)
			continue
		}
		pids = append(pids, pid)
	}
	return pids
}

// alive is true for a process that exists and is not a zombie.
func alive(pid int) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	s := string(b)
	return s[strings.LastIndex(s, ")")+2] != 'Z'
}

// tick is how often a condition is polled.
const tick = 50 * time.Millisecond

// servingAfter reports a docket answering whose build started at or after ns.
func (d *devRun) servingAfter(t *testing.T, ns int64) func() bool {
	t.Helper()
	return func() bool {
		s, ok := d.serving(t)
		return ok && s.stamp >= ns && alive(s.pid)
	}
}

// waitUp waits for the first docket and returns it; the first build's output
// is not noise, so tests snapshot the output only after this.
func (d *devRun) waitUp(t *testing.T) serving {
	t.Helper()
	require.Eventually(t, func() bool {
		s, ok := d.serving(t)
		return ok && alive(s.pid)
	}, 10*time.Second, tick, "expected docket to answer within 10s after script/dev started; output:\n%s", d.output(t))
	s, _ := d.serving(t)
	return s
}

// requireRunning fails the test when script/dev has exited.
func (d *devRun) requireRunning(t *testing.T) {
	t.Helper()
	select {
	case <-d.done:
		require.FailNow(t, "expected script/dev to keep running", "output:\n%s", d.output(t))
	default:
	}
}

// requireExit fails the test unless script/dev exits within the time given.
func (d *devRun) requireExit(t *testing.T, within time.Duration) {
	t.Helper()
	select {
	case <-d.done:
	case <-time.After(within):
		require.FailNow(t, "expected script/dev to exit after Ctrl-C", "within %v; output:\n%s", within, d.output(t))
	}
}

// save writes the file as an editor would and returns the nanosecond just
// before the write. tmp/docket is replaced by rename, because it is the
// running binary.
func save(t *testing.T, root, rel, content string) int64 {
	t.Helper()
	ns := time.Now().UnixNano()
	path := filepath.Join(root, rel)
	if rel == "tmp/docket" {
		require.NoError(t, writeFile(path+".new", content), "setup: write %s.new", rel)
		require.NoError(t, os.Rename(path+".new", path), "setup: rename %s.new into place", rel)
		return ns
	}
	require.NoError(t, writeFile(path, content), "setup: save %s", rel)
	return ns
}

type elmRun struct {
	stamp int64
	args  string
}

// elmRuns is every run of the stub elm since the start.
func (d *devRun) elmRuns(t *testing.T) []elmRun {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(d.state, "elm.log"))
	// There is no elm.log until elm has run.
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected to read elm.log: %v", err)
	}
	var runs []elmRun
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		// An empty log splits into one empty line.
		if line == "" {
			continue
		}
		stamp, args, _ := strings.Cut(line, " ")
		n, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil {
			t.Errorf("expected a stamp on each line of elm.log: %v", err)
			continue
		}
		runs = append(runs, elmRun{stamp: n, args: args})
	}
	return runs
}

// elmRunsSince are the arguments of every elm run at or after ns.
func (d *devRun) elmRunsSince(t *testing.T, ns int64) []string {
	t.Helper()
	var args []string
	for _, r := range d.elmRuns(t) {
		if r.stamp >= ns {
			args = append(args, r.args)
		}
	}
	return args
}

// elmStamps are the nanosecond stamps of every elm run since the start.
func (d *devRun) elmStamps(t *testing.T) []int64 {
	t.Helper()
	var stamps []int64
	for _, r := range d.elmRuns(t) {
		stamps = append(stamps, r.stamp)
	}
	return stamps
}

// noneAfter is true when every stamp is at or before limit.
func noneAfter(stamps []int64, limit int64) bool {
	for _, s := range stamps {
		if s > limit {
			return false
		}
	}
	return true
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err, "expected to read %s", path)
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestScriptDev_RestartsDocketOnANewBuildWhenAServerSourceIsSaved(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path          string
		wantElm       []string
		wantRewritten bool
	}{
		{"internal/server/server.go", nil, false},
		{"cmd/docket/main.go", nil, false},
		{"web/embed.go", nil, false},
		{"go.mod", nil, false},
		{"go.sum", nil, false},
		{"web/style.css", nil, false},
		{"web/manifest.webmanifest", nil, false},
		{"web/sw.js", nil, false},
		{"web/icon-192.png", nil, false},
		{"web/src/Main.elm", []string{"make src/Main.elm --optimize --output=app.js"}, true},
		{"web/elm.json", []string{"make src/Main.elm --optimize --output=app.js"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()
			root, state, env := devRepo(t, true)
			d := startDev(t, root, state, env, "-port", "5000")
			before := d.waitUp(t)
			pageBefore := readFile(t, filepath.Join(root, "web", "app.js"))

			saved := save(t, root, tt.path, "// saved "+tt.path+"\n")

			want := "script/dev: " + tt.path + " changed; rebuilding"
			require.Eventually(t, func() bool { return strings.Contains(d.output(t), want) }, 3*time.Second, tick,
				"expected script/dev to print %q within 3s; output:\n%s", want, d.output(t))
			require.Eventually(t, d.servingAfter(t, saved), 10*time.Second, tick,
				"expected a docket built after the save to answer within 10s; output:\n%s", d.output(t))
			after, _ := d.serving(t)
			require.False(t, alive(before.pid), "expected the docket that ran before to have exited")
			require.True(t, exists(filepath.Join(state, "exited", strconv.Itoa(before.pid))), "expected the previous docket to have stopped on SIGTERM and finished exiting")
			require.False(t, exists(filepath.Join(state, "conflict")), "expected the new docket to start only after the previous one exited")
			require.Equal(t, "-tailnet -port 5000", after.args, "expected the same address and flags after the restart")
			require.Equal(t, tt.wantElm, d.elmRunsSince(t, saved), "expected web/app.js rebuilt with elm make --optimize only for an Elm source")
			require.Equal(t, tt.wantRewritten, readFile(t, filepath.Join(root, "web", "app.js")) != pageBefore, "expected web/app.js rewritten, by elm run in web/, only for an Elm source")
			require.True(t, noneAfter(d.elmStamps(t), after.stamp), "expected elm to finish its run before the docket serving after the save was built")
		})
	}
}

func TestScriptDev_BuildsAndServesFromTheRepoWhenRunFromAnotherDirectory(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	caller := t.TempDir()
	d := startDevFrom(t, caller, root, state, env)

	d.waitUp(t)

	realRoot, err := filepath.EvalSymlinks(root)
	require.NoError(t, err, "expected to resolve the repo root")
	require.Equal(t, realRoot+"\n", readFile(t, filepath.Join(state, "go.pwd")), "expected go build to run in the repo root, not the caller's directory")
}

func TestScriptDev_BuildsThePageBeforeTheFirstDocketWhenItIsMissing(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)

	first := d.waitUp(t)

	require.Equal(t, []string{"make src/Main.elm --optimize --output=app.js"}, d.elmRunsSince(t, 0), "expected elm make --optimize once at startup without web/app.js")
	require.True(t, noneAfter(d.elmStamps(t), first.stamp), "expected elm to run before the first docket was built")
	require.True(t, exists(filepath.Join(root, "web", "app.js")), "expected web/app.js built in web/")
}

func TestScriptDev_KeepsTheBuiltPageAtStartupWhenItIsNewerThanItsSources(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	require.NoError(t, writeFile(filepath.Join(root, "web", "app.js"), "// built earlier\n"), "setup: write web/app.js")
	later := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(filepath.Join(root, "web", "app.js"), later, later), "setup: date web/app.js")
	d := startDev(t, root, state, env)

	d.waitUp(t)

	require.Equal(t, []string(nil), d.elmRunsSince(t, 0), "expected no elm run at startup with web/app.js newer than web/src and web/elm.json")
	require.Equal(t, "// built earlier\n", readFile(t, filepath.Join(root, "web", "app.js")), "expected web/app.js left as it was")
}

func TestScriptDev_RebuildsThePageAtStartupWhenASourceIsNewerThanIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	require.NoError(t, writeFile(filepath.Join(root, "web", "app.js"), "// built earlier\n"), "setup: write web/app.js")
	earlier := time.Now().Add(-time.Minute)
	require.NoError(t, os.Chtimes(filepath.Join(root, "web", "app.js"), earlier, earlier), "setup: date web/app.js")
	d := startDev(t, root, state, env)

	first := d.waitUp(t)

	require.Equal(t, []string{"make src/Main.elm --optimize --output=app.js"}, d.elmRunsSince(t, 0), "expected elm make --optimize once at startup with web/app.js older than web/src")
	require.True(t, noneAfter(d.elmStamps(t), first.stamp), "expected elm to run before the first docket was built")
}

func TestScriptDev_IgnoresASavedFileThatIsNotAServerSource(t *testing.T) {
	t.Parallel()
	tests := []string{
		"internal/server/server_test.go",
		"web/app.js",
		"web/tests/MainTest.elm",
		"e2e/board.spec.ts",
		"mod/package.json",
		"README.md",
		"tmp/docket",
		"node_modules/x/index.js",
		".claude/worktrees/dk-x/internal/server/a.go",
	}
	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			root, state, env := devRepo(t, true)
			d := startDev(t, root, state, env, "-port", "5000")
			before := d.waitUp(t)
			printed := d.output(t)

			save(t, root, path, "// saved "+path+"\n")
			require.Never(t, func() bool {
				now := d.output(t)
				if now != printed {
					t.Logf("output of script/dev\nbefore the save:\n%s\nnow:\n%s", printed, now)
				}
				return now != printed
			}, 3*time.Second, tick, "expected script/dev to print nothing 3 seconds after saving %s", path)

			require.Equal(t, printed, d.output(t), "expected script/dev to print nothing 3 seconds after saving %s", path)
			after, ok := d.serving(t)
			require.True(t, ok && alive(after.pid), "expected the docket that ran before to still answer")
			require.Equal(t, before, after, "expected the same docket to be serving")
		})
	}
}

func TestScriptDev_KeepsTheLogAcrossARestart(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	require.NoError(t, writeFile(filepath.Join(state, "log"), "ask c1\n"), "setup: write the log")

	saved := save(t, root, "internal/server/server.go", "// saved\n")

	require.Eventually(t, d.servingAfter(t, saved), 10*time.Second, tick,
		"expected a docket built after the save within 10s; output:\n%s", d.output(t))
	after, _ := d.serving(t)
	require.Equal(t, "ask c1,", after.board, "expected the docket built after the save to show c1")
}

func TestScriptDev_KeepsThePreviousDocketServingWhenABuildFails(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	before := d.waitUp(t)

	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")

	want := "script/dev: build failed; still serving the previous build"
	require.Eventually(t, func() bool { return strings.Contains(d.output(t), want) }, 5*time.Second, tick,
		"expected script/dev to print %q within 5s; output:\n%s", want, d.output(t))
	require.Contains(t, d.output(t), "internal/server/server.go:1:1: syntax error: unexpected SYNTAX_ERROR", "expected script/dev to print the compiler's error")
	after, ok := d.serving(t)
	require.True(t, ok && alive(after.pid), "expected the docket that ran before to still answer")
	require.Equal(t, before, after, "expected the same docket to be serving")
}

func TestScriptDev_RestartsDocketWhenAFailedBuildIsFixed(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")
	require.Eventually(t, func() bool {
		return strings.Contains(d.output(t), "script/dev: build failed; still serving the previous build")
	}, 5*time.Second, tick, "expected the build to fail first, within 5s; output:\n%s", d.output(t))

	saved := save(t, root, "internal/server/server.go", "// compiles again\n")

	require.Eventually(t, d.servingAfter(t, saved), 3*time.Second, tick,
		"expected a docket built after the fix to answer within 3s; output:\n%s", d.output(t))
}

func TestScriptDev_RetriesAFailedElmBuildOnTheNextSaveOfAnyPath(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	save(t, root, "web/src/Main.elm", "ELM_ERROR\n")
	require.Eventually(t, func() bool {
		return strings.Contains(d.output(t), "script/dev: build failed; still serving the previous build")
	}, 5*time.Second, tick, "expected the Elm build to fail first, within 5s; output:\n%s", d.output(t))
	require.Len(t, d.elmStamps(t), 2, "expected elm to have run at startup and for the failed save")

	save(t, root, "internal/server/server.go", "// saved\n")

	require.Eventually(t, func() bool { return len(d.elmStamps(t)) >= 3 }, 5*time.Second, tick,
		"expected elm to run a third time within 5s of the next save, as the page is still stale")
	after, ok := d.serving(t)
	require.True(t, ok && alive(after.pid), "expected a docket to still answer")
}

func TestScriptDev_WaitsForAChangeWhenTheDocketDiedAndABuildFails(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	before := d.waitUp(t)
	require.NoError(t, syscall.Kill(before.pid, syscall.SIGKILL), "setup: kill the docket")
	require.Eventually(t, func() bool { return !alive(before.pid) }, 3*time.Second, tick,
		"expected the docket to die within 3s when killed")

	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")

	want := "script/dev: build failed; waiting for a change"
	require.Eventually(t, func() bool { return strings.Contains(d.output(t), want) }, 5*time.Second, tick,
		"expected script/dev to print %q within 5s; output:\n%s", want, d.output(t))
	require.NotContains(t, d.output(t), "still serving the previous build", "expected no claim of a previous build serving")
}

func TestScriptDev_RebuildsThePageAtStartupWhenOnlyElmJsonIsNewerThanIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	require.NoError(t, writeFile(filepath.Join(root, "web", "app.js"), "// built earlier\n"), "setup: write web/app.js")
	older := time.Now().Add(-2 * time.Minute)
	between := time.Now().Add(-time.Minute)
	require.NoError(t, os.Chtimes(filepath.Join(root, "web", "src", "Main.elm"), older, older), "setup: date web/src/Main.elm")
	require.NoError(t, os.Chtimes(filepath.Join(root, "web", "src"), older, older), "setup: date web/src")
	require.NoError(t, os.Chtimes(filepath.Join(root, "web", "app.js"), between, between), "setup: date web/app.js")
	d := startDev(t, root, state, env)

	first := d.waitUp(t)

	require.Equal(t, []string{"make src/Main.elm --optimize --output=app.js"}, d.elmRunsSince(t, 0), "expected elm make --optimize once at startup with only web/elm.json newer than web/app.js")
	require.True(t, noneAfter(d.elmStamps(t), first.stamp), "expected elm to run before the first docket was built")
}

func TestScriptDev_WaitsForAFixWhenTheFirstBuildFails(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	require.NoError(t, writeFile(filepath.Join(root, "internal/server/server.go"), "SYNTAX_ERROR\n"), "setup: break the server source")
	d := startDev(t, root, state, env)

	want := "script/dev: build failed; waiting for a change"
	require.Eventually(t, func() bool { return strings.Contains(d.output(t), want) }, 5*time.Second, tick,
		"expected script/dev to print %q within 5s; output:\n%s", want, d.output(t))
	require.Never(t, func() bool {
		_, up := d.serving(t)
		return up
	}, 1500*time.Millisecond, tick, "expected no docket started after the first build failed")
	_, up := d.serving(t)
	require.False(t, up, "expected no docket started after the first build failed")
	require.Equal(t, []int(nil), d.runPids(t), "expected no docket process ever started before the fix")
	d.requireRunning(t)

	saved := save(t, root, "internal/server/server.go", "// compiles\n")

	require.Eventually(t, d.servingAfter(t, saved), 3*time.Second, tick,
		"expected docket to answer within 3s of the fix; output:\n%s", d.output(t))
}

func TestScriptDev_BuildsASaveMadeDuringABuildAfterIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	require.NoError(t, writeFile(filepath.Join(state, "hold"), ""), "setup: hold the next build")
	save(t, root, "cmd/docket/main.go", "// first\n")
	require.Eventually(t, func() bool { return exists(filepath.Join(state, "building")) }, 5*time.Second, tick,
		"expected the build after the first save to start within 5s; output:\n%s", d.output(t))

	second := save(t, root, "internal/server/server.go", "// second\n")

	secondMsg := "script/dev: internal/server/server.go changed; rebuilding"
	require.Never(t, func() bool {
		out := d.output(t)
		early := strings.Contains(out, secondMsg)
		if early {
			t.Logf("output of script/dev:\n%s", out)
		}
		return early
	}, 2500*time.Millisecond, tick, "expected the second save to be built only after the first build ended")
	require.NotContains(t, d.output(t), secondMsg, "expected the second save to be built only after the first build ended")
	require.NoError(t, os.Remove(filepath.Join(state, "hold")), "setup: release the held build")
	require.Eventually(t, d.servingAfter(t, second), 10*time.Second, tick,
		"expected the docket left running to be built after the second save, within 10s; output:\n%s", d.output(t))
	out := d.output(t)
	first := strings.Index(out, "script/dev: cmd/docket/main.go changed; rebuilding")
	later := strings.Index(out, secondMsg)
	require.True(t, first >= 0 && later > first, "expected both changes printed, the second after the first; output:\n%s", out)
	require.False(t, exists(filepath.Join(state, "overlap")), "expected no two builds at once")
}

func TestScriptDev_StopsEverythingOnCtrlC(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)

	require.NoError(t, syscall.Kill(-d.cmd.Process.Pid, syscall.SIGINT), "expected to send Ctrl-C to script/dev")

	d.requireExit(t, 5*time.Second)
	require.Eventually(t, func() bool { return !slices.ContainsFunc(d.runPids(t), alive) }, 3*time.Second, tick,
		"expected no docket started by script/dev to be left running within 3s")
}

func TestScriptDev_RunsDocketWithTailnetAndTheFlagsGiven(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env, "-port", "5000")

	got := d.waitUp(t)

	require.Equal(t, "-tailnet -port 5000", got.args, "expected docket to run with -tailnet and the flags given")
}

func TestScriptDev_StopsWhenNodeModulesIsMissing(t *testing.T) {
	t.Parallel()
	root, _, env := devRepo(t, false)
	cmd := exec.CommandContext(t.Context(), filepath.Join(root, "script", "dev"))
	cmd.Dir = root
	cmd.Env = env
	var stderr strings.Builder
	cmd.Stderr = &stderr

	err := cmd.Run()

	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "expected script/dev to exit with a status; stderr:\n%s", stderr.String())
	require.Equal(t, 2, exitErr.ExitCode(), "expected script/dev to exit 2 without node_modules")
	require.Equal(t, "script/dev: node_modules is missing; run script/bootstrap\n", stderr.String(), "expected the node_modules message on stderr")
}
