package testsetup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// LandStandIn is a stand-in land-branches, internal/server/testdata/land-branches,
// linked into Dir.
type LandStandIn struct{ Dir string }

// LandCall is one call of the stand-in land-branches.
type LandCall struct{ Repo, Branch string }

// LinkStandInLandBranches links the stand-in land-branches into dir, where it
// records its calls. It is a symlink to the committed script, as
// LinkStandInRex's is.
func LinkStandInLandBranches(tb testing.TB, dir string) LandStandIn {
	tb.Helper()
	// From this file, as tests run in their own package's directory.
	_, here, _, ok := runtime.Caller(0)
	require.True(tb, ok, "expected the path of this file")
	script := filepath.Join(filepath.Dir(here), "..", "server", "testdata", "land-branches")
	require.NoError(tb, os.Symlink(script, filepath.Join(dir, "land-branches")), "expected to link the stand-in land-branches")
	return LandStandIn{Dir: dir}
}

// Calls are the calls made so far, the first one first.
func (s LandStandIn) Calls(tb testing.TB) []LandCall {
	tb.Helper()
	text, err := os.ReadFile(filepath.Join(s.Dir, "calls"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	require.NoError(tb, err, "expected to read the calls of land-branches")
	var calls []LandCall
	for record := range strings.SplitSeq(string(text), "\036") {
		if repo, branch, ok := strings.Cut(record, "\037"); ok {
			calls = append(calls, LandCall{Repo: repo, Branch: branch})
		}
	}
	return calls
}

// LandWay is a way a branch does not land, which the stand-in answers as the
// real command does.
type LandWay string

// The ways a branch does not land.
const (
	LandFailsChecks  LandWay = "failed"
	LandConflicts    LandWay = "conflict"
	LandNoBranch     LandWay = "no-branch"
	LandNoRepository LandWay = "no-repository"
)

// DoesNotLand has a run for the branch end that way.
func (s LandStandIn) DoesNotLand(tb testing.TB, branch string, way LandWay) {
	tb.Helper()
	s.write(tb, filepath.Join("way", branch), string(way))
}

// Fails has a run for the branch end with status 4 and line last on stderr.
func (s LandStandIn) Fails(tb testing.TB, branch, line string) {
	tb.Helper()
	s.write(tb, filepath.Join("fail", branch), line+"\n")
}

// Works takes back what Fails had a run for the branch do.
func (s LandStandIn) Works(tb testing.TB, branch string) {
	tb.Helper()
	require.NoError(tb, os.Remove(filepath.Join(s.Dir, "fail", branch)), "expected to let the run for %s work", branch)
}

// Holds keeps a run for the branch from answering until the returned function is
// called.
func (s LandStandIn) Holds(tb testing.TB, branch string) (release func()) {
	tb.Helper()
	s.write(tb, filepath.Join("hold", branch), "")
	return func() {
		tb.Helper()
		require.NoError(tb, os.Remove(filepath.Join(s.Dir, "hold", branch)), "expected to let the run for %s go on", branch)
	}
}

// Behaves has each run do what the sh script says, in place of answering. The
// script has the stand-in's $d, $repo and $branch.
func (s LandStandIn) Behaves(tb testing.TB, script string) {
	tb.Helper()
	s.write(tb, "behave", script+"\n")
}

// Env is the environment of the latest call, a "NAME=value" each.
func (s LandStandIn) Env(tb testing.TB) []string {
	tb.Helper()
	text, err := os.ReadFile(filepath.Join(s.Dir, "env"))
	require.NoError(tb, err, "expected land-branches to have been run")
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

// PID is the process id of the latest call, there once Calls has the call.
func (s LandStandIn) PID(tb testing.TB) int {
	tb.Helper()
	text, err := os.ReadFile(filepath.Join(s.Dir, "pid"))
	require.NoError(tb, err, "expected land-branches to have been run")
	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	require.NoError(tb, err, "expected a process id")
	return pid
}

func (s LandStandIn) write(tb testing.TB, name, text string) {
	tb.Helper()
	path := filepath.Join(s.Dir, name)
	require.NoError(tb, os.MkdirAll(filepath.Dir(path), 0o700), "expected the folder of %s", path)
	require.NoError(tb, os.WriteFile(path, []byte(text), 0o600), "expected to write %s", path)
}
