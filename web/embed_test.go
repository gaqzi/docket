package web_test

import (
	"io/fs"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/web"
)

func TestStyle_JoinsEveryFileInTheStyleFolder(t *testing.T) {
	style := os.DirFS("style")
	atTheTop, err := fs.Glob(style, "*.css")
	require.NoError(t, err, "expected to list the files at the top of web/style")
	files, err := fs.Glob(style, "*/*")
	require.NoError(t, err, "expected to list the files in the folders of web/style")

	require.Empty(t, atTheTop, "expected no file at the top of web/style: each belongs in the folder its module has, and in StyleNames")
	require.ElementsMatch(t, files, web.StyleNames, "expected StyleNames to list each file in the folders of web/style once")
}
