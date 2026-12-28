// A unit's name, which is the name of its record's file, on the stderr line
// about it.

package server_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_keeps_a_unit_name_with_a_control_character_on_one_line_when_its_status_cannot_be_logged(t *testing.T) {
	t.Parallel()
	sessions, cwd, stderr := t.TempDir(), t.TempDir(), &syncBuffer{}
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk\x1b[31m9"), unitRecord("dk-9", "/p/docket", "standing: working\n"))
	srv, fl := startWithSessionsAndStderr(t, sessions, stderr)
	fl.fail = true

	boardUnits(t, srv)

	want := `cannot log status of unit dk\x1b[31m9 in /p/docket: cannot write the log: disk full` + "\n"
	require.Equal(t, want, stderr.String(), "expected the unit's name escaped")
}
