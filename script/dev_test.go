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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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

	write(t, filepath.Join(root, "script", "dev"), realFile(t, "dev"))
	write(t, filepath.Join(root, "script", "lib", "dev-shell.sh"), realFile(t, "lib/dev-shell.sh"))
	for _, f := range devFiles {
		write(t, filepath.Join(root, f), "// "+f+"\n")
	}
	if withElm {
		write(t, filepath.Join(root, "node_modules", ".bin", "elm"), devStubElm)
	}
	write(t, filepath.Join(bin, "go"), devStubGo)
	write(t, filepath.Join(state, "docket.tmpl"), devDocketTemplate)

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
	must(t, err)
	t.Cleanup(func() { out.Close() })

	cmd := exec.Command(filepath.Join(root, "script", "dev"), flags...)
	cmd.Dir = caller
	cmd.Env = env
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	must(t, cmd.Start())
	d := &devRun{root: root, state: state, out: outPath, cmd: cmd, done: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(d.done)
	}()
	t.Cleanup(func() {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		for _, pid := range d.runPids(t) {
			syscall.Kill(pid, syscall.SIGKILL)
		}
		<-d.done
	})
	return d
}

func (d *devRun) output(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(d.out)
	must(t, err)
	return string(b)
}

func parseServing(t *testing.T, path string) (serving, bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return serving{}, false
	}
	must(t, err)
	var s serving
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		k, v, _ := strings.Cut(line, "=")
		switch k {
		case "pid":
			s.pid, _ = strconv.Atoi(v)
		case "stamp":
			s.stamp, _ = strconv.ParseInt(v, 10, 64)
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
	entries, _ := os.ReadDir(filepath.Join(d.state, "runs"))
	var pids []int
	for _, e := range entries {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, pid)
		}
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

func eventually(t *testing.T, within time.Duration, cond func() bool, msg string, args ...any) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("within %v: "+msg, append([]any{within}, args...)...)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// servingAfter reports a docket answering whose build started at or after ns.
func (d *devRun) servingAfter(t *testing.T, ns int64) func() bool {
	return func() bool {
		s, ok := d.serving(t)
		return ok && s.stamp >= ns && alive(s.pid)
	}
}

// waitUp waits for the first docket and returns it; the first build's output
// is not noise, so tests snapshot the output only after this.
func (d *devRun) waitUp(t *testing.T) serving {
	t.Helper()
	eventually(t, 10*time.Second, func() bool {
		s, ok := d.serving(t)
		return ok && alive(s.pid)
	}, "expected docket to answer after script/dev started; output:\n%s", d.output(t))
	s, _ := d.serving(t)
	return s
}

// save writes the file as an editor would and returns the nanosecond just
// before the write. tmp/docket is replaced by rename, because it is the
// running binary.
func save(t *testing.T, root, rel, content string) int64 {
	t.Helper()
	ns := time.Now().UnixNano()
	path := filepath.Join(root, rel)
	if rel == "tmp/docket" {
		write(t, path+".new", content)
		must(t, os.Rename(path+".new", path))
		return ns
	}
	write(t, path, content)
	return ns
}

func (d *devRun) elmRunsSince(t *testing.T, ns int64) []string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(d.state, "elm.log"))
	var runs []string
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		stamp, args, _ := strings.Cut(line, " ")
		n, err := strconv.ParseInt(stamp, 10, 64)
		if err == nil && n >= ns {
			runs = append(runs, args)
		}
	}
	return runs
}

// elmStamps are the nanosecond stamps of every elm run since the start.
func (d *devRun) elmStamps(t *testing.T) []int64 {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(d.state, "elm.log"))
	var stamps []int64
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		stamp, _, _ := strings.Cut(line, " ")
		if n, err := strconv.ParseInt(stamp, 10, 64); err == nil {
			stamps = append(stamps, n)
		}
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
	must(t, err)
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestScriptDev_RestartsDocketOnANewBuildWhenAServerSourceIsSaved(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path string
		elm  bool
	}{
		{"internal/server/server.go", false},
		{"cmd/docket/main.go", false},
		{"web/embed.go", false},
		{"go.mod", false},
		{"go.sum", false},
		{"web/style.css", false},
		{"web/manifest.webmanifest", false},
		{"web/sw.js", false},
		{"web/icon-192.png", false},
		{"web/src/Main.elm", true},
		{"web/elm.json", true},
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
			eventually(t, 3*time.Second, func() bool { return strings.Contains(d.output(t), want) },
				"expected script/dev to print %q; output:\n%s", want, d.output(t))
			eventually(t, 10*time.Second, d.servingAfter(t, saved),
				"expected a docket built after the save to answer; output:\n%s", d.output(t))
			after, _ := d.serving(t)
			equal(t, false, alive(before.pid), "expected the docket that ran before to have exited")
			equal(t, true, exists(filepath.Join(state, "exited", strconv.Itoa(before.pid))), "expected the previous docket to have stopped on SIGTERM and finished exiting")
			equal(t, false, exists(filepath.Join(state, "conflict")), "expected the new docket to start only after the previous one exited")
			equal(t, "-tailnet -port 5000", after.args, "expected the same address and flags after the restart")
			wantElm := []string(nil)
			if tt.elm {
				wantElm = []string{"make src/Main.elm --optimize --output=app.js"}
			}
			equal(t, wantElm, d.elmRunsSince(t, saved), "expected web/app.js rebuilt with elm make --optimize only for an Elm source")
			equal(t, tt.elm, readFile(t, filepath.Join(root, "web", "app.js")) != pageBefore, "expected web/app.js rewritten, by elm run in web/, only for an Elm source")
			equal(t, true, noneAfter(d.elmStamps(t), after.stamp), "expected elm to finish its run before the docket serving after the save was built")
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
	must(t, err)
	equal(t, realRoot+"\n", readFile(t, filepath.Join(state, "go.pwd")), "expected go build to run in the repo root, not the caller's directory")
}

func TestScriptDev_BuildsThePageBeforeTheFirstDocketWhenItIsMissing(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)

	first := d.waitUp(t)

	equal(t, []string{"make src/Main.elm --optimize --output=app.js"}, d.elmRunsSince(t, 0), "expected elm make --optimize once at startup without web/app.js")
	equal(t, true, noneAfter(d.elmStamps(t), first.stamp), "expected elm to run before the first docket was built")
	equal(t, true, exists(filepath.Join(root, "web", "app.js")), "expected web/app.js built in web/")
}

func TestScriptDev_KeepsTheBuiltPageAtStartupWhenItIsNewerThanItsSources(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	write(t, filepath.Join(root, "web", "app.js"), "// built earlier\n")
	later := time.Now().Add(time.Minute)
	must(t, os.Chtimes(filepath.Join(root, "web", "app.js"), later, later))
	d := startDev(t, root, state, env)

	d.waitUp(t)

	equal(t, []string(nil), d.elmRunsSince(t, 0), "expected no elm run at startup with web/app.js newer than web/src and web/elm.json")
	equal(t, "// built earlier\n", readFile(t, filepath.Join(root, "web", "app.js")), "expected web/app.js left as it was")
}

func TestScriptDev_RebuildsThePageAtStartupWhenASourceIsNewerThanIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	write(t, filepath.Join(root, "web", "app.js"), "// built earlier\n")
	earlier := time.Now().Add(-time.Minute)
	must(t, os.Chtimes(filepath.Join(root, "web", "app.js"), earlier, earlier))
	d := startDev(t, root, state, env)

	first := d.waitUp(t)

	equal(t, []string{"make src/Main.elm --optimize --output=app.js"}, d.elmRunsSince(t, 0), "expected elm make --optimize once at startup with web/app.js older than web/src")
	equal(t, true, noneAfter(d.elmStamps(t), first.stamp), "expected elm to run before the first docket was built")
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
			time.Sleep(3 * time.Second)

			equal(t, printed, d.output(t), "expected script/dev to print nothing 3 seconds after saving %s", path)
			after, ok := d.serving(t)
			equal(t, true, ok && alive(after.pid), "expected the docket that ran before to still answer")
			equal(t, before, after, "expected the same docket to be serving")
		})
	}
}

func TestScriptDev_KeepsTheLogAcrossARestart(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	write(t, filepath.Join(state, "log"), "ask c1\n")

	saved := save(t, root, "internal/server/server.go", "// saved\n")

	eventually(t, 10*time.Second, d.servingAfter(t, saved), "expected a docket built after the save; output:\n%s", d.output(t))
	after, _ := d.serving(t)
	equal(t, "ask c1,", after.board, "expected the docket built after the save to show c1")
}

func TestScriptDev_KeepsThePreviousDocketServingWhenABuildFails(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	before := d.waitUp(t)

	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")

	want := "script/dev: build failed; still serving the previous build"
	eventually(t, 5*time.Second, func() bool { return strings.Contains(d.output(t), want) },
		"expected script/dev to print %q; output:\n%s", want, d.output(t))
	if !strings.Contains(d.output(t), "internal/server/server.go:1:1: syntax error: unexpected SYNTAX_ERROR") {
		t.Fatalf("expected script/dev to print the compiler's error; output:\n%s", d.output(t))
	}
	after, ok := d.serving(t)
	equal(t, true, ok && alive(after.pid), "expected the docket that ran before to still answer")
	equal(t, before, after, "expected the same docket to be serving")
}

func TestScriptDev_RestartsDocketWhenAFailedBuildIsFixed(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")
	eventually(t, 5*time.Second, func() bool {
		return strings.Contains(d.output(t), "script/dev: build failed; still serving the previous build")
	}, "expected the build to fail first; output:\n%s", d.output(t))

	saved := save(t, root, "internal/server/server.go", "// compiles again\n")

	eventually(t, 3*time.Second, d.servingAfter(t, saved),
		"expected a docket built after the fix to answer; output:\n%s", d.output(t))
}

func TestScriptDev_RetriesAFailedElmBuildOnTheNextSaveOfAnyPath(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	save(t, root, "web/src/Main.elm", "ELM_ERROR\n")
	eventually(t, 5*time.Second, func() bool {
		return strings.Contains(d.output(t), "script/dev: build failed; still serving the previous build")
	}, "expected the Elm build to fail first; output:\n%s", d.output(t))
	equal(t, 2, len(d.elmStamps(t)), "expected elm to have run at startup and for the failed save")

	save(t, root, "internal/server/server.go", "// saved\n")

	eventually(t, 5*time.Second, func() bool { return len(d.elmStamps(t)) >= 3 },
		"expected elm to run a third time after the next save, as the page is still stale")
	after, ok := d.serving(t)
	equal(t, true, ok && alive(after.pid), "expected a docket to still answer")
}

func TestScriptDev_WaitsForAChangeWhenTheDocketDiedAndABuildFails(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	before := d.waitUp(t)
	must(t, syscall.Kill(before.pid, syscall.SIGKILL))
	eventually(t, 3*time.Second, func() bool { return !alive(before.pid) },
		"expected the docket to die when killed")

	save(t, root, "internal/server/server.go", "SYNTAX_ERROR\n")

	want := "script/dev: build failed; waiting for a change"
	eventually(t, 5*time.Second, func() bool { return strings.Contains(d.output(t), want) },
		"expected script/dev to print %q; output:\n%s", want, d.output(t))
	equal(t, false, strings.Contains(d.output(t), "still serving the previous build"), "expected no claim of a previous build serving; output:\n%s", d.output(t))
}

func TestScriptDev_RebuildsThePageAtStartupWhenOnlyElmJsonIsNewerThanIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	write(t, filepath.Join(root, "web", "app.js"), "// built earlier\n")
	older := time.Now().Add(-2 * time.Minute)
	between := time.Now().Add(-time.Minute)
	must(t, os.Chtimes(filepath.Join(root, "web", "src", "Main.elm"), older, older))
	must(t, os.Chtimes(filepath.Join(root, "web", "src"), older, older))
	must(t, os.Chtimes(filepath.Join(root, "web", "app.js"), between, between))
	d := startDev(t, root, state, env)

	first := d.waitUp(t)

	equal(t, []string{"make src/Main.elm --optimize --output=app.js"}, d.elmRunsSince(t, 0), "expected elm make --optimize once at startup with only web/elm.json newer than web/app.js")
	equal(t, true, noneAfter(d.elmStamps(t), first.stamp), "expected elm to run before the first docket was built")
}

func TestScriptDev_WaitsForAFixWhenTheFirstBuildFails(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	write(t, filepath.Join(root, "internal/server/server.go"), "SYNTAX_ERROR\n")
	d := startDev(t, root, state, env)

	want := "script/dev: build failed; waiting for a change"
	eventually(t, 5*time.Second, func() bool { return strings.Contains(d.output(t), want) },
		"expected script/dev to print %q; output:\n%s", want, d.output(t))
	time.Sleep(1500 * time.Millisecond)
	_, up := d.serving(t)
	equal(t, false, up, "expected no docket started after the first build failed")
	equal(t, []int(nil), d.runPids(t), "expected no docket process ever started before the fix")
	select {
	case <-d.done:
		t.Fatalf("expected script/dev to keep running; output:\n%s", d.output(t))
	default:
	}

	saved := save(t, root, "internal/server/server.go", "// compiles\n")

	eventually(t, 3*time.Second, d.servingAfter(t, saved),
		"expected docket to answer after the fix; output:\n%s", d.output(t))
}

func TestScriptDev_BuildsASaveMadeDuringABuildAfterIt(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)
	write(t, filepath.Join(state, "hold"), "")
	save(t, root, "cmd/docket/main.go", "// first\n")
	eventually(t, 5*time.Second, func() bool { return exists(filepath.Join(state, "building")) },
		"expected the build after the first save to start; output:\n%s", d.output(t))

	second := save(t, root, "internal/server/server.go", "// second\n")

	secondMsg := "script/dev: internal/server/server.go changed; rebuilding"
	time.Sleep(2500 * time.Millisecond)
	equal(t, false, strings.Contains(d.output(t), secondMsg), "expected the second save to be built only after the first build ended; output:\n%s", d.output(t))
	must(t, os.Remove(filepath.Join(state, "hold")))
	eventually(t, 10*time.Second, d.servingAfter(t, second),
		"expected the docket left running to be built after the second save; output:\n%s", d.output(t))
	out := d.output(t)
	first := strings.Index(out, "script/dev: cmd/docket/main.go changed; rebuilding")
	later := strings.Index(out, secondMsg)
	equal(t, true, first >= 0 && later > first, "expected both changes printed, the second after the first; output:\n%s", out)
	equal(t, false, exists(filepath.Join(state, "overlap")), "expected no two builds at once")
}

func TestScriptDev_StopsEverythingOnCtrlC(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env)
	d.waitUp(t)

	must(t, syscall.Kill(-d.cmd.Process.Pid, syscall.SIGINT))

	select {
	case <-d.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("expected script/dev to exit after Ctrl-C; output:\n%s", d.output(t))
	}
	eventually(t, 3*time.Second, func() bool {
		for _, pid := range d.runPids(t) {
			if alive(pid) {
				return false
			}
		}
		return true
	}, "expected no docket started by script/dev to be left running")
}

func TestScriptDev_RunsDocketWithTailnetAndTheFlagsGiven(t *testing.T) {
	t.Parallel()
	root, state, env := devRepo(t, true)
	d := startDev(t, root, state, env, "-port", "5000")

	got := d.waitUp(t)

	equal(t, "-tailnet -port 5000", got.args, "expected docket to run with -tailnet and the flags given")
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

	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("expected script/dev to exit with a status, got %v; stderr:\n%s", err, stderr.String())
	}
	equal(t, 2, exitErr.ExitCode(), "expected script/dev to exit 2 without node_modules")
	equal(t, "script/dev: node_modules is missing; run script/bootstrap\n", stderr.String(), "expected the node_modules message on stderr")
}
