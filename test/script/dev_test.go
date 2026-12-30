// Black-box tests of script/dev, run against a temporary copy of the repo
// with the real script/dev, a stub node_modules/.bin/elm, a stub go and a stub
// docket, so nothing is built and no network is used; the go stub writes a
// land-branches that holds only its build stamp. Every scenario of
// dk-5lb.29 is here because script/dev is all glue; its two outlines are
// tables. The stub docket stands for "answers GET /api/snapshot": while it runs
// it holds a lock directory (so a second one started before the first exited
// fails and leaves a marker) and a file, "serving", that names its pid, the
// time its build started, that of the tmp/land-branches it found, its
// arguments and the log it replayed. The stub go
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
land=$(sed -n 's/^stamp=//p' tmp/land-branches 2>/dev/null)
if ! mkdir "$STATE/bound" 2>/dev/null; then echo "$$" > "$STATE/conflict"; exit 1; fi
mkdir -p "$STATE/runs"
{
	echo "pid=$$"
	echo "stamp=$stamp"
	echo "land=$land"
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
if [ $# -ne 4 ] || [ "$1" != build ] || [ "$2" != -o ] || { [ "$4" != ./cmd/docket ] && [ "$4" != ./cmd/land-branches ]; }; then
	echo "stub go: unexpected arguments: $*" >&2
	exit 3
fi
out=$3
stamp=$(date +%s%N)
mkdir "$STATE/inbuild" 2>/dev/null || touch "$STATE/overlap"
trap 'rmdir "$STATE/inbuild" 2>/dev/null' EXIT
if [ "$4" = ./cmd/land-branches ]; then
	if grep -q SYNTAX_ERROR cmd/land-branches/land.go; then
		echo "cmd/land-branches/land.go:1:1: syntax error: unexpected SYNTAX_ERROR" >&2
		exit 1
	fi
	printf '#!/bin/sh\nstamp=%s\n' "$stamp" > "$out" && chmod +x "$out"
	exit
fi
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
	"cmd/land-branches/land.go",
	"internal/server/server.go",
	"internal/server/server_test.go",
	"web/embed.go",
	"web/style/Kit/base.css",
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
	root, state string
	// out holds what script/dev and every docket printed.
	out  textFile
	cmd  *exec.Cmd
	done chan struct{}
}

// textFile is a file a test reads. Formatted, it is read then, so that a
// wait's message shows what the file holds when the wait fails, not when it
// started.
type textFile string

func (f textFile) read() (string, error) {
	b, err := os.ReadFile(string(f))
	return string(b), err
}

func (f textFile) String() string {
	s, err := f.read()
	if err != nil {
		return err.Error()
	}
	return s
}

type serving struct {
	pid   int
	stamp int64
	args  string
	board string
	// land is the build stamp of the tmp/land-branches in place when this
	// docket started, 0 when there was none.
	land int64
}

// devRepo makes the temporary repo with the real script/dev and the stubs,
// and returns it with its environment; node_modules/.bin/elm is left out when
// withElm is false.
func devRepo(t *testing.T, withElm bool) (root, state string, env []string) {
	t.Helper()
	root = t.TempDir()
	state = t.TempDir()
	bin := t.TempDir()

	writeFile(t, filepath.Join(root, "script", "dev"), realFile(t, "../../script/dev"), "setup: copy script/dev")
	writeFile(t, filepath.Join(root, "script", "lib", "dev-shell.sh"), realFile(t, "../../script/lib/dev-shell.sh"), "setup: copy script/lib/dev-shell.sh")
	for _, f := range devFiles {
		writeFile(t, filepath.Join(root, f), "// "+f+"\n", "setup: write %s", f)
	}
	if withElm {
		writeFile(t, filepath.Join(root, "node_modules", ".bin", "elm"), devStubElm, "setup: write the stub elm")
	}
	writeFile(t, filepath.Join(bin, "go"), devStubGo, "setup: write the stub go")
	writeFile(t, filepath.Join(state, "docket.tmpl"), devDocketTemplate, "setup: write the stub docket")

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
	d := &devRun{root: root, state: state, out: textFile(outPath), cmd: cmd, done: make(chan struct{})}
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
		// A failed listing is reported below, after the pids it did give are
		// killed.
		pids, err := d.tryRunPids()
		errs = append(errs, err)
		for _, pid := range pids {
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

func (d *devRun) output(t *testing.T) string {
	t.Helper()
	out, err := d.out.read()
	require.NoError(t, err, "expected to read the output of script/dev")
	return out
}

// parseStamp reads a build stamp; an empty one is 0.
func parseStamp(v string) (int64, error) {
	if v == "" {
		return 0, nil
	}
	return strconv.ParseInt(v, 10, 64)
}

// parseServing reads the serving file; there is none while no docket serves.
func parseServing(path string) (serving, bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return serving{}, false, nil
	}
	if err != nil {
		return serving{}, false, fmt.Errorf("expected to read the serving file: %w", err)
	}
	var s serving
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		k, v, _ := strings.Cut(line, "=")
		switch k {
		case "pid":
			if s.pid, err = strconv.Atoi(v); err != nil {
				return serving{}, false, fmt.Errorf("expected a pid in the serving file: %w", err)
			}
		case "stamp":
			if s.stamp, err = strconv.ParseInt(v, 10, 64); err != nil {
				return serving{}, false, fmt.Errorf("expected a build stamp in the serving file: %w", err)
			}
		case "land":
			// Empty when the docket found no tmp/land-branches.
			s.land, err = parseStamp(v)
			if err != nil {
				return serving{}, false, fmt.Errorf("expected a stamp of land-branches in the serving file: %w", err)
			}
		case "args":
			s.args = v
		case "board":
			s.board = v
		}
	}
	return s, s.pid != 0, nil
}

// tryServing is the docket answering now, if any. It is for a wait's condition:
// it returns its failure and asserts nothing.
func (d *devRun) tryServing() (serving, bool, error) {
	return parseServing(filepath.Join(d.state, "serving"))
}

// serving is tryServing for the test's goroutine.
func (d *devRun) serving(t *testing.T) (serving, bool) {
	t.Helper()
	s, ok, err := d.tryServing()
	require.NoError(t, err, "expected to read which docket is serving")
	return s, ok
}

// tryRunPids are the pids of every stub docket that ever started. Like
// tryServing it returns its failure and asserts nothing; with an error come the
// pids it could read.
func (d *devRun) tryRunPids() ([]int, error) {
	entries, err := os.ReadDir(filepath.Join(d.state, "runs"))
	var errs []error
	// There is no runs directory until a docket has started.
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errs = append(errs, fmt.Errorf("expected to list the docket runs: %w", err))
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("expected a pid as the name of a docket run: %w", err))
			continue
		}
		pids = append(pids, pid)
	}
	return pids, errors.Join(errs...)
}

// runPids is tryRunPids for the test's goroutine.
func (d *devRun) runPids(t *testing.T) []int {
	t.Helper()
	pids, err := d.tryRunPids()
	require.NoError(t, err, "expected to read which dockets ran")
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

// formatted is text made when it is formatted, for what a wait's message shows
// of the time the wait failed.
type formatted func() string

func (f formatted) String() string { return f() }

// tick is how often a condition is polled.
const tick = 50 * time.Millisecond

// waitFor waits until met holds. An error of met ends the wait at once.
func waitFor(t *testing.T, within time.Duration, met func() (bool, error), msg string, args ...any) {
	t.Helper()
	var failed error
	require.Eventually(t, func() bool {
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		var ok bool
		ok, failed = met()
		return failed != nil || ok
	}, within, tick, append([]any{msg}, args...)...)
	require.NoError(t, failed, append([]any{msg}, args...)...)
}

// readFailure is the error that ended a requireNever, for its message.
type readFailure struct{ err error }

func (f *readFailure) String() string {
	if f.err == nil {
		return ""
	}
	return "\n" + f.err.Error()
}

// requireNever requires met not to hold within the time given. An error of met
// ends the wait at once and is in the message.
func requireNever(t *testing.T, within time.Duration, met func() (bool, error), msg string, args ...any) {
	t.Helper()
	var failed readFailure
	require.Never(t, func() bool {
		ok, err := met()
		if err != nil {
			failed.err = err
		}
		return err != nil || ok
	}, within, tick, append(append([]any{msg + "%s"}, args...), &failed)...)
}

// printed reports script/dev having printed want.
func (d *devRun) printed(want string) func() (bool, error) {
	return func() (bool, error) {
		out, err := d.out.read()
		return strings.Contains(out, want), err
	}
}

// servingAfter reports a docket answering whose build started at or after ns.
func (d *devRun) servingAfter(ns int64) func() (bool, error) {
	return func() (bool, error) {
		s, ok, err := d.tryServing()
		return ok && s.stamp >= ns && alive(s.pid), err
	}
}

// waitUp waits for the first docket and returns it; the first build's output
// is not noise, so tests snapshot the output only after this.
func (d *devRun) waitUp(t *testing.T) serving {
	t.Helper()
	waitFor(t, 10*time.Second, func() (bool, error) {
		s, ok, err := d.tryServing()
		return ok && alive(s.pid), err
	}, "expected docket to answer within 10s after script/dev started; output:\n%s", d.out)
	s, _ := d.serving(t)
	return s
}

// requireRunning fails the test when script/dev has exited.
func (d *devRun) requireRunning(t *testing.T) {
	t.Helper()
	select {
	case <-d.done:
		require.FailNow(t, "expected script/dev to keep running", "output:\n%s", d.out)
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
		writeFile(t, path+".new", content, "setup: write %s.new", rel)
		require.NoError(t, os.Rename(path+".new", path), "setup: rename %s.new into place", rel)
		return ns
	}
	writeFile(t, path, content, "setup: save %s", rel)
	return ns
}

type elmRun struct {
	stamp int64
	args  string
}

// tryElmRuns is every run of the stub elm since the start. Like tryServing it
// returns its failure and asserts nothing.
func (d *devRun) tryElmRuns() ([]elmRun, error) {
	b, err := os.ReadFile(filepath.Join(d.state, "elm.log"))
	// There is no elm.log until elm has run.
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("expected to read elm.log: %w", err)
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
			return nil, fmt.Errorf("expected a stamp on each line of elm.log: %w", err)
		}
		runs = append(runs, elmRun{stamp: n, args: args})
	}
	return runs, nil
}

// elmRuns is tryElmRuns for the test's goroutine.
func (d *devRun) elmRuns(t *testing.T) []elmRun {
	t.Helper()
	runs, err := d.tryElmRuns()
	require.NoError(t, err, "expected to read the runs of elm")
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
		{"cmd/land-branches/land.go", nil, false},
		{"web/embed.go", nil, false},
		{"go.mod", nil, false},
		{"go.sum", nil, false},
		{"web/style/Kit/base.css", nil, false},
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
			waitFor(t, 3*time.Second, d.printed(want),
				"expected script/dev to print %q within 3s; output:\n%s", want, d.out)
			waitFor(t, 10*time.Second, d.servingAfter(saved),
				"expected a docket built after the save to answer within 10s; output:\n%s", d.out)
			_, rest, _ := strings.Cut(d.output(t), want+" at ")
			stamp, _, _ := strings.Cut(rest, "\n")
			printedAt, err := time.Parse(time.RFC3339, stamp)
			require.NoError(t, err, "expected the rebuild line to end with an ISO 8601 time")
			require.WithinDuration(t, time.Unix(0, saved), printedAt, 10*time.Second, "expected the rebuild line to carry the current time")
			after, _ := d.serving(t)
			require.False(t, alive(before.pid), "expected the docket that ran before to have exited")
			require.True(t, exists(filepath.Join(state, "exited", strconv.Itoa(before.pid))), "expected the previous docket to have stopped on SIGTERM and finished exiting")
			require.False(t, exists(filepath.Join(state, "conflict")), "expected the new docket to start only after the previous one exited")
			require.Equal(t, "-tailnet -port 5000", after.args, "expected the same address and flags after the restart")
			require.GreaterOrEqual(t, after.land, saved, "expected a tmp/land-branches built after the save in place when the new docket started")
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
	require.Equal(t, realRoot+"\n"+realRoot+"\n", readFile(t, filepath.Join(state, "go.pwd")), "expected both go builds to run in the repo root, not the caller's directory")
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
	writeFile(t, filepath.Join(root, "web", "app.js"), "// built earlier\n", "setup: write web/app.js")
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
	writeFile(t, filepath.Join(root, "web", "app.js"), "// built earlier\n", "setup: write web/app.js")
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
			requireNever(t, 3*time.Second, func() (bool, error) {
				now, err := d.out.read()
				if err != nil {
					return false, err
				}
				if now != printed {
					t.Logf("output of script/dev\nbefore the save:\n%s\nnow:\n%s", printed, now)
				}
				return now != printed, nil
			}, "expected script/dev to print nothing 3 seconds after saving %s", path)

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
	writeFile(t, filepath.Join(state, "log"), "ask c1\n", "setup: write the log")

	saved := save(t, root, "internal/server/server.go", "// saved\n")

	waitFor(t, 10*time.Second, d.servingAfter(saved),
		"expected a docket built after the save within 10s; output:\n%s", d.out)
	after, _ := d.serving(t)
	require.Equal(t, "ask c1,", after.board, "expected the docket built after the save to show c1")
}

func TestScriptDev_KeepsThePreviousDocketServingWhenABuildFails(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, source string }{
		{name: "of docket", source: "internal/server/server.go"},
		{name: "of land-branches", source: "cmd/land-branches/land.go"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, state, env := devRepo(t, true)
			d := startDev(t, root, state, env)
			before := d.waitUp(t)
			docket := readFile(t, filepath.Join(root, "tmp", "docket"))
			landBranches := readFile(t, filepath.Join(root, "tmp", "land-branches"))

			save(t, root, tt.source, "SYNTAX_ERROR\n")

			want := "script/dev: build failed; still serving the previous build"
			waitFor(t, 5*time.Second, d.printed(want),
				"expected script/dev to print %q within 5s; output:\n%s", want, d.out)
			require.Contains(t, d.output(t), tt.source+":1:1: syntax error: unexpected SYNTAX_ERROR", "expected script/dev to print the compiler's error")
			after, ok := d.serving(t)
			require.True(t, ok && alive(after.pid), "expected the docket that ran before to still answer")
			require.Equal(t, before, after, "expected the same docket to be serving")
			require.Equal(t, docket, readFile(t, filepath.Join(root, "tmp", "docket")), "expected the previous tmp/docket left in place")
			require.Equal(t, landBranches, readFile(t, filepath.Join(root, "tmp", "land-branches")), "expected the previous tmp/land-branches left in place")
		})
	}
}

func TestScriptDev_RestartsDocketWhenAFailedBuildIsFixed(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")
	waitFor(t, 5*time.Second, d.printed("script/dev: build failed; still serving the previous build"), "expected the build to fail first, within 5s; output:\n%s", d.out)

	saved := save(t, root, "internal/server/server.go", "// compiles again\n")

	waitFor(t, 3*time.Second, d.servingAfter(saved),
		"expected a docket built after the fix to answer within 3s; output:\n%s", d.out)
}

func TestScriptDev_RetriesAFailedElmBuildOnTheNextSaveOfAnyPath(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	save(t, root, "web/src/Main.elm", "ELM_ERROR\n")
	waitFor(t, 5*time.Second, d.printed("script/dev: build failed; still serving the previous build"), "expected the Elm build to fail first, within 5s; output:\n%s", d.out)
	require.Len(t, d.elmStamps(t), 2, "expected elm to have run at startup and for the failed save")

	save(t, root, "internal/server/server.go", "// saved\n")

	waitFor(t, 5*time.Second, func() (bool, error) {
		runs, err := d.tryElmRuns()
		return len(runs) >= 3, err
	},
		"expected elm to run a third time within 5s of the next save, as the page is still stale; elm.log:\n%s", textFile(filepath.Join(state, "elm.log")))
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
	waitFor(t, 5*time.Second, d.printed(want),
		"expected script/dev to print %q within 5s; output:\n%s", want, d.out)
	require.NotContains(t, d.output(t), "still serving the previous build", "expected no claim of a previous build serving")
}

func TestScriptDev_RebuildsThePageAtStartupWhenOnlyElmJsonIsNewerThanIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	writeFile(t, filepath.Join(root, "web", "app.js"), "// built earlier\n", "setup: write web/app.js")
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
	writeFile(t, filepath.Join(root, "internal/server/server.go"), "SYNTAX_ERROR\n", "setup: break the server source")
	d := startDev(t, root, state, env)

	want := "script/dev: build failed; waiting for a change"
	waitFor(t, 5*time.Second, d.printed(want),
		"expected script/dev to print %q within 5s; output:\n%s", want, d.out)
	requireNever(t, 1500*time.Millisecond, func() (bool, error) {
		_, up, err := d.tryServing()
		return up, err
	}, "expected no docket started after the first build failed")
	_, up := d.serving(t)
	require.False(t, up, "expected no docket started after the first build failed")
	require.Equal(t, []int(nil), d.runPids(t), "expected no docket process ever started before the fix")
	d.requireRunning(t)

	saved := save(t, root, "internal/server/server.go", "// compiles\n")

	waitFor(t, 3*time.Second, d.servingAfter(saved),
		"expected docket to answer within 3s of the fix; output:\n%s", d.out)
}

func TestScriptDev_BuildsASaveMadeDuringABuildAfterIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	writeFile(t, filepath.Join(state, "hold"), "", "setup: hold the next build")
	save(t, root, "cmd/docket/main.go", "// first\n")
	require.Eventually(t, func() bool { return exists(filepath.Join(state, "building")) }, 5*time.Second, tick,
		"expected the build after the first save to start within 5s; output:\n%s", d.out)

	second := save(t, root, "internal/server/server.go", "// second\n")

	secondMsg := "script/dev: internal/server/server.go changed; rebuilding"
	requireNever(t, 2500*time.Millisecond, func() (bool, error) {
		out, err := d.out.read()
		early := strings.Contains(out, secondMsg)
		if early {
			t.Logf("output of script/dev:\n%s", out)
		}
		return early, err
	}, "expected the second save to be built only after the first build ended")
	require.NotContains(t, d.output(t), secondMsg, "expected the second save to be built only after the first build ended")
	require.NoError(t, os.Remove(filepath.Join(state, "hold")), "setup: release the held build")
	waitFor(t, 10*time.Second, d.servingAfter(second),
		"expected the docket left running to be built after the second save, within 10s; output:\n%s", d.out)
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
	waitFor(t, 3*time.Second, func() (bool, error) {
		pids, err := d.tryRunPids()
		return !slices.ContainsFunc(pids, alive), err
	},
		"expected no docket started by script/dev to be left running within 3s; still running: %v", formatted(func() string {
			pids, err := d.tryRunPids()
			if err != nil {
				return err.Error()
			}
			return fmt.Sprint(slices.DeleteFunc(pids, func(pid int) bool { return !alive(pid) }))
		}))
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
