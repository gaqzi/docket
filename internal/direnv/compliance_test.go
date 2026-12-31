// The compliance suite of direnv.Program: what docket uses of direnv, run with
// the stand-in direnv and with a real one.

package direnv_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/direnv"
	"docket/internal/testsetup"
)

// subject is a direnv of its own, with the way to allow and to deny the .envrc
// of a folder.
type subject struct {
	program     direnv.Program
	allow, deny func(t *testing.T, dir string)
}

// printing is a command that prints the variable the tests' .envrc exports.
var printing = []string{"sh", "-c", `printf %s "$DOCKET_MARK"`}

const envrc = "export DOCKET_MARK=marked\n"

// folder returns a new folder, with the text as its .envrc unless it is "".
func folder(t *testing.T, text string) string {
	t.Helper()
	// direnv names the folder by its resolved path.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: resolve the folder")
	if text != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".envrc"), []byte(text), 0o600), "setup: the .envrc")
	}
	return dir
}

func run(t *testing.T, command []string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), command[0], command[1:]...).Output()
	require.NoError(t, err, "expected the command to run")
	return string(out)
}

func testProgram(t *testing.T, newDirenv func(*testing.T) subject) {
	t.Helper()
	t.Run("a folder with no .envrc loads", func(t *testing.T) {
		t.Parallel()
		s, dir := newDirenv(t), folder(t, "")

		require.NoError(t, s.program.Load(t.Context(), dir), "expected Load to succeed")
	})

	t.Run("a command in a folder with no .envrc stays as it is", func(t *testing.T) {
		t.Parallel()
		s, dir := newDirenv(t), folder(t, "")

		got, err := s.program.Within(t.Context(), dir, printing)

		require.NoError(t, err, "expected Within to succeed")
		require.Equal(t, printing, got, "expected the command unchanged")
	})

	for name, below := range map[string]string{"the folder of the .envrc": ".", "a folder below it": "sub"} {
		t.Run("a command in "+name+" runs with what an allowed .envrc exports", func(t *testing.T) {
			t.Parallel()
			s, root := newDirenv(t), folder(t, envrc)
			dir := filepath.Join(root, below)
			require.NoError(t, os.MkdirAll(dir, 0o700), "setup: the folder")
			s.allow(t, root)

			first, err := s.program.Within(t.Context(), dir, printing)
			require.NoError(t, err, "expected Within to succeed")
			again, err := s.program.Within(t.Context(), dir, printing)
			require.NoError(t, err, "expected Within to succeed again")

			require.Equal(t, first, again, "expected the same command again")
			require.Equal(t, "marked", run(t, first), "expected the exported variable")
		})
	}

	for _, c := range []struct{ name, envrc, printed string }{
		{"exits with an error", "export A=1; exit 1\n", ""},
		{"has a command that fails before its last line", "false\nexport A=1\n", ""},
		{"names a command there is none of", "no_such_command\n", "no_such_command: command not found"},
		{"is not shell", "if\n", ""},
		{"sources a file that is not there", "source_env /nonexistent\nexport A=1\n", ""},
		{"ends on a false condition", "test -f nope && export A=1\n", ""},
	} {
		t.Run("Load says that an .envrc that "+c.name+" did not load", func(t *testing.T) {
			t.Parallel()
			s, dir := newDirenv(t), folder(t, c.envrc)
			s.allow(t, dir)

			err := s.program.Load(t.Context(), dir)

			failed, ok := errors.AsType[*direnv.LoadError](err)
			require.True(t, ok, "expected a LoadError, got %v", err)
			require.Equal(t, dir, failed.Dir, "expected the folder of the .envrc")
			require.Contains(t, failed.Printed, c.printed, "expected what the shell printed")
		})
	}

	t.Run("Load names the folder of an .envrc above that did not load", func(t *testing.T) {
		t.Parallel()
		s, root := newDirenv(t), folder(t, "exit 1\n")
		dir := filepath.Join(root, "sub")
		require.NoError(t, os.MkdirAll(dir, 0o700), "setup: the folder")
		s.allow(t, root)

		err := s.program.Load(t.Context(), dir)

		failed, ok := errors.AsType[*direnv.LoadError](err)
		require.True(t, ok, "expected a LoadError, got %v", err)
		require.Equal(t, root, failed.Dir, "expected the folder of the .envrc")
	})

	for _, c := range []struct{ name, envrc, want string }{
		{"exports a variable", "export A=1\n", "1,"},
		{"has a false condition before its last line", "test -f nope && export B=1\nexport A=1\n", "1,"},
		{"reads a variable that is not set", "export A=$NOT_SET_ANYWHERE\n", ","},
		{"sources a file beside it", "source_env other\n", ",1"},
		{"leaves a process behind", "sleep 2 &\nexport A=1\n", "1,"},
		{"loads only with nix-direnv told not to fall back", "[ \"${_nix_direnv_allow_fallback-}\" = 0 ]\nexport A=1\n", "1,"},
	} {
		t.Run("a command runs in the environment of an .envrc that "+c.name, func(t *testing.T) {
			t.Parallel()
			s, dir := newDirenv(t), folder(t, c.envrc)
			testsetup.WriteFile(t, filepath.Join(dir, "other"), "export B=1\n")
			s.allow(t, dir)

			require.NoError(t, s.program.Load(t.Context(), dir), "expected Load to succeed")
			got, err := s.program.Within(t.Context(), dir, []string{"sh", "-c", `printf %s,%s "$A" "$B"`})

			require.NoError(t, err, "expected Within to succeed")
			require.Equal(t, c.want, run(t, got), "expected the exported variables")
		})
	}

	t.Run("a folder whose name is not UTF-8 is named with U+FFFD", func(t *testing.T) {
		t.Parallel()
		s, root := newDirenv(t), folder(t, "")
		dir := filepath.Join(root, "a\xff")
		require.NoError(t, os.Mkdir(dir, 0o700), "setup: the folder")
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".envrc"), []byte(envrc), 0o600), "setup: the .envrc")

		_, err := s.program.Within(t.Context(), dir, printing)

		require.ErrorContains(t, err, filepath.Join(root, "a\uFFFD"), "expected the refusal to name the folder")
	})

	for name, spoil := range map[string]func(t *testing.T, s subject, dir string){
		"never allowed": func(*testing.T, subject, string) {},
		"edited since it was allowed": func(t *testing.T, s subject, dir string) {
			t.Helper()
			s.allow(t, dir)
			require.NoError(t, os.WriteFile(filepath.Join(dir, ".envrc"), []byte(envrc+"true\n"), 0o600), "setup: edit the .envrc")
		},
		"denied": func(t *testing.T, s subject, dir string) {
			t.Helper()
			s.allow(t, dir)
			s.deny(t, dir)
		},
	} {
		t.Run("Within and Load refuse an .envrc "+name, func(t *testing.T) {
			t.Parallel()
			s, dir := newDirenv(t), folder(t, envrc+"touch ran\n")
			spoil(t, s, dir)

			_, err := s.program.Within(t.Context(), dir, printing)

			loaded := s.program.Load(t.Context(), dir)

			require.ErrorContains(t, err, "run 'direnv allow' in "+dir, "expected what to do from Within")
			require.ErrorContains(t, loaded, "run 'direnv allow' in "+dir, "expected what to do from Load")
			require.NoFileExists(t, filepath.Join(dir, "ran"), "expected nothing of the .envrc run")
		})
	}
}

func TestProgramWithTheStandInDirenv(t *testing.T) {
	t.Parallel()
	testProgram(t, func(t *testing.T) subject {
		t.Helper()
		return subject{
			program: direnv.Program{Path: testsetup.LinkStandInDirenv(t, t.TempDir())},
			allow: func(t *testing.T, dir string) {
				t.Helper()
				text, err := os.ReadFile(filepath.Join(dir, ".envrc"))
				require.NoError(t, err, "setup: read the .envrc")
				require.NoError(t, os.WriteFile(filepath.Join(dir, ".envrc.allowed"), text, 0o600), "setup: allow")
			},
			deny: func(t *testing.T, dir string) {
				t.Helper()
				require.NoError(t, os.WriteFile(filepath.Join(dir, ".envrc.denied"), nil, 0o600), "setup: deny")
			},
		}
	})
}

// realDirenv is the installed direnv, with its config and its allowed list in a
// folder of the case's own, so that it reaches none of the owner's.
func realDirenv(t *testing.T) subject {
	t.Helper()
	installed, err := exec.LookPath("direnv")
	require.NoError(t, err, "expected an installed direnv")
	dir := t.TempDir()
	wrapper := filepath.Join(dir, "direnv")
	testsetup.WriteScript(t, wrapper, "#!/bin/sh\nexec env -i ${BASH_ENV:+\"BASH_ENV=$BASH_ENV\"} ${_nix_direnv_allow_fallback:+\"_nix_direnv_allow_fallback=$_nix_direnv_allow_fallback\"} PATH=\""+os.Getenv("PATH")+"\" HOME=\""+dir+
		"\" DIRENV_CONFIG=\""+filepath.Join(dir, "config")+"\" XDG_DATA_HOME=\""+filepath.Join(dir, "data")+"\" \""+installed+"\" \"$@\"\n")
	tell := func(word string) func(*testing.T, string) {
		return func(t *testing.T, in string) {
			t.Helper()
			out, err := exec.CommandContext(t.Context(), wrapper, word, in).CombinedOutput()
			require.NoError(t, err, "setup: direnv %s: %s", word, out)
		}
	}
	return subject{program: direnv.Program{Path: wrapper}, allow: tell("allow"), deny: tell("deny")}
}

func TestProgramWithARealDirenv(t *testing.T) {
	t.Parallel()
	testProgram(t, realDirenv)
}

func TestProgram_says_why_direnv_could_not_check(t *testing.T) {
	t.Parallel()
	at := t.TempDir()
	program := direnv.Program{Path: testsetup.LinkStandInDirenv(t, at)}
	testsetup.WriteFile(t, filepath.Join(at, "fail-status"), "no good")
	dir := folder(t, envrc)

	_, err := program.Within(t.Context(), dir, printing)

	require.ErrorContains(t, err, "direnv cannot check "+dir+": no good", "expected why")
}
