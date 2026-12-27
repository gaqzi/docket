package web_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/web"
)

func TestStyle_JoinsEveryFileInTheStyleFolder(t *testing.T) {
	files := fileNames(t, "style")

	require.ElementsMatch(t, files, web.StyleNames, "expected StyleNames to list each file in web/style once")
}

func fileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err, "expected to read the folder %s", dir)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}
