// What a scan skips: the folders and files it cannot read, the pipes it must
// not open and the files over its cap, that it prints nothing about them, and
// which folders it, and HasRecord, hand back as unread. scan_test.go holds the
// symlinks, and the records over the cap; internal/sessionfile holds what the
// other reads of the sessions folder hand back.

package work_test

import (
	"cmp"
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"docket/internal/testsetup"
	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

// makeFIFO makes a FIFO at path with a writer waiting at it, and returns a
// channel that is closed once anything has opened the FIFO for reading.
func makeFIFO(t *testing.T, path string) <-chan struct{} {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755), "setup: make the folder of %s", path)
	require.NoError(t, syscall.Mkfifo(path, 0o644), "setup: make a FIFO")
	opened := make(chan struct{})
	var writing sync.WaitGroup
	writing.Go(func() {
		w, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			t.Errorf("expected to open the FIFO for writing, got %v", err)
			return
		}
		close(opened)
		if err := w.Close(); err != nil {
			t.Errorf("expected to close the FIFO, got %v", err)
		}
	})
	t.Cleanup(func() {
		// A reader held open lets a writer that is still waiting go on.
		r, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		require.NoError(t, err, "cleanup: open the FIFO for reading")
		writing.Wait()
		require.NoError(t, r.Close(), "cleanup: close the FIFO")
	})
	return opened
}

// opensWhileScanning scans the sessions of sessionsDir again and again, so an
// open is seen even if the writer was not yet waiting at the first scan, and
// reports whether opened was closed. It scans in the background so a scan that
// never returns fails the test instead of hanging it. It waits on a context, not
// on time.After: a timer that fires there reads time.Local on its own, and other
// tests of this package set time.Local.
func opensWhileScanning(t *testing.T, sessionsDir string, opened <-chan struct{}) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	var scanning sync.WaitGroup
	done := make(chan bool, 1)
	scanning.Go(func() { done <- openedByScans(sessionsDir, opened) })
	select {
	case got := <-done:
		scanning.Wait()
		return got
	case <-ctx.Done():
		require.FailNow(t, "expected the scans to return promptly, but one was still reading")
		return false
	}
}

// openedByScans scans up to 2000 times and reports whether opened was closed.
func openedByScans(sessionsDir string, opened <-chan struct{}) bool {
	for range 2000 {
		work.ScanLocated(sessionsDir)
		select {
		case <-opened:
			return true
		default:
		}
	}
	return false
}

// printedBy runs run with stdout, stderr and the standard logger turned to a
// file, and returns what was written to them.
func printedBy(t *testing.T, run func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "printed")
	require.NoError(t, err, "setup: make a file for what is printed")
	stdout, stderr, logged := os.Stdout, os.Stderr, log.Writer()
	restore := func() {
		os.Stdout, os.Stderr = stdout, stderr
		log.SetOutput(logged)
	}
	t.Cleanup(restore)
	os.Stdout, os.Stderr = f, f
	log.SetOutput(f)

	run()
	restore()

	require.NoError(t, f.Close(), "setup: close the file of what was printed")
	printed, err := os.ReadFile(f.Name())
	require.NoError(t, err, "setup: read what was printed")
	return string(printed)
}

func TestScanLocated_hands_back_every_folder_it_cannot_list_of_every_project(t *testing.T) {
	sessions, cwd, remembered := t.TempDir(), t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFiles(t, cwd, map[string]string{
		".claude/worktrees/w/file":  "x",
		".dispatch/a/work-status/f": "x",
		".dispatch/b/work-status/f": "x",
	})
	testsetup.WriteFile(t, filepath.Join(remembered, ".claude/worktrees/w/.dispatch/c/work-status/f"), "x")
	testsetup.MakeUnreadable(t, filepath.Join(cwd, ".claude/worktrees"))
	testsetup.MakeUnreadable(t, filepath.Join(cwd, ".dispatch/a/work-status"))
	testsetup.MakeUnreadable(t, filepath.Join(cwd, ".dispatch/b"))
	testsetup.MakeUnreadable(t, filepath.Join(remembered, ".claude/worktrees/w/.dispatch"))

	_, _, _, _, got := work.ScanLocated(sessions, remembered)

	want := []testsetup.UnreadFolder{
		{Path: filepath.Join(cwd, ".claude/worktrees"), Err: syscall.EACCES},
		{Path: filepath.Join(cwd, ".dispatch/a/work-status"), Err: syscall.EACCES},
		{Path: filepath.Join(cwd, ".dispatch/b/work-status"), Err: syscall.EACCES},
		{Path: filepath.Join(remembered, ".claude/worktrees/w/.dispatch"), Err: syscall.EACCES},
	}
	slices.SortFunc(want, func(a, b testsetup.UnreadFolder) int { return cmp.Compare(a.Path, b.Path) })
	require.Equal(t, want, testsetup.Unread(got), "expected each folder that could not be listed")
}

func TestScanLocated_hands_back_a_folder_it_cannot_list_for_another_reason_than_permission(t *testing.T) {
	project := t.TempDir()
	dispatch := filepath.Join(project, ".dispatch")
	require.NoError(t, os.Symlink(dispatch, dispatch), "setup: link .dispatch to itself")

	_, _, _, _, got := work.ScanLocated(t.TempDir(), project)

	require.Equal(t, []testsetup.UnreadFolder{{Path: dispatch, Err: syscall.ELOOP}}, testsetup.Unread(got), "expected the looping .dispatch handed back")
}

func TestScanLocated_hands_nothing_back_for_what_a_project_does_not_have(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{"neither .claude nor .dispatch", map[string]string{"notes.txt": "x"}},
		{"a run with no work-status", map[string]string{".dispatch/run2/notes.txt": "x"}},
		{"a regular file in .dispatch", map[string]string{".dispatch/notes.md": "x"}},
		{"a regular file named .dispatch", map[string]string{".dispatch": "x"}},
		{"a regular file named .claude", map[string]string{".claude": "x"}},
		{"a regular file named work-status", map[string]string{".dispatch/run2/work-status": "x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			project := t.TempDir()
			testsetup.WriteFiles(t, project, c.files)

			_, _, _, _, got := work.ScanLocated(t.TempDir(), project)

			require.Empty(t, got, "expected nothing handed back for %s", c.name)
		})
	}
}

func TestHasRecord_hands_back_a_folder_it_cannot_list_beside_its_answer(t *testing.T) {
	cases := []struct {
		name string
		unit string
		want bool
	}{
		{"a record outside the folder", "dk-2", true},
		{"a record only inside the folder", "dk-1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			project := t.TempDir()
			testsetup.WriteFiles(t, project, map[string]string{
				".dispatch/a/work-status/dk-1": "x",
				".dispatch/b/work-status/dk-2": "x",
			})
			locked := filepath.Join(project, ".dispatch/a/work-status")
			testsetup.MakeUnreadable(t, locked)

			got, unreadable := work.HasRecord(project, c.unit)

			require.Equal(t, c.want, got, "expected HasRecord of %s", c.name)
			require.Equal(t, []testsetup.UnreadFolder{{Path: locked, Err: syscall.EACCES}}, testsetup.Unread(unreadable), "expected the unreadable folder handed back")
		})
	}
}

func TestScan_prints_nothing_about_what_it_cannot_read(t *testing.T) {
	cases := []struct {
		name   string
		locked string
	}{
		{"the sessions folder", "sessions"},
		{"a session file", "sessions/0.json"},
		{"the worktrees folder", "cwd/.claude/worktrees"},
		{"a work-status folder", "cwd/.dispatch/a/work-status"},
		{"a record", "cwd/.dispatch/a/work-status/dk-1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := t.TempDir()
			sessions, cwd := filepath.Join(base, "sessions"), filepath.Join(base, "cwd")
			session(t, sessions, os.Getpid(), cwd)
			testsetup.WriteFiles(t, base, map[string]string{
				"sessions/0.json":                  `{"sessionId":"s-0","cwd":"` + cwd + `"}`,
				"cwd/.claude/worktrees/w/file":     "x",
				"cwd/.dispatch/a/work-status/dk-1": record("working", "/p/docket", "T", "s"),
			})
			testsetup.MakeUnreadable(t, filepath.Join(base, c.locked))

			got := printedBy(t, func() { work.ScanLocated(sessions) })

			require.Empty(t, got, "expected nothing printed about %s that cannot be read", c.name)
		})
	}
}

func TestScan_reads_no_more_of_a_file_than_its_cap(t *testing.T) {
	sessions := t.TempDir()
	huge := filepath.Join(sessions, "1.json")
	testsetup.WriteFile(t, huge, "")
	require.NoError(t, os.Truncate(huge, 64<<20), "setup: make a sparse file of 64 MiB")
	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)
	work.ScanLocated(sessions)
	runtime.ReadMemStats(&after)

	require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(8<<20), "expected the scan of a 64 MiB file to allocate under 8 MiB")
}

func TestScan_skips_a_folder_it_cannot_read_and_lists_the_rest(t *testing.T) {
	cases := []struct {
		name   string
		locked string
		hidden string
		kept   string
	}{
		{"a work-status folder", ".dispatch/a/work-status", ".dispatch/a/work-status/dk-1", ".dispatch/b/work-status/dk-2"},
		{"a .dispatch folder", ".dispatch", ".dispatch/a/work-status/dk-1", ".claude/worktrees/w/.dispatch/b/work-status/dk-2"},
		{"the worktrees folder", ".claude/worktrees", ".claude/worktrees/w/.dispatch/a/work-status/dk-1", ".dispatch/b/work-status/dk-2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions, cwd := t.TempDir(), t.TempDir()
			session(t, sessions, os.Getpid(), cwd)
			testsetup.WriteFiles(t, cwd, map[string]string{
				c.hidden: record("working", "/p/docket", "Hidden", "x"),
				c.kept:   record("working", "/p/docket", "Kept", "x"),
			})
			testsetup.MakeUnreadable(t, filepath.Join(cwd, c.locked))

			located, stats, _, _, unreadable := work.ScanLocated(sessions)

			require.Equal(t, []string{"dk-2"}, unitNames(work.UnitsOf(located)), "expected only the record outside the unreadable folder")
			require.Equal(t, work.ScanStats{SessionFiles: 1, Dirs: 1, Records: 1}, stats, "expected only what was read to be counted")
			require.Equal(t, []testsetup.UnreadFolder{{Path: filepath.Join(cwd, c.locked), Err: syscall.EACCES}}, testsetup.Unread(unreadable), "expected the unreadable folder handed back")
		})
	}
}

func TestScan_skips_a_sessions_folder_it_cannot_read_and_lists_a_remembered_project(t *testing.T) {
	sessions, project := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), t.TempDir())
	testsetup.WriteFile(t, filepath.Join(project, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Kept", "x"))
	testsetup.MakeUnreadable(t, sessions)

	got := scan(sessions, project)

	require.Equal(t, []string{"dk-1"}, unitNames(got), "expected the remembered project's unit")
}

func TestScan_skips_a_record_it_cannot_read_and_lists_the_rest(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	locked := filepath.Join(cwd, ".dispatch/a/work-status/dk-1")
	testsetup.WriteFile(t, locked, record("working", "/p/docket", "Locked", "x"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Kept", "x"))
	testsetup.MakeUnreadable(t, locked)

	located, stats, _, _, unreadable := work.ScanLocated(sessions)

	require.Equal(t, []string{"dk-2"}, unitNames(work.UnitsOf(located)), "expected only the readable record")
	require.Equal(t, 1, stats.Records, "expected only the readable record to be counted")
	require.Empty(t, unreadable, "expected no folder handed back for a record that cannot be read")
}

func TestScan_skips_a_session_file_it_cannot_read_and_goes_on_to_the_next(t *testing.T) {
	sessions, hidden, cwd := t.TempDir(), t.TempDir(), t.TempDir()
	locked := filepath.Join(sessions, "0.json")
	testsetup.WriteFile(t, locked, `{"sessionId":"s-0","cwd":"`+hidden+`"}`)
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(hidden, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Hidden", "x"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Kept", "x"))
	testsetup.MakeUnreadable(t, locked)

	located, stats, _, _, unreadable := work.ScanLocated(sessions)

	require.Equal(t, []string{"dk-2"}, unitNames(work.UnitsOf(located)), "expected only the unit of the readable session")
	require.Equal(t, 1, stats.SessionFiles, "expected only the readable session file to be counted")
	require.Empty(t, unreadable, "expected no folder handed back for a session file that cannot be read")
}

func TestScan_does_not_open_a_FIFO_that_stands_where_a_file_is_read(t *testing.T) {
	cases := []struct {
		name string
		fifo string
	}{
		{"as a record", "cwd/.dispatch/a/work-status/dk-1"},
		{"as a session file", "sessions/0.json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := t.TempDir()
			sessions, cwd := filepath.Join(base, "sessions"), filepath.Join(base, "cwd")
			session(t, sessions, os.Getpid(), cwd)
			testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Kept", "x"))
			opened := makeFIFO(t, filepath.Join(base, c.fifo))

			require.False(t, opensWhileScanning(t, sessions, opened), "expected the scan not to open the FIFO")
		})
	}
}

func TestScan_reads_a_session_file_of_exactly_64_KiB(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	testsetup.WriteFile(t, filepath.Join(sessions, "1.json"), paddedSession(cwd, testsetup.ReadCap))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "T", "s"))

	got := scan(sessions)

	require.Equal(t, []string{"dk-1"}, unitNames(got), "expected the session's cwd to be scanned")
}
