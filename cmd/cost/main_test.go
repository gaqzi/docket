// The rules of the cost command are tested here and in args_test.go,
// beads_test.go and lines_test.go. Its black-box cases are in
// test/script/cost_test.go.

package main

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExitStatus_tells_the_kind_of_error(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "none", err: nil, want: 0},
		{name: "a mistake in the command line", err: usageError{msg: "unknown flag"}, want: 2},
		{name: "any other", err: errors.New("bd failed"), want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exitStatus(tt.err)

			require.Equal(t, tt.want, got, "expected the exit status of %v", tt.err)
		})
	}
}

func TestProjectsDir_is_in_Claude_Codes_folder(t *testing.T) {
	tests := []struct {
		name      string
		configDir string
		want      string
	}{
		{name: "the one CLAUDE_CONFIG_DIR names", configDir: "/srv/claude", want: "/srv/claude/projects"},
		{name: "in the home folder without one", configDir: "", want: "/home/u/.claude/projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", "/home/u")

			got, err := projectsDir(tt.configDir)

			require.NoError(t, err, "expected projectsDir to find a folder")
			require.Equal(t, tt.want, got, "expected the folder of the transcripts")
		})
	}
}
