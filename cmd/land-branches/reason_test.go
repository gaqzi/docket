package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGitWith_says_why_a_git_that_cannot_be_started_failed(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := gitWith(t.Context(), []string{})("/owner/shop", "rev-parse", "HEAD")

	require.Error(t, err, "expected git to fail with none on PATH")
	require.Contains(t, lastLine(err.Error()), "executable file not found", "expected the reason last")
	require.NotErrorIs(t, err, errStatusOne, "expected no status of a git that did not run")
}

// git's words are read to tell a folder that is in no repository, so a locale
// of the caller's must not translate them.
func TestGitWith_has_git_answer_in_English_in_a_caller_s_locale(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "LANGUAGE=de"}

	got, err := gitWith(t.Context(), env)(t.TempDir(), "-c", "alias.language=!printenv LANGUAGE", "language")

	require.NoError(t, err, "expected the alias to run")
	require.Equal(t, "en\n", string(got), "expected git's LANGUAGE")
}

func TestGitReason_picks_the_line_that_says_why(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stderr string
		stdout string
		want   string
	}{
		{name: "an error line below others", stderr: "Rebasing (1/2)\nerror: could not apply 1234\nhint: resolve it\n", stdout: "", want: "error: could not apply 1234"},
		{name: "a fatal line below others", stderr: "warning: an error: mentioned\nfatal: not a git repository\n", stdout: "", want: "fatal: not a git repository"},
		{name: "stderr before stdout", stderr: "fatal: from stderr\n", stdout: "error: from stdout\n", want: "fatal: from stderr"},
		{name: "stdout when stderr has neither", stderr: "hint: try again\n", stdout: "error: from stdout\n", want: "error: from stdout"},
		{name: "the first line that is not blank when none has either", stderr: "\n  \nAborting\nhint: try again\n", stdout: "", want: "Aborting"},
		{name: "a line of stdout when stderr is empty", stderr: "", stdout: "CONFLICT in fonts.txt\n", want: "CONFLICT in fonts.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := gitReason(tc.stderr, tc.stdout)

			require.Equal(t, tc.want, got, "expected git's reason")
		})
	}
}

// The alias stands for a git that fails with the lines of SAYS on stderr.
func TestGitWith_knows_a_folder_in_no_repository_by_how_the_reason_begins(t *testing.T) {
	for _, tc := range []struct {
		name string
		says string
		want bool
	}{
		{name: "the reason begins with git's words, below another line", says: "warning: x\nfatal: not a git repository (or any of the parent directories): .git", want: true},
		{name: "the reason holds them further on", says: "fatal: cannot change to '/w/not a git repository': No such file or directory", want: false},
		{name: "only a line after the reason begins with them", says: "fatal: bad config\nfatal: not a git repository", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1", "SAYS=" + tc.says}

			_, err := gitWith(t.Context(), env)(t.TempDir(), "-c", `alias.stop=!printf '%s\n' "$SAYS" >&2; exit 128`, "stop")

			require.Error(t, err, "expected the alias to fail")
			require.Equal(t, tc.want, errors.Is(err, errNotRepository), "expected whether %v says there is no repository", err)
		})
	}
}

func TestGitWith_names_the_git_command_that_failed_past_an_option_before_it(t *testing.T) {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}

	_, err := gitWith(t.Context(), env)(t.TempDir(), "--attr-source=HEAD", "merge-tree", "--write-tree", "main", "fonts")

	require.ErrorIs(t, err, errNotRepository, "expected git to find no repository")
	first, _, _ := strings.Cut(err.Error(), "\n")
	require.Equal(t, "git merge-tree failed:", first, "expected the command named")
}

// git ends with status 1 to say no, as merge-tree does at a conflict, and with
// another when it could not tell.
func TestGitWith_knows_a_git_that_ended_with_status_1(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alias string // the git command that fails
		want  bool
	}{
		{name: "status 1", alias: `alias.stop=!echo 'error: no' >&2; exit 1`, want: true},
		{name: "status 128", alias: `alias.stop=!echo 'error: no' >&2; exit 128`, want: false},
		{name: "status 129", alias: `alias.stop=!echo 'error: no' >&2; exit 129`, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}

			_, err := gitWith(t.Context(), env)(t.TempDir(), "-c", tc.alias, "stop")

			require.Error(t, err, "expected the alias to fail")
			require.Equal(t, tc.want, errors.Is(err, errStatusOne), "expected whether %v says git ended with status 1", err)
			require.Equal(t, "error: no", lastLine(err.Error()), "expected git's reason still last")
		})
	}
}
