package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScriptTest_fails_the_check_at_any_end_but_status_0(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script string
		mode   os.FileMode
		runs   int
		reason string
	}{
		{name: "exits with status 2", script: "echo 'no checks ran'; exit 2", mode: 0o700, runs: 1, reason: "no checks ran"},
		{name: "is killed", script: "echo 'out of memory'; kill -KILL $$", mode: 0o700, runs: 1, reason: "out of memory"},
		{name: "may not be run", script: "exit 0", mode: 0o600, runs: 0, reason: "permission denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, logs := t.TempDir(), t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(tree, "script"), 0o700), "expected the script folder")
			require.NoError(t, os.WriteFile(filepath.Join(tree, "script", "test"), []byte("#!/bin/sh\n"+tc.script+"\n"), tc.mode), "expected script/test")

			got, err := scriptTest(t.Context(), []string{})(tree, logs)

			require.NoError(t, err, "expected a failed check to be no error")
			written, err := filepath.Glob(filepath.Join(logs, "*"))
			require.NoError(t, err, "expected the logs to be listed")
			require.Len(t, written, 1, "expected one log")
			require.Equal(t, verdict{passed: false, log: written[0], runs: tc.runs}, got, "expected a failed verdict")
			content, err := os.ReadFile(written[0])
			require.NoError(t, err, "expected the log to be read")
			require.Contains(t, string(content), tc.reason, "expected the reason in the log")
		})
	}
}

// The script is an awk program because a shell would correct PWD itself.
func TestScriptTest_gives_the_script_the_tree_as_PWD_and_no_OLDPWD(t *testing.T) {
	const script = `#!/usr/bin/env -S awk -f
BEGIN {
	print "PWD=" ENVIRON["PWD"]
	print "OLDPWD=" (("OLDPWD" in ENVIRON) ? ENVIRON["OLDPWD"] : "unset")
}
`
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{name: "the caller's env holds both", env: []string{"PWD=/owner/fonts", "OLDPWD=/owner/shop"}},
		{name: "the caller's env holds neither", env: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree, logs := t.TempDir(), t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(tree, "script"), 0o700), "expected the script folder")
			require.NoError(t, os.WriteFile(filepath.Join(tree, "script", "test"), []byte(script), 0o700), "expected script/test")
			env := append([]string{"PATH=" + os.Getenv("PATH")}, tc.env...)

			got, err := scriptTest(t.Context(), env)(tree, logs)

			require.NoError(t, err, "expected script/test to be run")
			content, err := os.ReadFile(got.log)
			require.NoError(t, err, "expected the log to be read")
			require.Equal(t, "PWD="+tree+"\nOLDPWD=unset\n", string(content), "expected the script's PWD and OLDPWD")
		})
	}
}
