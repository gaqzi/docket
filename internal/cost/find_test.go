// Where the transcripts are found.

package cost_test

import (
	"testing"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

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

			got, err := cost.ProjectsDir(tt.configDir)

			require.NoError(t, err, "expected ProjectsDir to find a folder")
			require.Equal(t, tt.want, got, "expected the folder of the transcripts")
		})
	}
}
