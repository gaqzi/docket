// The sessions folder as the scan of the units finds it unreadable, which the
// look for gone sessions, reading it again right after, must neither hide nor
// overtake.

package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// sessionInProject makes a project with a running session and a working unit,
// which the first load of a board logs, so that docket remembers the project. It
// returns the folder of the project and the record of the unit.
func sessionInProject(t *testing.T, sessions string) (cwd, record string) {
	t.Helper()
	cwd = t.TempDir()
	liveSession(t, sessions, cwd)
	record = filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, record, unitRecord("dk-9", cwd, "standing: working\n"))
	return cwd, record
}

// The folder can be read again once the scan has logged the unit's new status,
// so only the scan's own read saw it locked.
func TestServer_names_a_sessions_folder_only_the_scan_of_the_units_found_unreadable(t *testing.T) {
	t.Parallel()
	sessions, stderr, clk := t.TempDir(), &syncBuffer{}, &testClock{}
	cwd, record := sessionInProject(t, sessions)
	srv, fl := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	writeRecord(t, record, unitRecord("dk-9", cwd, "standing: done\n"))
	lockFolder(t, sessions)
	fl.onAppend = func() {
		if err := os.Chmod(sessions, 0o755); err != nil {
			t.Errorf("expected %s to be unlocked: %v", sessions, err)
		}
	}
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	require.Equal(t, "cannot read folder "+sessions+": permission denied\n", stderr.String(), "expected the folder named")
}

func TestServer_names_the_sessions_folder_before_the_other_folders_it_cannot_read(t *testing.T) {
	t.Parallel()
	sessions, stderr, clk := t.TempDir(), &syncBuffer{}, &testClock{}
	cwd, _ := sessionInProject(t, sessions)
	srv, _ := startClocked(t, clk, sessions, stderr)
	boardUnits(t, srv)
	worktrees := filepath.Join(cwd, ".claude/worktrees")
	lockFolder(t, worktrees)
	lockFolder(t, sessions)
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	want := "cannot read folder " + sessions + ": permission denied\ncannot read folder " + worktrees + ": permission denied\n"
	require.Equal(t, want, stderr.String(), "expected the sessions folder named first")
}
