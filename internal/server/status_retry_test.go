// What docket holds as last written of a unit when a line about it, or about
// another, could not be written.

package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

func TestServer_logs_a_status_it_could_not_write_at_the_next_look(t *testing.T) {
	t.Parallel()
	sessions, cwd, clk := t.TempDir(), t.TempDir(), &testClock{}
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-9"), unitRecord("dk-9", "/p/docket", "standing: working\n"))
	srv, fl := startClocked(t, clk, sessions, &syncBuffer{})
	fl.fail = true
	boardUnits(t, srv)
	fl.fail = false
	clk.advance(pastScanAge)

	boardUnits(t, srv)

	want := []statusLine{{"s-live", map[string]string{"unit": "dk-9", "project": "/p/docket", "standing": "working"}}}
	require.Equal(t, want, statusLines(t, fl.Log), "expected the status logged at the second look")
}

// The new log file logs that dk-1 left and then cannot log that dk-2 did, so
// docket goes on holding the status it last wrote of each. This is today's
// behaviour, kept through the move and not a wanted rule: units.json lacks the
// returned unit until its standing changes (dk-saep).
func TestServer_logs_no_status_for_a_unit_that_returns_after_a_new_log_file_failed_to_log_all_that_left(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	first := filepath.Join(cwd, ".dispatch/run1/work-status/dk-1")
	second := filepath.Join(cwd, ".dispatch/run1/work-status/dk-2")
	writeRecord(t, first, unitRecord("dk-1", cwd, "standing: working\n"))
	writeRecord(t, second, unitRecord("dk-2", cwd, "standing: working\n"))
	e := freshDaily(t, server.WithSessionsDir(sessions), server.WithStderr(&syncBuffer{}))
	e.board()
	require.NoError(t, os.Remove(first), "setup: remove the record of dk-1")
	require.NoError(t, os.Remove(second), "setup: remove the record of dk-2")
	e.clock.advance(pastScanAge)
	e.board()
	e.log.onAppend = func() {
		lines := e.log.Lines()
		e.log.fail = lines[len(lines)-1].Action == "unit.left"
	}
	e.startNewFile()
	e.log.fail, e.log.onAppend = false, nil
	before := e.fileActions()
	require.Equal(t, []string{"log.opened", "unit.left"}, before, "setup: expected only the first unit logged as left")
	writeRecord(t, first, unitRecord("dk-1", cwd, "standing: working\n"))
	e.clock.advance(pastScanAge)

	got := e.board()

	require.Contains(t, got.body, `"unit":"dk-1"`, "expected the returned unit on the board")
	require.Equal(t, before, e.fileActions(), "expected no status line for the returned unit")
}
