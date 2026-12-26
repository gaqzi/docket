// Black-box budget: these are not new scenarios. Each test proves that one
// line the server writes to stderr reaches WithStderr, on a path no other
// test reaches: a report log that cannot be copied into its folder, and a
// unit status that cannot be logged. The line's wording is the rule.

package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_a_status_that_cannot_be_logged_is_written_to_the_stderr_option(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-9"),
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/do\x1b[31mcket\ntitle: Style guide\n"+liveRecord)
	stderr := &syncBuffer{}
	srv, fl := startWithSessionsAndStderr(t, sessions, stderr)
	fl.fail = true

	boardUnits(t, srv)

	require.Equal(t, `cannot log status of unit dk-9 in /p/do\x1b[31mcket: cannot write the log: disk full`+"\n", stderr.String(), "expected the status failure on the stderr option, its project escaped")
}

func TestServer_a_filed_report_whose_seq_cannot_be_written_into_its_folder_writes_the_failure_to_the_stderr_option(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startWithStderr(t, filepath.Join(t.TempDir(), "log.jsonl"), stderr)
	placed := filepath.Join(e.reports, "r1")
	e.log.onAppend = func() {
		if err := os.Chmod(placed, 0o500); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() {
		require.NoError(t, os.Chmod(placed, 0o700), "expected the report's folder to be writable again")
	})

	got := e.fileReport(text("look"), page(pageJSON))

	require.Equal(t, 200, got.status, "expected the report is filed despite the seq failing")
	require.Equal(t, "cannot write the seq of report r1: open "+filepath.Join(placed, "seq")+": permission denied\n", stderr.String(), "expected the seq failure on the stderr option")
}
