package testsetup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// LinkStandInRex links the stand-in rex, internal/server/testdata/rex, into
// dir, where it records its calls, and returns the link. It is a symlink to the
// committed script: executing a file the test has just written can fail with
// "text file busy" while parallel tests fork.
func LinkStandInRex(tb testing.TB, dir string) string {
	tb.Helper()
	// From this file, as tests run in their own package's directory.
	_, here, _, ok := runtime.Caller(0)
	require.True(tb, ok, "expected the path of this file")
	rex := filepath.Join(dir, "rex")
	require.NoError(tb, os.Symlink(filepath.Join(filepath.Dir(here), "..", "server", "testdata", "rex"), rex), "expected to link the stand-in rex")
	return rex
}

// DocketArgs are the arguments a test starts docket with: -sessions and
// -workspace temp folders and -rex the stand-in rex, so that docket reaches none
// of the owner's, then flags, which come last so that they win.
func DocketArgs(tb testing.TB, flags ...string) []string {
	tb.Helper()
	rex := LinkStandInRex(tb, tb.TempDir())
	return append([]string{"-sessions", tb.TempDir(), "-workspace", tb.TempDir(), "-rex", rex}, flags...)
}

// LinkStandInDirenv links the stand-in direnv,
// internal/server/testdata/direnv, into dir and returns the link.
func LinkStandInDirenv(tb testing.TB, dir string) string {
	tb.Helper()
	_, here, _, ok := runtime.Caller(0)
	require.True(tb, ok, "expected the path of this file")
	direnv := filepath.Join(dir, "direnv")
	require.NoError(tb, os.Symlink(filepath.Join(filepath.Dir(here), "..", "server", "testdata", "direnv"), direnv), "expected to link the stand-in direnv")
	return direnv
}
