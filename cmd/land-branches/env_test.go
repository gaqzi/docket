package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScriptEnv_drops_every_git_variable_and_sets_CI(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  []string
		want []string
	}{
		{
			name: "git's variables among others",
			env:  []string{"PATH=/bin", "GIT_DIR=/elsewhere", "GIT_AUTHOR_NAME=Hook", "GIT_CONFIG_GLOBAL=/config", "GITHUB_TOKEN=x"},
			want: []string{"PATH=/bin", "GITHUB_TOKEN=x", "CI=1"},
		},
		{
			name: "a CI of the caller's",
			env:  []string{"CI=false", "PATH=/bin"},
			want: []string{"PATH=/bin", "CI=1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := scriptEnv(tc.env)

			require.ElementsMatch(t, tc.want, got, "expected the environment of script/test")
		})
	}
}

func TestOwnGitEnv_drops_only_what_points_git_at_another_repository(t *testing.T) {
	env := []string{
		"GIT_DIR=/a", "GIT_WORK_TREE=/b", "GIT_COMMON_DIR=/c", "GIT_INDEX_FILE=/d", "GIT_OBJECT_DIRECTORY=/e", "GIT_NAMESPACE=f", "GIT_ALTERNATE_OBJECT_DIRECTORIES=/g",
		"GIT_CONFIG_GLOBAL=/config", "GIT_AUTHOR_NAME=Hook", "CI=false", "PATH=/bin",
	}

	got := ownGitEnv(env)

	require.ElementsMatch(t, []string{"GIT_CONFIG_GLOBAL=/config", "GIT_AUTHOR_NAME=Hook", "CI=false", "PATH=/bin"}, got, "expected the rest of the environment")
}

func TestWithCeiling_puts_the_folder_first_in_the_caller_s_list(t *testing.T) {
	env := []string{"GIT_CEILING_DIRECTORIES=:/home", "PATH=/bin"}

	got := withCeiling(env, "/cache/land-branches")

	require.Equal(t, []string{"PATH=/bin", "GIT_CEILING_DIRECTORIES=/cache/land-branches::/home"}, got, "expected one list with the folder first")
}
