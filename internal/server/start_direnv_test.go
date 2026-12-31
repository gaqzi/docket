// Black-box budget: these are not new scenarios. How direnv is asked, and which
// .envrc it refuses, is in internal/direnv; each test here proves what a start
// does with the answer, which only a running server shows: the command rex is
// given, and a refused start.

package server_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
	"docket/internal/testsetup"
)

// startWithDirenv starts a server with the stand-in direnv, whose project
// "docket" has an .envrc, and returns it with the project's folder and the
// stand-in's path.
func startWithDirenv(t *testing.T, change ...func(*rexSetup)) (e *rexEnv, dir, direnv string) {
	t.Helper()
	direnv = testsetup.LinkStandInDirenv(t, t.TempDir())
	e = startRex(t, append(change, func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })...)
	dir = filepath.Join(e.workspace, "docket")
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc"), "true\n")
	return e, dir, direnv
}

func TestServer_opens_the_tab_of_a_project_with_an_allowed_envrc_through_direnv(t *testing.T) {
	t.Parallel()
	e, dir, direnv := startWithDirenv(t)
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc.allowed"), "true\n")

	got := e.exec(startRequest("p1:1", "docket", "auto", "fix it"))

	require.Equal(t, 200, got.status, "expected the start taken, got body %s", got.body)
	calls := e.rexCalls()
	opened := calls[slices.IndexFunc(calls, func(c []string) bool { return slices.Contains(c, "claude") })]
	require.Equal(t, []string{"--", direnv, "exec", dir, "claude"}, opened[slices.Index(opened, "--"):][:5], "expected claude run in the folder's environment")
}

func TestServer_refuses_a_start_in_a_project_whose_envrc_is_not_allowed(t *testing.T) {
	t.Parallel()
	e, dir, _ := startWithDirenv(t)

	got := e.exec(startRequest("p1:1", "docket", "auto", "fix it"))

	require.Equal(t, "direnv has not allowed the .envrc in "+dir+": run 'direnv allow' in "+dir, e.errorText(got, 400), "expected what to do")
	require.False(t, slices.ContainsFunc(e.rexCalls(), func(c []string) bool { return slices.Contains(c, "claude") }), "expected no tab opened")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

// allow makes text the .envrc in dir, which the stand-in direnv allows.
func allow(t *testing.T, dir, text string) {
	t.Helper()
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc"), text)
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc.allowed"), text)
}

func TestServer_refuses_a_start_in_a_project_whose_envrc_does_not_load(t *testing.T) {
	t.Parallel()
	e, dir, _ := startWithDirenv(t)
	allow(t, dir, "echo first >&2; echo second >&2; exit 1\n")

	got := e.exec(startRequest("p1:1", "docket", "auto", "fix it"))

	require.Equal(t, "the .envrc in "+dir+" did not load:\nfirst\nsecond", e.errorText(got, 400), "expected what was printed")
	require.False(t, slices.ContainsFunc(e.rexCalls(), func(c []string) bool { return slices.Contains(c, "claude") }), "expected no tab opened")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

func TestScheduler_opens_no_tab_for_a_run_whose_envrc_does_not_load(t *testing.T) {
	t.Parallel()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	e := newScheduler(t, "linux", func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })
	allow(t, e.alpha, "echo first >&2; echo second >&2; exit 1\n")
	e.beads(e.alpha, phone)
	e.knowProjects("al")

	e.switchOn()

	why := "scheduler cannot start al-e: the .envrc in " + e.alpha + " did not load:\\nfirst\\nsecond\n"
	require.Eventually(t, func() bool { return strings.Contains(e.stderr.String(), why) }, 10*time.Second, 10*time.Millisecond, "expected why, on one line")
	require.Empty(t, e.windowsAsked(), "expected no tab asked for")
}

func TestServer_a_restart_whose_envrc_does_not_load_says_so_and_prints_why_on_stderr(t *testing.T) {
	t.Parallel()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	stderr := &syncBuffer{}
	e, logDir := landedEnv(t, func(s *rexSetup) {
		s.stderr = stderr
		s.opts = append(s.opts, server.WithDirenv(direnv))
	})
	dir := filepath.Join(e.workspace, "docket")
	allow(t, dir, "echo first >&2; echo second >&2; exit 1\n")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	lines := len(e.lines())

	e.pollUntil("restart.failed")

	why := "the .envrc in " + dir + " did not load"
	require.Equal(t, []string{"handoff.complete", "restart.failed"}, e.newActions(lines), "expected the lines of the restart")
	require.Equal(t, note("restart failed: "+why), e.label("claude-1"), "expected no output on the page")
	require.Equal(t, "cannot restart in "+dir+": "+why+":\\nfirst\\nsecond\n", stderr.String(), "expected why, on stderr")
}
