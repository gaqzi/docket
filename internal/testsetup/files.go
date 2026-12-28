package testsetup

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// ReadCap is the largest file, in bytes, that smallfile.Read reads.
const ReadCap = 64 * 1024

// WriteFile writes text to the file at path, making its folder.
func WriteFile(tb testing.TB, path, text string) {
	tb.Helper()
	require.NoError(tb, os.MkdirAll(filepath.Dir(path), 0o755), "setup: make the folder of %s", path)
	require.NoError(tb, os.WriteFile(path, []byte(text), 0o644), "setup: write %s", path)
}

// WriteFiles writes each file of files, named by its path under root.
func WriteFiles(tb testing.TB, root string, files map[string]string) {
	tb.Helper()
	for path, text := range files {
		WriteFile(tb, filepath.Join(root, path), text)
	}
}

// SessionFile writes body as the session file of the process pid in dir.
func SessionFile(tb testing.TB, dir string, pid int, body string) {
	tb.Helper()
	WriteFile(tb, filepath.Join(dir, strconv.Itoa(pid)+".json"), body)
}

// MakeUnreadable takes every permission on path away for the rest of the test.
func MakeUnreadable(tb testing.TB, path string) {
	tb.Helper()
	info, err := os.Stat(path)
	require.NoError(tb, err, "setup: stat %s", path)
	require.NoError(tb, os.Chmod(path, 0), "setup: make %s unreadable", path)
	tb.Cleanup(func() { require.NoError(tb, os.Chmod(path, info.Mode().Perm()), "cleanup: restore %s", path) })
}
