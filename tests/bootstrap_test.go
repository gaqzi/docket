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

package tests_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func equal(t *testing.T, want, got bootstrapRun) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the run to match\nwant: %#v\ngot:  %#v", want, got)
	}
}

// bootstrap runs a copy of script/bootstrap from outside its repo, with
// these stub tools (name: the arguments it accepts) and env, and returns
// what the run did.
func bootstrap(t *testing.T, tools map[string]string, env []string) bootstrapRun {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	root := filepath.Join(dir, "repo")
	bin := filepath.Join(dir, "bin")
	log := filepath.Join(dir, "calls")
	script, err := os.ReadFile(filepath.Join("..", "script", "bootstrap"))
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(root, "script"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "script", "bootstrap"), script, 0o755))
	must(t, os.MkdirAll(bin, 0o755))
	dirname, err := exec.LookPath("dirname")
	must(t, err)
	must(t, os.Symlink(dirname, filepath.Join(bin, "dirname")))
	must(t, os.WriteFile(log, nil, 0o644))
	for name, allowed := range tools {
		stub := "#!/bin/sh\n" +
			`echo "$(pwd -P) ` + name + ` $*" >>"` + log + "\"\n" +
			`[ "$*" = "` + allowed + `" ] || exit 99` + "\n"
		must(t, os.WriteFile(filepath.Join(bin, name), []byte(stub), 0o755))
	}

	cmd := exec.Command(filepath.Join(root, "script", "bootstrap"))
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + bin}, env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err = cmd.Run()

	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else {
		must(t, err)
	}
	logged, err := os.ReadFile(log)
	must(t, err)
	var calls []string
	for _, line := range strings.Split(strings.TrimSpace(string(logged)), "\n") {
		if line != "" {
			calls = append(calls, strings.Replace(line, root, "<root>", 1))
		}
	}
	return bootstrapRun{code: code, stderr: stderr.String(), calls: calls}
}

func TestBootstrap_inside_the_shell_installs_the_npm_packages_and_chromium_from_the_root(t *testing.T) {
	got := bootstrap(t, allTools, inShell)

	equal(t, installed(), got)
}

func TestBootstrap_without_nix_prints_the_install_hint_and_calls_nothing(t *testing.T) {
	got := bootstrap(t, nil, nil)

	equal(t, bootstrapRun{code: 1, stderr: noNix}, got)
}

func TestBootstrap_outside_any_flake_shell_re_runs_itself_through_nix_develop(t *testing.T) {
	got := bootstrap(t, allTools, []string{"IN_NIX_SHELL=impure"})

	equal(t, reRun(), got)
}

func TestBootstrap_in_another_projects_flake_shell_re_runs_itself_through_nix_develop(t *testing.T) {
	got := bootstrap(t, allTools, []string{"IN_NIX_SHELL=impure", "FLAKE_DEV_SHELL=bjornstack"})

	equal(t, reRun(), got)
}
