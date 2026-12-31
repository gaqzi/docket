// Black-box budget: these are not new scenarios. How direnv is asked, and which
// .envrc it refuses, is in internal/direnv; each test here proves what a start
// does with the answer, which only a running server shows: the command rex is
// given, and a refused start.

package server_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
	"docket/internal/testsetup"
)

// startWithDirenv starts a server with the stand-in direnv, whose project
// "docket" has an .envrc, and returns it with the project's folder and the
// stand-in's path.
func startWithDirenv(t *testing.T) (e *rexEnv, dir, direnv string) {
	t.Helper()
	direnv = testsetup.LinkStandInDirenv(t, t.TempDir())
	e = startRex(t, func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })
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
