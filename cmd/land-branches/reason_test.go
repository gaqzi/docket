package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGitWith_says_why_a_git_that_cannot_be_started_failed(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := gitWith(t.Context(), []string{})("/owner/shop", "rev-parse", "HEAD")

	require.Error(t, err, "expected git to fail with none on PATH")
	require.Contains(t, lastLine(err.Error()), "executable file not found", "expected the reason last")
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
