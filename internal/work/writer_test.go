// The cases for the records bjornstack's writer makes are here and not in
// scan_test.go, which writes records by hand: they show that the scan reads the
// writer's own output and its temp files. Six standings are six rows of one
// table, and the temp file and worktree path are one test each.

package work_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"docket/internal/testsetup"
	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

// The files in testdata/bjornstack-ee4d3d2 were produced by write-record at
// bjornstack commit ee4d3d2 and saved unchanged; a record cannot hold a
// comment, so it is said here. They hold session pid 4242 and session
// 1a2b3c4d, which captured replaces with this test process's.

func captured(t *testing.T, unit string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "bjornstack-ee4d3d2", unit))
	require.NoError(t, err, "setup: read the captured record")
	return string(data)
}

func capturedLive(t *testing.T, unit string) string {
	t.Helper()
	pid := strconv.Itoa(os.Getpid())
	text := strings.ReplaceAll(captured(t, unit), "session pid: 4242\n", "session pid: "+pid+"\n")
	return strings.ReplaceAll(text, "1a2b3c4d", "s-"+pid)
}

func capturedOfDeadPID(t *testing.T, unit string) string {
	t.Helper()
	return strings.ReplaceAll(captured(t, unit), "session pid: 4242\n", "session pid: "+strconv.Itoa(testsetup.DeadPID(t))+"\n")
}

func handWritten(fields string) string {
	return "version: 1\nproject: /p/proj\n" + fields + liveSessionFields()
}

func scanAt(t *testing.T, path, text string) []work.Unit {
	t.Helper()
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, path), text)
	return scanned(sessions)
}

func TestScan_reads_a_record_the_writer_made_as_it_reads_the_same_values_written_by_hand(t *testing.T) {
	zone := time.Local
	time.Local = time.FixedZone("far", -8*3600)
	t.Cleanup(func() { time.Local = zone })
	for _, c := range []struct {
		unit string
		hand string
		want work.Unit
	}{
		{"w-1", "standing: working\ntitle: Style guide\nstep: review round 2\n",
			work.Unit{Unit: "w-1", Project: "proj", Title: "Style guide", Standing: "working", Step: "review round 2"}},
		{"b-human", "standing: blocked\ntitle: Pick a name: v2\nwaiting on: human\nwhy: pick a name\n",
			work.Unit{Unit: "b-human", Project: "proj", Title: "Pick a name: v2", Standing: "blocked", WaitingOn: "human", Why: "pick a name"}},
		{"b-time", "standing: blocked\ntitle: Wait for CI\nwaiting on: 2026-12-18T14:45:00+01:00\nwhy: rate limit resets\n",
			work.Unit{Unit: "b-time", Project: "proj", Title: "Wait for CI", Standing: "blocked", WaitingOn: "2026-12-18T14:45:00+01:00", Until: "14:45", Why: "rate limit resets"}},
		{"d-1", "standing: done\ntitle: Ready\nland: feature bs-x\nbranch: kept-feature\n",
			work.Unit{Unit: "d-1", Project: "proj", Title: "Ready", Standing: "done", Branch: "kept-feature", Land: "feature bs-x"}},
		{"l-1", "standing: landed\ntitle: Landed\nleftover: gone-feature on main\nleftover: kept-feature not on main\n",
			work.Unit{Unit: "l-1", Project: "proj", Title: "Landed", Standing: "landed", Leftovers: []string{"kept-feature not on main"}}},
		{"l-0", "standing: landed\ntitle: Clean\n",
			work.Unit{Unit: "l-0", Project: "proj", Title: "Clean", Standing: "landed"}},
	} {
		t.Run(c.unit, func(t *testing.T) {
			path := ".dispatch/dk-9-x/work-status/" + c.unit

			got := scanAt(t, path, capturedLive(t, c.unit))
			byHand := scanAt(t, path, handWritten(c.hand))

			require.Equal(t, []work.Unit{c.want}, byHand, "expected the hand-written record to give the wanted unit")
			require.Equal(t, byHand, got, "expected the writer's record to give what the same values written by hand give")
		})
	}
}

func TestScan_marks_a_unit_the_writer_made_stopped_when_no_live_session_holds_its_pid(t *testing.T) {
	for _, unit := range []string{"w-1", "b-human"} {
		t.Run(unit, func(t *testing.T) {
			got := scanAt(t, ".dispatch/dk-9-x/work-status/"+unit, capturedOfDeadPID(t, unit))

			require.Len(t, got, 1, "expected one stopped unit")
			require.True(t, got[0].Stopped, "expected the unit to be stopped")
		})
	}
}

func TestShown_drops_the_landed_unit_the_writer_made_with_no_leftover(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/l-0"), capturedLive(t, "l-0"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/l-1"), capturedLive(t, "l-1"))

	got := work.Shown(scanned(sessions))

	want := []work.Unit{{Unit: "l-1", Project: "proj", Title: "Landed", Standing: "landed", Leftovers: []string{"kept-feature not on main"}}}
	require.Equal(t, want, got, "expected only l-1")
}

func TestScan_does_not_take_the_writers_temp_file_for_a_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/w-1"), capturedLive(t, "w-1"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/.tmp-ab12cd34"), capturedLive(t, "w-1"))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "w-1", Project: "proj", Title: "Style guide", Standing: "working", Step: "review round 2"}}
	require.Equal(t, want, got, "expected the record and not its temp file")
}

func TestScan_finds_a_record_the_writer_made_at_a_worktree_path(t *testing.T) {
	got := scanAt(t, ".claude/worktrees/x/.dispatch/dk-9-x/work-status/w-1", capturedLive(t, "w-1"))

	want := []work.Unit{{Unit: "w-1", Project: "proj", Title: "Style guide", Standing: "working", Step: "review round 2"}}
	require.Equal(t, want, got, "expected the record at the worktree path")
}
