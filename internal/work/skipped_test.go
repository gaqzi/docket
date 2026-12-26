// What a scan skips: the folders and files it cannot read, the pipes it must
// not open and the files over its cap, that it prints nothing about them, and
// which folders it, and the other reads of those folders, hand back as unread.
// scan_test.go holds the symlinks, and the records over the cap.

package work_test

import (
	"cmp"
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

// makeUnreadable takes every permission on path away for the rest of the test.
func makeUnreadable(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err, "setup: stat %s", path)
	require.NoError(t, os.Chmod(path, 0), "setup: make %s unreadable", path)
	t.Cleanup(func() { require.NoError(t, os.Chmod(path, info.Mode().Perm()), "cleanup: restore %s", path) })
}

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

// unreadFolder is a folder handed back as unread, with the system's error.
type unreadFolder struct {
	Path string
	Err  error
}

// unread lists what was handed back by path, each once, as a folder read twice
// may be handed back twice; nil when there is none.
func unread(handed []*fs.PathError) []unreadFolder {
	var folders []unreadFolder
	for _, e := range handed {
		folders = append(folders, unreadFolder{e.Path, e.Err})
	}
	slices.SortFunc(folders, func(a, b unreadFolder) int { return cmp.Compare(a.Path, b.Path) })
	return slices.Compact(folders)
}

// sessionsReader is one of the reads that lists the sessions folder.
type sessionsReader struct {
	name string
	read func(sessionsDir string) []*fs.PathError
}

func sessionsReaders() []sessionsReader {
	return []sessionsReader{
		{"ScanLocated", func(dir string) []*fs.PathError {
			_, _, _, _, unreadable := work.ScanLocated(dir)
			return unreadable
		}},
		{"ReadNames", func(dir string) []*fs.PathError {
			_, unreadable := work.ReadNames(dir)
			return unreadable
		}},
		{"SessionRunsIn", func(dir string) []*fs.PathError {
			_, unreadable := work.SessionRunsIn(dir, "s1", "/x/shop")
			return unreadable
		}},
		{"HeldSessions", func(dir string) []*fs.PathError {
			_, _, unreadable := work.HeldSessions(dir)
			return unreadable
		}},
	}
}

func TestEveryRead_of_the_sessions_folder_hands_it_back_when_it_cannot_list_it(t *testing.T) {
	for _, r := range sessionsReaders() {
		t.Run(r.name, func(t *testing.T) {
			sessions := t.TempDir()
			makeUnreadable(t, sessions)

			got := r.read(sessions)

			require.Equal(t, []unreadFolder{{sessions, syscall.EACCES}}, unread(got), "expected %s to hand back the sessions folder", r.name)
		})
	}
}

func TestEveryRead_of_the_sessions_folder_hands_nothing_back_where_there_is_no_folder(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{"a path that does not exist", "missing"},
		{"a regular file", "file"},
		{"a path under a regular file", "file/sessions"},
	}
	for _, r := range sessionsReaders() {
		for _, c := range cases {
			t.Run(r.name+" of "+c.name, func(t *testing.T) {
				base := t.TempDir()
				writeFile(t, filepath.Join(base, "file"), "x")

				got := r.read(filepath.Join(base, c.path))

				require.Empty(t, got, "expected %s to hand nothing back for %s", r.name, c.name)
			})
		}
	}
}

func TestScanLocated_hands_back_every_folder_it_cannot_list_of_every_project(t *testing.T) {
	sessions, cwd, remembered := t.TempDir(), t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFiles(t, cwd, map[string]string{
		".claude/worktrees/w/file":  "x",
		".dispatch/a/work-status/f": "x",
		".dispatch/b/work-status/f": "x",
	})
	writeFile(t, filepath.Join(remembered, ".claude/worktrees/w/.dispatch/c/work-status/f"), "x")
	makeUnreadable(t, filepath.Join(cwd, ".claude/worktrees"))
	makeUnreadable(t, filepath.Join(cwd, ".dispatch/a/work-status"))
	makeUnreadable(t, filepath.Join(cwd, ".dispatch/b"))
	makeUnreadable(t, filepath.Join(remembered, ".claude/worktrees/w/.dispatch"))

	_, _, _, _, got := work.ScanLocated(sessions, remembered)

	want := []unreadFolder{
		{filepath.Join(cwd, ".claude/worktrees"), syscall.EACCES},
		{filepath.Join(cwd, ".dispatch/a/work-status"), syscall.EACCES},
		{filepath.Join(cwd, ".dispatch/b/work-status"), syscall.EACCES},
		{filepath.Join(remembered, ".claude/worktrees/w/.dispatch"), syscall.EACCES},
	}
	slices.SortFunc(want, func(a, b unreadFolder) int { return cmp.Compare(a.Path, b.Path) })
	require.Equal(t, want, unread(got), "expected each folder that could not be listed")
}

func TestScanLocated_hands_back_a_folder_it_cannot_list_for_another_reason_than_permission(t *testing.T) {
	project := t.TempDir()
	dispatch := filepath.Join(project, ".dispatch")
	require.NoError(t, os.Symlink(dispatch, dispatch), "setup: link .dispatch to itself")

	_, _, _, _, got := work.ScanLocated(t.TempDir(), project)

	require.Equal(t, []unreadFolder{{dispatch, syscall.ELOOP}}, unread(got), "expected the looping .dispatch handed back")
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
			writeFiles(t, project, c.files)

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
			writeFiles(t, project, map[string]string{
				".dispatch/a/work-status/dk-1": "x",
				".dispatch/b/work-status/dk-2": "x",
			})
			locked := filepath.Join(project, ".dispatch/a/work-status")
			makeUnreadable(t, locked)

			got, unreadable := work.HasRecord(project, c.unit)

			require.Equal(t, c.want, got, "expected HasRecord of %s", c.name)
			require.Equal(t, []unreadFolder{{locked, syscall.EACCES}}, unread(unreadable), "expected the unreadable folder handed back")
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
			writeFiles(t, base, map[string]string{
				"sessions/0.json":                  `{"sessionId":"s-0","cwd":"` + cwd + `"}`,
				"cwd/.claude/worktrees/w/file":     "x",
				"cwd/.dispatch/a/work-status/dk-1": record("working", "/p/docket", "T", "s"),
			})
			makeUnreadable(t, filepath.Join(base, c.locked))

			got := printedBy(t, func() { work.ScanLocated(sessions) })

			require.Empty(t, got, "expected nothing printed about %s that cannot be read", c.name)
		})
	}
}

func TestScan_reads_no_more_of_a_file_than_its_cap(t *testing.T) {
	sessions := t.TempDir()
	huge := filepath.Join(sessions, "1.json")
	writeFile(t, huge, "")
	require.NoError(t, os.Truncate(huge, 64<<20), "setup: make a sparse file of 64 MiB")
	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)
	work.ScanLocated(sessions)
	runtime.ReadMemStats(&after)

	require.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(8<<20), "expected the scan of a 64 MiB file to allocate under 8 MiB")
}

func TestSessionRunsIn_goes_on_past_a_session_file_it_cannot_read(t *testing.T) {
	sessions := t.TempDir()
	writeFiles(t, sessions, map[string]string{
		"10.json": `{"sessionId":"s0","cwd":"/y"}`,
		"11.json": `{"sessionId":"s1","cwd":"/x/shop"}`,
	})
	makeUnreadable(t, filepath.Join(sessions, "10.json"))

	got, unreadable := work.SessionRunsIn(sessions, "s1", "/x/shop")

	require.True(t, got, "expected the readable 11.json to be found after the unreadable 10.json")
	require.Empty(t, unreadable, "expected no folder handed back for a file that cannot be read")
}

func TestSessionRunsIn_is_false_for_a_sessions_folder_it_cannot_read(t *testing.T) {
	sessions := t.TempDir()
	writeFile(t, filepath.Join(sessions, "11.json"), `{"sessionId":"s1","cwd":"/x/shop"}`)
	makeUnreadable(t, sessions)

	got, _ := work.SessionRunsIn(sessions, "s1", "/x/shop")

	require.False(t, got, "expected no session to be found in an unreadable sessions folder")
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
			writeFiles(t, cwd, map[string]string{
				c.hidden: record("working", "/p/docket", "Hidden", "x"),
				c.kept:   record("working", "/p/docket", "Kept", "x"),
			})
			makeUnreadable(t, filepath.Join(cwd, c.locked))

			located, stats, _, _, unreadable := work.ScanLocated(sessions)

			require.Equal(t, []string{"dk-2"}, unitNames(work.UnitsOf(located)), "expected only the record outside the unreadable folder")
			require.Equal(t, work.ScanStats{SessionFiles: 1, Dirs: 1, Records: 1}, stats, "expected only what was read to be counted")
			require.Equal(t, []unreadFolder{{filepath.Join(cwd, c.locked), syscall.EACCES}}, unread(unreadable), "expected the unreadable folder handed back")
		})
	}
}

func TestScan_skips_a_sessions_folder_it_cannot_read_and_lists_a_remembered_project(t *testing.T) {
	sessions, project := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), t.TempDir())
	writeFile(t, filepath.Join(project, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Kept", "x"))
	makeUnreadable(t, sessions)

	got := scan(sessions, project)

	require.Equal(t, []string{"dk-1"}, unitNames(got), "expected the remembered project's unit")
}

func TestScan_skips_a_record_it_cannot_read_and_lists_the_rest(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	locked := filepath.Join(cwd, ".dispatch/a/work-status/dk-1")
	writeFile(t, locked, record("working", "/p/docket", "Locked", "x"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Kept", "x"))
	makeUnreadable(t, locked)

	located, stats, _, _, unreadable := work.ScanLocated(sessions)

	require.Equal(t, []string{"dk-2"}, unitNames(work.UnitsOf(located)), "expected only the readable record")
	require.Equal(t, 1, stats.Records, "expected only the readable record to be counted")
	require.Empty(t, unreadable, "expected no folder handed back for a record that cannot be read")
}

func TestScan_skips_a_session_file_it_cannot_read_and_goes_on_to_the_next(t *testing.T) {
	sessions, hidden, cwd := t.TempDir(), t.TempDir(), t.TempDir()
	locked := filepath.Join(sessions, "0.json")
	writeFile(t, locked, `{"sessionId":"s-0","cwd":"`+hidden+`"}`)
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(hidden, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Hidden", "x"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Kept", "x"))
	makeUnreadable(t, locked)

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
			writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Kept", "x"))
			opened := makeFIFO(t, filepath.Join(base, c.fifo))

			require.False(t, opensWhileScanning(t, sessions, opened), "expected the scan not to open the FIFO")
		})
	}
}

func TestScan_reads_a_session_file_of_exactly_64_KiB(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(sessions, "1.json"), paddedSession(cwd, readCap))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "T", "s"))

	got := scan(sessions)

	require.Equal(t, []string{"dk-1"}, unitNames(got), "expected the session's cwd to be scanned")
}

func TestSessionRunsIn_reads_only_a_regular_session_file_of_at_most_64_KiB(t *testing.T) {
	const project = "/x/shop"
	pid := strconv.Itoa(os.Getpid())
	cases := []struct {
		name  string
		setup func(t *testing.T, path string)
		want  bool
	}{
		{"a file of exactly 64 KiB", func(t *testing.T, path string) {
			t.Helper()
			writeFile(t, path, sessionOfSize(pid, project, readCap))
		}, true},
		{"a file one byte over 64 KiB", func(t *testing.T, path string) {
			t.Helper()
			writeFile(t, path, sessionOfSize(pid, project, readCap+1))
		}, false},
		{"a symlink to a file that holds", func(t *testing.T, path string) {
			t.Helper()
			target := filepath.Join(t.TempDir(), "session")
			writeFile(t, target, sessionOfSize(pid, project, 200))
			require.NoError(t, os.Symlink(target, path), "setup: link the session file")
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions := t.TempDir()
			c.setup(t, filepath.Join(sessions, "11.json"))

			got, _ := work.SessionRunsIn(sessions, "s-"+pid, project)

			require.Equal(t, c.want, got, "expected SessionRunsIn with %s", c.name)
		})
	}
}

// sessionOfSize is a session file of size bytes for session s-<id> in cwd.
func sessionOfSize(id, cwd string, size int) string {
	head := `{"sessionId":"s-` + id + `","cwd":"` + cwd + `","pad":"`
	return head + strings.Repeat("x", size-len(head)-len(`"}`)) + `"}`
}
