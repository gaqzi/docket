package work_test

import (
	"testing"

	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

func TestRunningSessions_returns_the_ids_the_session_files_name(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"10.json":    `{"sessionId":"s1","cwd":"/x/shop"}`,
		"11.json":    `{"sessionId":"s2","formerNames":[{"sessionId":"s3"},{"sessionId":"s4"}]}`,
		"12.json":    `not json`,
		"13.json":    `{"cwd":"/x/shop"}`,
		"readme.txt": `{"sessionId":"s5"}`,
	})

	got := work.RunningSessions(dir)

	require.Equal(t, map[string]bool{"s1": true, "s2": true, "s3": true, "s4": true}, got,
		"expected each id and former id of the session files")
}

func TestRunningSessions_is_empty_with_no_folder_to_read(t *testing.T) {
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"11.json": `{"sessionId":"s1"}`})
	// The folder "" must not be taken for the working directory.
	t.Chdir(folder)
	cases := []struct {
		name string
		dir  string
	}{
		{"no folder given", ""},
		{"a folder that is missing", folder + "/sessions"},
		{"a file in place of the folder", folder + "/11.json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := work.RunningSessions(c.dir)

			require.Empty(t, got, "expected no session of %q", c.dir)
		})
	}
}
