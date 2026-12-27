// Black-box tests of script/bootstrap: the real script, copied into a
// temporary repo and run with a PATH of stub tools and a real dirname. The
// script is glue (find nix, re-run through the dev shell, install the npm
// packages), so its cases live here: there is no logic beneath them to unit
// test. A stub logs its working directory and arguments, one line per call,
// and exits 0 only for the one call the test allowed; any other call exits
// 99. Each test compares one value: the exit code, stderr and the calls.
//
// The tests do not run in parallel: a parallel test's fork could hold a stub
// open for writing while another test runs it (ETXTBSY).

package script_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const noNix = "bootstrap: nix not found; install it from https://nixos.org/download and enable flakes\n"

// bootstrapRun is what one run of script/bootstrap did.
type bootstrapRun struct {
	code   int
	stderr string
	calls  []string
}

// installed is a run inside the dev shell: the npm packages, then Chromium,
// both from the repo root.
func installed() bootstrapRun {
	return bootstrapRun{calls: []string{
		"<root> npm ci",
		"<root> npx playwright install chromium",
	}}
}

// reRun is a run outside the dev shell: one call that starts bootstrap again
// inside it, from the repo root.
func reRun() bootstrapRun {
	return bootstrapRun{calls: []string{"<root> nix develop -c script/bootstrap"}}
}

// allTools are the stubs every run but the one without nix gets, each with
// the one argument list it accepts.
var allTools = map[string]string{
	"nix": "develop -c script/bootstrap",
	"npm": "ci",
	"npx": "playwright install chromium",
}

var inShell = []string{"FLAKE_DEV_SHELL=docket", "IN_NIX_SHELL=impure"}

// bootstrap runs a copy of script/bootstrap from outside its repo, with
// these stub tools (name: the arguments it accepts) and env, and returns
// what the run did.
func bootstrap(t *testing.T, tools map[string]string, env []string) bootstrapRun {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: resolve the temporary directory")
	root := filepath.Join(dir, "repo")
	bin := filepath.Join(dir, "bin")
	log := filepath.Join(dir, "calls")
	script, err := os.ReadFile(filepath.Join("..", "..", "script", "bootstrap"))
	require.NoError(t, err, "setup: read script/bootstrap")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "script"), 0o755), "setup: create script/")
	require.NoError(t, os.WriteFile(filepath.Join(root, "script", "bootstrap"), script, 0o755), "setup: copy script/bootstrap")
	require.NoError(t, os.MkdirAll(bin, 0o755), "setup: create the bin folder")
	dirname, err := exec.LookPath("dirname")
	require.NoError(t, err, "setup: find dirname")
	require.NoError(t, os.Symlink(dirname, filepath.Join(bin, "dirname")), "setup: link dirname")
	require.NoError(t, os.WriteFile(log, nil, 0o644), "setup: create the call log")
	for name, allowed := range tools {
		stub := "#!/bin/sh\n" +
			`echo "$(pwd -P) ` + name + ` $*" >>"` + log + "\"\n" +
			`[ "$*" = "` + allowed + `" ] || exit 99` + "\n"
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o755), "setup: write the stub %s", name)
	}

	cmd := exec.Command(filepath.Join(root, "script", "bootstrap"))
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + bin}, env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err = cmd.Run()

	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else {
		require.NoError(t, err, "expected script/bootstrap to run")
	}
	logged, err := os.ReadFile(log)
	require.NoError(t, err, "expected to read the call log")
	var calls []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(logged)), "\n") {
		if line != "" {
			calls = append(calls, strings.Replace(line, root, "<root>", 1))
		}
	}
	return bootstrapRun{code: code, stderr: stderr.String(), calls: calls}
}

func TestBootstrap_inside_the_shell_installs_the_npm_packages_and_chromium_from_the_root(t *testing.T) {
	got := bootstrap(t, allTools, inShell)

	require.Equal(t, installed(), got, "expected the npm packages and Chromium installed from the root")
}

func TestBootstrap_without_nix_prints_the_install_hint_and_calls_nothing(t *testing.T) {
	got := bootstrap(t, nil, nil)

	require.Equal(t, bootstrapRun{code: 1, stderr: noNix}, got, "expected the install hint, exit 1 and no call")
}

func TestBootstrap_outside_any_flake_shell_re_runs_itself_through_nix_develop(t *testing.T) {
	got := bootstrap(t, allTools, []string{"IN_NIX_SHELL=impure"})

	require.Equal(t, reRun(), got, "expected one re-run through nix develop")
}

func TestBootstrap_in_another_projects_flake_shell_re_runs_itself_through_nix_develop(t *testing.T) {
	got := bootstrap(t, allTools, []string{"IN_NIX_SHELL=impure", "FLAKE_DEV_SHELL=bjornstack"})

	require.Equal(t, reRun(), got, "expected one re-run through nix develop")
}
