package main

import (
	"bytes"
	"errors"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseArgs_reads_the_repository_and_the_branch(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want command
	}{
		{name: "the current folder when --repo is left out", args: []string{"fonts"}, want: command{repo: ".", branch: "fonts"}},
		{name: "the folder --repo names", args: []string{"--repo", "/owner/shop/script", "fonts"}, want: command{repo: "/owner/shop/script", branch: "fonts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseArgs(tc.args)

			require.NoError(t, err, "expected %v to be read", tc.args)
			require.Equal(t, tc.want, got, "expected the command")
		})
	}
}

func TestRun_shows_its_usage_unless_given_one_branch(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "no branch", args: []string{}},
		{name: "two branches", args: []string{"fonts", "icons"}},
		{name: "an empty --repo", args: []string{"--repo", "", "fonts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), tc.args, []string{}, noLookup(t), ample, &stdout, &stderr)

			require.Equal(t, 2, status, "expected exit status 2")
			require.Equal(t, "usage: land-branches [--repo <folder>] <branch>", lastLine(stderr.String()), "expected the usage line last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_stops_when_there_is_no_cache_folder(t *testing.T) {
	noCache := func() (string, error) { return "", errors.New("$HOME is not defined") }
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"fonts"}, []string{}, noCache, ample, &stdout, &stderr)

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
	require.Equal(t, "find the cache folder: $HOME is not defined", lastLine(stderr.String()), "expected the reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
}

func TestBuiltLimits_give_script_test_30_minutes_and_a_git_command_5(t *testing.T) {
	require.Equal(t, limits{script: 30 * time.Minute, git: 5 * time.Minute}, builtLimits, "expected the limits of the built command")
}

func TestSpelled_writes_a_duration_without_its_parts_of_zero(t *testing.T) {
	for _, tc := range []struct {
		limit time.Duration
		want  string
	}{
		{limit: 30 * time.Minute, want: "30m"},
		{limit: 5 * time.Minute, want: "5m"},
		{limit: 2 * time.Second, want: "2s"},
		{limit: 10 * time.Second, want: "10s"},
		{limit: time.Hour, want: "1h"},
		{limit: 90 * time.Minute, want: "1h30m"},
		{limit: 90 * time.Second, want: "1m30s"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			got := spelled(tc.limit)

			require.Equal(t, tc.want, got, "expected %d spelled", tc.limit)
		})
	}
}

// A SIGHUP that the command was started ignoring, as with nohup, stays ignored.
func TestStopSignals_leaves_out_only_a_SIGHUP_that_is_ignored(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ignored []os.Signal
		want    []os.Signal
	}{
		{name: "none ignored", ignored: []os.Signal{}, want: []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP}},
		{name: "SIGHUP ignored", ignored: []os.Signal{syscall.SIGHUP}, want: []os.Signal{syscall.SIGTERM, syscall.SIGINT}},
		{name: "all three ignored", ignored: []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP}, want: []os.Signal{syscall.SIGTERM, syscall.SIGINT}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := stopSignals(func(asked os.Signal) bool { return slices.Contains(tc.ignored, asked) })

			require.ElementsMatch(t, tc.want, got, "expected the signals that stop a run")
		})
	}
}

// noLookup is a lookup of the user's cache folder that a refused command line
// must not reach. It fails, so that no git is run when it is reached.
func noLookup(t *testing.T) func() (string, error) {
	t.Helper()
	return func() (string, error) {
		t.Helper()
		t.Errorf("expected the command line to be refused before anything is done")
		return "", errors.New("no cache folder in this test")
	}
}

// fullDisk is a stdout that cannot be written.
type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) {
	return 0, errors.New("no space left on device")
}

func TestRun_stops_when_the_outcome_cannot_be_written(t *testing.T) {
	r := newRepository(t)
	var stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, fullDisk{}, &stderr)

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
	require.Equal(t, "write that fonts landed: no space left on device", lastLine(stderr.String()), "expected the reason last")
}

// ample are limits that no honest run of a test reaches.
var ample = limits{script: 10 * time.Minute, git: 10 * time.Minute}

// cacheIn is a lookup of the user's cache folder that finds dir.
func cacheIn(dir string) func() (string, error) {
	return func() (string, error) { return dir, nil }
}

// saidStopped is each time the word stopped stands by itself in text. A folder
// named after a test has it between underscores only.
func saidStopped(text string) []string {
	return regexp.MustCompile(`\bstopped\b`).FindAllString(text, -1)
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return lines[len(lines)-1]
}

// The test takes SIGINT too, so that it goes on also where the run does not.
func TestStopContext_is_done_at_a_SIGINT(t *testing.T) {
	own := make(chan os.Signal, 1)
	signal.Notify(own, syscall.SIGINT)
	t.Cleanup(func() { signal.Stop(own) })
	ctx, unregister := stopContext(t.Context(), func(os.Signal) bool { return false })
	t.Cleanup(unregister)
	require.NoError(t, ctx.Err(), "expected a run that goes on")

	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGINT), "expected the signal sent")

	await(t, ctx.Done(), 10*time.Second)
}
