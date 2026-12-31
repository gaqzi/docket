// The black-box test of the folders docket cannot read: one is named on stderr
// while the board lists what could be read. Which folders are named, how often
// and by which reads are tests of internal/work, internal/sessionfile and
// internal/server, so this file stays small.

package main_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDocket_names_a_folder_it_cannot_read_on_stderr_and_shows_the_rest(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	project := t.TempDir()
	d := startGroupDocket(t, prefixBd)
	pid := strconv.Itoa(os.Getpid())
	require.NoError(t, os.WriteFile(filepath.Join(d.sessions, pid+".json"),
		[]byte(`{"pid":`+pid+`,"sessionId":"s1","cwd":"`+project+`"}`), 0o600), "setup: write the session file")
	readable := filepath.Join(project, ".dispatch/run1/work-status")
	require.NoError(t, os.MkdirAll(readable, 0o700), "setup: make the work-status folder of run1")
	record := "version: 1\nstanding: working\nproject: " + project + "\ntitle: T\nstep: s\nsession: s1\nsession pid: " + pid + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(readable, "dk-9"), []byte(record), 0o600), "setup: write the record")
	locked := filepath.Join(project, ".dispatch/run2/work-status")
	require.NoError(t, os.MkdirAll(locked, 0o700), "setup: make the work-status folder of run2")
	require.NoError(t, os.Chmod(locked, 0), "setup: make run2's work-status unreadable")
	t.Cleanup(func() { require.NoError(t, os.Chmod(locked, 0o700), "cleanup: restore run2's work-status") })

	board := get(t, d.base+"/api/snapshot")
	stderr := d.stopCleanly(t)

	require.Equal(t, http.StatusOK, board.status, "expected the board to be answered 200, got %q", board.body)
	var shown struct {
		Units []struct {
			Unit string `json:"unit"`
		} `json:"units"`
	}
	require.NoError(t, json.Unmarshal([]byte(board.body), &shown), "expected a board, got %q", board.body)
	require.Equal(t, []struct {
		Unit string `json:"unit"`
	}{{"dk-9"}}, shown.Units, "expected the board to list dk-9")
	require.Contains(t, strings.Split(stderr, "\n"), "cannot read folder "+locked+": permission denied", "expected stderr to name the folder")
}
