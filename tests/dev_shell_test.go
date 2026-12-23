// Black-box tests of the dev-shell re-entry in script/test, script/server,
// script/dev and script/reports: the real scripts and script/lib/dev-shell.sh,
// copied into a temporary repo and run with a PATH of stub tools and a real
// dirname and env. A script outside docket's dev shell (FLAKE_DEV_SHELL is
// not docket) runs again inside it through nix develop, once; the cases for
// the four scripts are rows of one table where they differ only by name and
// arguments: script/test refuses any argument but --target=<name>. The
// stub nix logs and exits 0 without running the command, except in the loop
// guard test, where it runs the command in the shell it was given. A stub
// logs its working directory and arguments, one line per call.
//
// Every test runs in parallel; a stub is written with waitForNoWriters so a
// parallel test's fork cannot hold it open for writing when it is executed.

package tests_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

var scriptNames = []string{"test", "server", "dev", "reports"}

// devShellRun is one run of a copied script: where it is installed, where
// the caller stands, which stub tools it gets and what it does.
type devShellRun struct {
	root   string
	caller string
	name   string
	tools  map[string]string
	env    []string
	args   []string
}

// stubBody logs the working directory and arguments, each in brackets, then
// runs the given commands.
func stubBody(log, name, then string) string {
	return "#!/bin/sh\n" +
		`printf '%s ` + name + `' "$(pwd -P)" >>"` + log + "\"\n" +
		`for a in "$@"; do printf ' [%s]' "$a" >>"` + log + "\"; done\n" +
		`echo >>"` + log + "\"\n" + then
}

func writeStub(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(content), 0o755))
	must(t, waitForNoWriters(path))
}

// waitForNoWriters returns once no process holds path open for writing: a
// parallel test's fork inherits the write descriptor until its own exec, and
// exec of path fails with ETXTBSY while any holder is left. The probe is a
// read lease, which the kernel refuses with EAGAIN while a writer exists.
func waitForNoWriters(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_SETLEASE, syscall.F_RDLCK)
		if errno == 0 {
			return nil
		}
		if errno != syscall.EAGAIN || time.Now().After(deadline) {
			return fmt.Errorf("waiting for writers of %s to close: %v", path, errno)
		}
		time.Sleep(time.Millisecond)
	}
}

// install copies script/<name> and script/lib/dev-shell.sh into root/script.
func install(t *testing.T, root, name string) {
	t.Helper()
	for _, rel := range []string{name, filepath.Join("lib", "dev-shell.sh")} {
		body, err := os.ReadFile(filepath.Join("..", "script", rel))
		must(t, err)
		writeStub(t, filepath.Join(root, "script", rel), string(body))
	}
}

// tempDir is a temporary directory with symlinks resolved, so the pwd -P in
// a stub's log matches.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return dir
}

// runDevShell runs root/script/<name> from caller and returns what it did.
// The PATH holds the real dirname, env, find, mkdir and chmod, the stub tools (name: the commands the
// stub runs after logging) and nothing else.
func runDevShell(t *testing.T, bin, log string, r devShellRun) bootstrapRun {
	t.Helper()
	must(t, os.MkdirAll(bin, 0o755))
	for _, tool := range []string{"dirname", "env", "find", "mkdir", "chmod"} {
		real, err := exec.LookPath(tool)
		must(t, err)
		must(t, os.Symlink(real, filepath.Join(bin, tool)))
	}
	must(t, os.WriteFile(log, nil, 0o644))
	for name, then := range r.tools {
		writeStub(t, filepath.Join(bin, name), stubBody(log, name, then))
	}

	cmd := exec.Command(filepath.Join(r.root, "script", r.name), r.args...)
	cmd.Dir = r.caller
	cmd.Env = append([]string{"PATH=" + bin}, r.env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()

	code := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = exitErr.ExitCode()
	}
	logged, err := os.ReadFile(log)
	must(t, err)
	var calls []string
	for _, line := range strings.Split(strings.TrimSpace(string(logged)), "\n") {
		if line != "" {
			calls = append(calls, line)
		}
	}
	return bootstrapRun{code: code, stderr: stderr.String(), calls: calls}
}

func TestDevShell_outside_the_shell_a_script_runs_again_inside_it_once(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		shell  string
		args   []string
		logged string
	}{
		{"test", "", []string{"--target=go"}, "[--target=go]"},
		{"server", "", []string{"a b", "c"}, "[a b] [c]"},
		{"dev", "", []string{"a b", "c"}, "[a b] [c]"},
		{"reports", "", []string{"a b", "c"}, "[a b] [c]"},
		{"reports", "FLAKE_DEV_SHELL=bjornstack", []string{"a b", "c"}, "[a b] [c]"},
	} {
		t.Run(tc.name+" with "+tc.shell, func(t *testing.T) {
			t.Parallel()
			dir := tempDir(t)
			root := filepath.Join(dir, "repo")
			caller := filepath.Join(dir, "caller")
			must(t, os.MkdirAll(caller, 0o755))
			install(t, root, tc.name)
			env := []string{}
			if tc.shell != "" {
				env = append(env, tc.shell)
			}

			got := runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
				root: root, caller: caller, name: tc.name, env: env,
				tools: map[string]string{"nix": "exit 0\n"},
				args:  tc.args,
			})

			want := bootstrapRun{calls: []string{fmt.Sprintf(
				"%s nix [develop] [%s] [-c] [%s/script/%s] %s", caller, root, root, tc.name, tc.logged)}}
			equal(t, want, got)
		})
	}
}

func TestDevShell_a_script_in_a_linked_worktree_enters_that_worktrees_flake(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	main := filepath.Join(dir, "main")
	worktree := filepath.Join(main, ".claude", "worktrees", "w")
	install(t, main, "test")
	install(t, worktree, "test")

	got := runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
		root: worktree, caller: main, name: "test", env: []string{},
		tools: map[string]string{"nix": "exit 0\n"},
	})

	want := bootstrapRun{calls: []string{fmt.Sprintf(
		"%s nix [develop] [%s] [-c] [%s/script/test]", main, worktree, worktree)}}
	equal(t, want, got)
}

func TestDevShell_inside_the_shell_a_script_runs_without_nix(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	root := filepath.Join(dir, "repo")
	install(t, root, "server")
	writeStub(t, filepath.Join(root, "node_modules", ".bin", "elm"), "#!/bin/sh\nexit 0\n")
	must(t, os.MkdirAll(filepath.Join(root, "web", "src"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "web", "elm.json"), nil, 0o644))
	must(t, os.WriteFile(filepath.Join(root, "web", "app.js"), nil, 0o644))

	got := runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
		root: root, caller: dir, name: "server", env: []string{"FLAKE_DEV_SHELL=docket"},
		tools: map[string]string{
			"nix": "exit 99\n",
			"go":  "printf '#!/bin/sh\\nexit 0\\n' >\"$3\" && chmod 755 \"$3\"\n",
		},
		args: []string{"-port", "4800"},
	})

	want := bootstrapRun{calls: []string{fmt.Sprintf(
		"%s go [build] [-o] [tmp/docket] [./cmd/docket]", root)}}
	equal(t, want, got)
}

func TestDevShell_a_shell_that_is_not_docket_after_re_entry_stops_with_exit_2(t *testing.T) {
	t.Parallel()
	dir := tempDir(t)
	root := filepath.Join(dir, "repo")
	install(t, root, "test")

	got := runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
		root: root, caller: dir, name: "test", env: []string{},
		tools: map[string]string{"nix": `[ "$1" = develop ] || exit 99` + "\nshift 3\nexec \"$@\"\n"},
	})

	want := bootstrapRun{
		code:   2,
		stderr: "script/test: nix develop did not enter docket's dev shell (FLAKE_DEV_SHELL is not docket); check flake.nix\n",
		calls:  []string{fmt.Sprintf("%s nix [develop] [%s] [-c] [%s/script/test]", dir, root, root)},
	}
	equal(t, want, got)
}

func TestDevShell_a_repo_path_with_a_flake_url_character_stops_with_exit_2_without_nix(t *testing.T) {
	t.Parallel()
	for _, name := range scriptNames {
		for _, dirName := range []string{"repo?dir=evil", "repo#evil"} {
			t.Run(name+" in "+dirName, func(t *testing.T) {
				t.Parallel()
				dir := tempDir(t)
				root := filepath.Join(dir, dirName)
				install(t, root, name)

				got := runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
					root: root, caller: dir, name: name, env: []string{},
					tools: map[string]string{"nix": "exit 0\n"},
				})

				want := bootstrapRun{
					code:   2,
					stderr: fmt.Sprintf("script/%s: refusing to enter the dev shell: the path %s contains ? or #\n", name, root),
				}
				equal(t, want, got)
			})
		}
	}
}

func TestDevShell_without_nix_a_script_outside_the_shell_stops_with_exit_2(t *testing.T) {
	t.Parallel()
	for _, name := range scriptNames {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := tempDir(t)
			root := filepath.Join(dir, "repo")
			install(t, root, name)

			got := runDevShell(t, filepath.Join(dir, "bin"), filepath.Join(dir, "calls"), devShellRun{
				root: root, caller: dir, name: name, env: []string{},
			})

			want := bootstrapRun{
				code:   2,
				stderr: "script/" + name + ": nix not found; install it from https://nixos.org/download and enable flakes\n",
			}
			equal(t, want, got)
		})
	}
}
