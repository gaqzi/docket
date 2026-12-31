// The shared tests with the stand-in land-branches, and what only a stand-in can
// show: how each way a run can end is read, which land-branches is run, what it
// is started with and how it is ended.

package landbranches_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/landbranches"
	"docket/internal/testsetup"
)

func TestProgram_with_the_stand_in(t *testing.T) {
	t.Parallel()
	testLander(t, newStandInPlace)
}

type standInPlace struct{ standIn testsetup.LandStandIn }

func newStandInPlace(t *testing.T) place {
	t.Helper()
	return standInPlace{standIn: testsetup.LinkStandInLandBranches(t, t.TempDir())}
}

func (p standInPlace) lander() lander {
	return landbranches.Program{Beside: p.standIn.Dir, Grace: grace}
}

func (p standInPlace) passing(*testing.T, string, string) string { return "/w/shop" }

func (p standInPlace) head(*testing.T, string) string {
	return "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"
}

// standInWays is each way of the shared tests as the stand-in knows it.
var standInWays = map[way]testsetup.LandWay{
	failsItsChecks:    testsetup.LandFailsChecks,
	conflictsWithMain: testsetup.LandConflicts,
	isNotThere:        testsetup.LandNoBranch,
	isInNoRepository:  testsetup.LandNoRepository,
}

func (p standInPlace) refusing(t *testing.T, how way) (string, string) {
	t.Helper()
	p.standIn.DoesNotLand(t, "fonts", standInWays[how])
	return "/w/shop", "fonts"
}

func (p standInPlace) onto(*testing.T, string) string {
	return "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c"
}

func (p standInPlace) hanging(t *testing.T) (string, string, func() int) {
	t.Helper()
	p.standIn.Holds(t, "fonts")
	return "/w/shop", "fonts", func() int {
		t.Helper()
		requireCalled(t, p.standIn)
		return p.standIn.PID(t)
	}
}

// landedLine is the outcome line of fonts landed.
const landedLine = `echo '{"outcome":"landed","branch":"fonts","commit":"c0ffee","tests":2}'`

// conflictLine is the outcome line of fonts in conflict.
const conflictLine = `echo '{"outcome":"conflict","branch":"fonts","onto":"c0ffee","files":["a","docs/b"],"tests":0}'`

func TestProgram_Land_returns_what_came_of_the_branch_by_the_outcome_line_alone(t *testing.T) {
	t.Parallel()
	landed := landbranches.Outcome{Commit: "c0ffee", Tests: 2}
	for _, tc := range []struct {
		name   string
		behave string
		want   landbranches.Outcome
	}{
		{name: "with warnings on stderr", behave: "echo 'warning: slow' >&2\n" + landedLine + "\necho 'warning: left behind' >&2", want: landed},
		{name: "landed when the run then ends with another status", behave: landedLine + "\nexit 4", want: landed},
		{name: "a conflict with a warning on stderr", behave: conflictLine + "\necho 'warning: slow' >&2\nexit 1",
			want: landbranches.Outcome{Returned: landbranches.Conflict, Onto: "c0ffee", Files: []string{"a", "docs/b"}}},
		{name: "failed checks", behave: `echo '{"outcome":"failed","branch":"fonts","onto":"c0ffee","log":"/c/logs/1.log","tests":2}'` + "\nexit 1",
			want: landbranches.Outcome{Returned: landbranches.Failed, Onto: "c0ffee", Log: "/c/logs/1.log", Tests: 2}},
		{name: "a line with a character cut in two", behave: `printf '%s\n' '{"outcome":"failed","branch":"fonts","log":"/c/\ud83d.log"}'` + "\nexit 1",
			want: landbranches.Outcome{Returned: landbranches.Failed, Log: "/c/\ufffd.log"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			standIn := testsetup.LinkStandInLandBranches(t, t.TempDir())
			standIn.Behaves(t, tc.behave)

			got, err := landbranches.Program{Beside: standIn.Dir, Grace: grace}.Land(limited(t), "/w/shop", "fonts")

			require.NoError(t, err, "expected what came of fonts")
			require.Equal(t, tc.want, got, "expected what the line says")
			require.Equal(t, []testsetup.LandCall{{Repo: "/w/shop", Branch: "fonts"}}, standIn.Calls(t), "expected one run, for fonts of /w/shop")
		})
	}
}

func TestProgram_Land_gives_the_reason_of_a_run_that_did_not_land(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		behave string
		reason string
	}{
		{name: "the last line of stderr", behave: "echo 'warning: slow' >&2\necho 'main has no script/test' >&2\nexit 2", reason: "main has no script/test"},
		{name: "a conflict does not count of a run that could not try", behave: conflictLine + "\nexit 2", reason: "exit status 2"},
		{name: "a conflict does not count of a run that could not go on", behave: conflictLine + "\nexit 4", reason: "exit status 4"},
		{name: "a conflict does not count of a run that a signal ended", behave: conflictLine + "\nkill -s KILL $$", reason: "signal: killed"},
		{name: "an outcome docket does not know is none", behave: `echo '{"outcome":"paused","branch":"fonts"}'` + "\nexit 1", reason: "exit status 1"},
		{name: "a conflict of another branch is not this one's", behave: `echo '{"outcome":"conflict","branch":"cart","onto":"c0ffee","files":["a"]}'` + "\nexit 1", reason: "exit status 1"},
		{name: "a run that a signal ended by the signal", behave: "kill -s KILL $$", reason: "signal: killed"},
		{name: "a success with no outcome line by its status", behave: "exit 0", reason: "exit status 0"},
		{name: "the outcome line of another branch is not this one's", behave: `echo '{"outcome":"landed","branch":"cart","commit":"c0ffee","tests":1}'`, reason: "exit status 0"},
		{name: "a line that is no JSON is no outcome", behave: "echo 'landed fonts'", reason: "exit status 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			standIn := testsetup.LinkStandInLandBranches(t, t.TempDir())
			standIn.Behaves(t, tc.behave)

			got, err := landbranches.Program{Beside: standIn.Dir, Grace: grace}.Land(limited(t), "/w/shop", "fonts")

			requireReason(t, tc.reason, err)
			require.Equal(t, landbranches.Outcome{}, got, "expected nothing landed")
		})
	}
}

// The tests that change PATH or docket's own environment do not run in parallel.

func TestProgram_Land_runs_the_land_branches_beside_docket_before_that_on_PATH(t *testing.T) {
	for _, tc := range []struct {
		name       string
		besideHas  bool
		noBeside   bool
		wantBeside int
		wantOnPath int
	}{
		{name: "the one beside docket", besideHas: true, noBeside: false, wantBeside: 1, wantOnPath: 0},
		{name: "the one on PATH when none is beside docket", besideHas: false, noBeside: false, wantBeside: 0, wantOnPath: 1},
		{name: "the one on PATH when no folder is given", besideHas: true, noBeside: true, wantBeside: 0, wantOnPath: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beside := besideFolder(t, tc.besideHas)
			onPath := testsetup.LinkStandInLandBranches(t, t.TempDir())
			t.Setenv("PATH", onPath.Dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			program := landbranches.Program{Beside: given(beside.Dir, tc.noBeside), Grace: grace}

			_, err := program.Land(limited(t), "/w/shop", "fonts")

			require.NoError(t, err, "expected fonts to land")
			require.Len(t, beside.Calls(t), tc.wantBeside, "expected these runs of the one beside docket")
			require.Len(t, onPath.Calls(t), tc.wantOnPath, "expected these runs of the one on PATH")
		})
	}
}

func TestProgram_Land_says_why_land_branches_could_not_be_started(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	got, err := landbranches.Program{Beside: t.TempDir(), Grace: grace}.Land(limited(t), "/w/shop", "fonts")

	require.ErrorContains(t, err, "land-branches", "expected the reason to name the program")
	require.ErrorContains(t, err, "not found", "expected the reason to say it is not there")
	require.Equal(t, landbranches.Outcome{}, got, "expected nothing landed")
}

func TestProgram_Land_leaves_the_dev_shell_marks_out_of_the_environment(t *testing.T) {
	marked := []string{"PATH=" + os.Getenv("PATH"), "FLAKE_DEV_SHELL=docket", "DOCKET_DEV_SHELL_ENTERED=1", "SHOP_MARK=given"}
	for _, tc := range []struct {
		name    string
		environ []string
		want    []string
	}{
		{name: "of the environment given", environ: marked, want: []string{"SHOP_MARK=given"}},
		{name: "of docket's own when none is given", environ: nil, want: []string{"SHOP_MARK=own"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FLAKE_DEV_SHELL", "docket")
			t.Setenv("DOCKET_DEV_SHELL_ENTERED", "1")
			t.Setenv("SHOP_MARK", "own")
			standIn := testsetup.LinkStandInLandBranches(t, t.TempDir())

			_, err := landbranches.Program{Beside: standIn.Dir, Grace: grace, Environ: tc.environ}.Land(limited(t), "/w/shop", "fonts")

			require.NoError(t, err, "expected fonts to land")
			require.Equal(t, tc.want, marks(standIn.Env(t)), "expected the environment without the dev shell's marks")
		})
	}
}

func TestProgram_Land_runs_land_branches_in_a_process_group_of_its_own(t *testing.T) {
	t.Parallel()
	standIn := testsetup.LinkStandInLandBranches(t, t.TempDir())
	release := standIn.Holds(t, "fonts")
	var pid, group int
	var err error

	got := landing(limited(t), landbranches.Program{Beside: standIn.Dir, Grace: grace}, "/w/shop", "fonts", func() {
		requireCalled(t, standIn)
		pid = standIn.PID(t)
		group, err = syscall.Getpgid(pid)
		release()
	})

	require.NoError(t, err, "expected the group of the running land-branches")
	require.Equal(t, pid, group, "expected land-branches to lead its own process group")
	require.NoError(t, got.err, "expected fonts to land once let go")
}

// hang is a run that says it is under way with the file ready, then does not end
// while the test's folder is there, for 30 s at most.
const hang = `
: > "$d/ready"
i=0
while [ -f "$d/behave" ] && [ "$i" -lt 600 ]; do sleep 0.05; i=$((i+1)); done`

func TestProgram_Land_returns_what_landed_when_the_run_lands_after_its_context_ended(t *testing.T) {
	t.Parallel()
	standIn := testsetup.LinkStandInLandBranches(t, t.TempDir())
	standIn.Behaves(t, `trap '`+strings.ReplaceAll(landedLine, "'", `'\''`)+`; exit 0' TERM`+hang)
	ctx, cancel := context.WithCancel(limited(t))
	defer cancel()

	got := landing(ctx, landbranches.Program{Beside: standIn.Dir, Grace: grace}, "/w/shop", "fonts", func() {
		requireReady(t, standIn)
		cancel()
	})

	require.NoError(t, got.err, "expected fonts to have landed")
	require.Equal(t, landbranches.Outcome{Commit: "c0ffee", Tests: 2}, got.landed, "expected what landed")
}

func TestProgram_Land_kills_a_run_that_outlasts_the_grace_after_SIGTERM(t *testing.T) {
	t.Parallel()
	const short = 300 * time.Millisecond
	standIn := testsetup.LinkStandInLandBranches(t, t.TempDir())
	standIn.Behaves(t, `trap ': > "$d/termed"' TERM`+hang)
	ctx, cancel := context.WithCancel(limited(t))
	defer cancel()
	var start time.Time

	got := landing(ctx, landbranches.Program{Beside: standIn.Dir, Grace: short}, "/w/shop", "fonts", func() {
		requireReady(t, standIn)
		start = time.Now()
		cancel()
	})
	took := time.Since(start)

	requireReason(t, "signal: killed", got.err)
	require.FileExists(t, standIn.Dir+"/termed", "expected SIGTERM before the kill")
	require.GreaterOrEqual(t, took, short, "expected the kill only after the grace")
	require.Less(t, took, 10*time.Second, "expected the kill soon after the grace")
}

func requireReason(t *testing.T, reason string, err error) {
	t.Helper()
	require.ErrorContains(t, err, reason, "expected the reason in the error's text")
	require.NotContains(t, err.Error(), "\n", "expected one line, not all of stderr")
}

func requireCalled(t *testing.T, standIn testsetup.LandStandIn) {
	t.Helper()
	require.Eventually(t, func() bool { return len(standIn.Calls(t)) > 0 }, 10*time.Second, 10*time.Millisecond, "expected land-branches to be run")
}

func requireReady(t *testing.T, standIn testsetup.LandStandIn) {
	t.Helper()
	require.Eventually(t, func() bool {
		_, err := os.Stat(standIn.Dir + "/ready")
		return err == nil
	}, 10*time.Second, 10*time.Millisecond, "expected land-branches to be under way")
}

// besideFolder is the folder of docket's program, with a stand-in only when has.
func besideFolder(t *testing.T, has bool) testsetup.LandStandIn {
	t.Helper()
	if !has {
		return testsetup.LandStandIn{Dir: t.TempDir()}
	}
	return testsetup.LinkStandInLandBranches(t, t.TempDir())
}

func given(folder string, none bool) string {
	if none {
		return ""
	}
	return folder
}

// marks are the entries of env that the environment tests are about.
func marks(env []string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return !slices.Contains([]string{"FLAKE_DEV_SHELL", "DOCKET_DEV_SHELL_ENTERED", "SHOP_MARK"}, name)
	})
}
