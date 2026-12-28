// The order on stderr of the two kinds of line one scan of the units owes.

package server_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_writes_a_record_complaint_before_the_folder_the_same_scan_cannot_read(t *testing.T) {
	t.Parallel()
	sessions, cwd, stderr := t.TempDir(), t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, cwd)
	record := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	writeRecord(t, record, unitRecord("dk-9", cwd, "standing: working\nhigh tide\n"))
	worktrees := filepath.Join(cwd, ".claude/worktrees")
	lockFolder(t, worktrees)
	srv, _ := startWithSessionsAndStderr(t, sessions, stderr)

	boardUnits(t, srv)

	want := "work-status record " + record + ` line 5 has no colon: "high tide"` + "\n" +
		"cannot read folder " + worktrees + ": permission denied\n"
	require.Equal(t, want, stderr.String(), "expected the complaint before the folder")
}
