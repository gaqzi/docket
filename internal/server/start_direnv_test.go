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
	require.Equal(t, []string{"handoff.complete", "restart.failed", "feed.noted"}, e.newActions(lines), "expected the lines of the restart")
	require.Equal(t, note("restart failed: "+why), e.label("claude-1"), "expected no output on the page")
	require.Equal(t, "cannot restart in "+dir+": "+why+":\\nfirst\\nsecond\n", stderr.String(), "expected why, on stderr")
}

// startWithoutDirenvRequest is okStart with the tick "Start without direnv".
func startWithoutDirenvRequest() request {
	return changed("p1:1", pageRequest("/api/sessions/start", mustJSONString(map[string]any{
		"project": "docket", "mode": "auto", "prompt": firstPrompt, "withoutDirenv": true,
	})))
}

func TestServer_runs_claude_directly_and_no_direnv_for_a_start_without_direnv(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, envrc, allowed string }{
		{name: "an envrc that does not load", envrc: "exit 1\n", allowed: "exit 1\n"},
		{name: "a blocked envrc", envrc: "exit 1\n", allowed: "true\n"},
		// Where the tick changes nothing.
		{name: "no envrc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ran := filepath.Join(t.TempDir(), "ran")
			direnv := filepath.Join(t.TempDir(), "direnv")
			testsetup.WriteScript(t, direnv, "#!/bin/sh\necho \"$@\" >>'"+ran+"'\nexit 1\n")
			e := startRex(t, func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })
			dir := filepath.Join(e.workspace, "docket")
			e.mkdir(dir)
			writeEnvrc(t, dir, tc.envrc, tc.allowed)

			got := e.exec(startWithoutDirenvRequest())

			start := e.startReplyOf(got)
			calls := e.rexCalls()
			opened := calls[slices.IndexFunc(calls, func(c []string) bool { return slices.Contains(c, "claude") })]
			require.Equal(t, []string{"--", "claude"}, opened[slices.Index(opened, "--"):][:2], "expected claude run directly")
			require.NoFileExists(t, ran, "expected direnv not run")
			require.Equal(t, []loggedLine{{"p1", "session.started", map[string]any{"change": "p1:1", "token": start.TabLabel,
				"window": "window:w1", "project": "docket", "dir": dir, "mode": "auto", "model": "sonnet", "prompt": firstPrompt, "withoutDirenv": true}}}, e.lines(), "expected the line to say so")
		})
	}
}

// writeEnvrc writes the .envrc in dir, and the text the stand-in direnv allows
// there, none with envrc "".
func writeEnvrc(t *testing.T, dir, envrc, allowed string) {
	t.Helper()
	if envrc == "" {
		return
	}
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc"), envrc)
	testsetup.WriteFile(t, filepath.Join(dir, ".envrc.allowed"), allowed)
}

// A restart takes nothing of the tick, so it goes by the .envrc.
func TestServer_loads_the_envrc_at_the_restart_of_a_session_started_without_direnv(t *testing.T) {
	t.Parallel()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	var logDir string
	e := startRex(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
		s.opts = append(s.opts, server.WithDirenv(direnv))
	})
	dir := filepath.Join(e.workspace, "docket")
	e.mkdir(dir)
	allow(t, dir, "exit 1\n")
	start := e.startReplyOf(e.exec(startWithoutDirenvRequest()))
	e.requireOK(e.reportIn("claude-1", start.TabLabel))
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", handOffFile)

	e.pollUntil("restart.failed")

	require.Equal(t, note("restart failed: the .envrc in "+dir+" did not load"), e.label("claude-1"), "expected the .envrc loaded and checked")
	require.Equal(t, 1, e.claudeTabs(), "expected no tab but the first")
}
