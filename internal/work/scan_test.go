package work_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"docket/internal/sessionfile"
	"docket/internal/testsetup"
	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

func session(t *testing.T, dir string, pid int, cwd string) {
	t.Helper()
	testsetup.WriteFile(t, filepath.Join(dir, strconv.Itoa(pid)+".json"),
		`{"pid":`+strconv.Itoa(pid)+`,"sessionId":"s-`+strconv.Itoa(pid)+`","cwd":"`+cwd+`"}`)
}

// liveSessionFields name the session that session() writes for this test
// process, which runs.
func liveSessionFields() string {
	pid := strconv.Itoa(os.Getpid())
	return "session: s-" + pid + "\nsession pid: " + pid + "\n"
}

func record(standing, project, title, step string) string {
	return "version: 1\nstanding: " + standing + "\nproject: " + project + "\ntitle: " + title + "\nstep: " + step + "\n" + liveSessionFields()
}

func TestScan_finds_records_at_both_globbed_paths_and_names_the_unit_by_file_and_project_by_last_element(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".claude/worktrees/dk-9-x/.dispatch/dk-9-x/work-status/dk-9"),
		record("working", "/p/docket", "Style guide", "review round 2"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/majordomo-abc/work-status/worker-scan"),
		record("working", "/p/other", "Scan sessions", "reading"))

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "review round 2"},
		{Unit: "worker-scan", Project: "other", Title: "Scan sessions", Standing: "working", Step: "reading"},
	}
	require.Equal(t, want, got, "expected both records as units")
}

func TestScan_lists_a_record_with_a_line_without_a_colon_as_a_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-4"),
		"version: 1\ngarbage\nstanding: working\nproject: /p/docket\ntitle: Fourth\nstep: go\n"+liveSessionFields())

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-4", Project: "docket", Title: "Fourth", Standing: "working", Step: "go"}}
	require.Equal(t, want, got, "expected the record as a unit despite the stray line")
}

func TestScan_skips_a_bad_record_and_goes_on(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), "version: 2\nstanding: working\n")
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), "not a record at all")
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-3"), record("working", "/p/docket", "Third", "go"))
	testsetup.WriteFile(t, filepath.Join(sessions, "junk.json"), "{")

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-3", Project: "docket", Title: "Third", Standing: "working", Step: "go"}}
	require.Equal(t, want, got, "expected only the good record")
}

func TestScan_orders_by_standing_then_project_then_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	listed := func(standing, project string) string {
		return record(standing, project, "t", "s") + "leftover: x not on main\n"
	}
	testsetup.WriteFiles(t, filepath.Join(cwd, ".dispatch/l/work-status"), map[string]string{
		"u1": listed("landed", "/p/a"),
		"u2": listed("working", "/p/b"),
		"u3": listed("working", "/p/a"),
		"u5": listed("working", "/p/a"),
		"u4": listed("blocked", "/p/z"),
		"u6": listed("done", "/p/z"),
	})

	got := scanned(sessions)

	want := []string{"u6", "u4", "u3", "u5", "u2", "u1"}
	require.Equal(t, want, unitNames(got), "expected done, blocked, working, landed, then project, then unit")
}

func TestScan_of_a_missing_sessions_dir_finds_nothing(t *testing.T) {
	got := scanned(filepath.Join(t.TempDir(), "absent"))

	require.Empty(t, got, "expected no units")
}

func blocked(waitingOn, why string) string {
	return "version: 1\nstanding: blocked\nproject: /p/docket\ntitle: T\nstep: s\nwaiting on: " + waitingOn + "\nwhy: " + why + "\n" + liveSessionFields()
}

func TestScan_gives_a_blocked_record_its_waiting_on_until_and_why(t *testing.T) {
	zone := time.Local
	time.Local = time.FixedZone("far", -8*3600)
	t.Cleanup(func() { time.Local = zone })
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), blocked("human", "2 questions"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-7"), blocked("2026-12-18T14:30:00+01:00", "usage pause"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-6"), blocked("2026-12-18T14:30+01:00", "dispatch pause"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-5"),
		"version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\nwaiting on: 2026-12-18T14:30:00+01:00\nwhy: stale\n"+liveSessionFields())

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-6", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "2026-12-18T14:30+01:00", Until: "14:30", Why: "dispatch pause"},
		{Unit: "dk-7", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "2026-12-18T14:30:00+01:00", Until: "14:30", Why: "usage pause"},
		{Unit: "dk-9", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "human", Until: "", Why: "2 questions"},
		{Unit: "dk-5", Project: "docket", Title: "T", Standing: "working", Step: "s", WaitingOn: "2026-12-18T14:30:00+01:00", Until: "", Why: "stale"},
	}
	require.Equal(t, want, got, "expected waiting on, why and the time in the record's offset")
}

func recordOf(standing, sessionID string, pid int) string {
	return "version: 1\nstanding: " + standing + "\nproject: /p/docket\ntitle: T\nstep: s\nsession: " + sessionID +
		"\nsession pid: " + strconv.Itoa(pid) + "\n"
}

func TestScan_marks_a_working_unit_stopped_when_its_session_pid_no_longer_runs(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	dead := testsetup.DeadPID(t)
	testsetup.SessionFile(t, sessions, dead, `{"pid":`+strconv.Itoa(dead)+`,"sessionId":"s-dead","cwd":"`+cwd+`"}`)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-dead", dead))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	require.Equal(t, want, got, "expected the unit of a dead process to be stopped")
}

func TestScan_marks_a_unit_stopped_when_its_pid_runs_but_holds_another_session(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := os.Getpid()
	testsetup.SessionFile(t, sessions, pid, `{"pid":`+strconv.Itoa(pid)+`,"sessionId":"s-1","cwd":"`+cwd+`"}`)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-2", pid))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	require.Equal(t, want, got, "expected a running pid holding session s-1 not to keep s-2 alive")
}

func TestScan_counts_a_former_session_id_as_live(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := os.Getpid()
	testsetup.SessionFile(t, sessions, pid, `{"pid":`+strconv.Itoa(pid)+`,"sessionId":"s-3","formerNames":[{"sessionId":"s-2"}],"cwd":"`+cwd+`"}`)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-2", pid))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s"}}
	require.Equal(t, want, got, "expected a former session id to count as live")
}

func TestScan_never_marks_done_or_landed_units_stopped_and_keeps_a_stopped_unit_in_its_standings_place(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	dead := testsetup.DeadPID(t)
	listed := func(standing string) string {
		return recordOf(standing, "s-dead", dead) + "leftover: u1-x not on main\n"
	}
	testsetup.WriteFiles(t, filepath.Join(cwd, ".dispatch/l/work-status"), map[string]string{
		"u1": listed("landed"),
		"u2": listed("working"),
		"u3": listed("done"),
		"u4": listed("blocked"),
	})

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "u3", Project: "docket", Title: "T", Standing: "done", Step: "s"},
		{Unit: "u4", Project: "docket", Title: "T", Standing: "blocked", Step: "s", Stopped: true},
		{Unit: "u2", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true},
		{Unit: "u1", Project: "docket", Title: "T", Standing: "landed", Step: "s", Leftovers: []string{"u1-x not on main"}},
	}
	require.Equal(t, want, got, "expected only working and blocked units stopped, in standing order")
}

func TestScan_marks_a_working_unit_with_no_session_pid_stopped(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
		"version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n")

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	require.Equal(t, want, got, "expected a record naming no session pid to be stopped")
}

func TestScan_gives_a_done_record_its_branch_and_land_question_and_lists_done_before_blocked_before_working(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "One", "building"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), blocked("human", "2 questions"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-3"),
		"version: 1\nstanding: done\nproject: /p/docket\ntitle: Three\nstep: reviewed\nbranch: dk-3-thing\nland: Land dk-3 on main?\n"+liveSessionFields())

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-3", Project: "docket", Title: "Three", Standing: "done", Step: "reviewed", Branch: "dk-3-thing", Land: "Land dk-3 on main?"},
		{Unit: "dk-2", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "human", Why: "2 questions"},
		{Unit: "dk-1", Project: "docket", Title: "One", Standing: "working", Step: "building"},
	}
	require.Equal(t, want, got, "expected the done unit first, with its branch and land question")
}

func landedUnitsFixture(t *testing.T) string {
	t.Helper()
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	landed := func(leftovers ...string) string {
		text := record("landed", "/p/docket", "T", "s")
		for _, l := range leftovers {
			text += "leftover: " + l + "\n"
		}
		return text
	}
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-4"),
		landed("/p/docket/.claude/worktrees/dk-4-x on main", "dk-4-x not on main"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-5"), landed("dk-5-x on main"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-6"), landed())
	return sessions
}

func TestScan_returns_every_landed_unit_whatever_its_leftovers(t *testing.T) {
	sessions := landedUnitsFixture(t)

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-4", Project: "docket", Title: "T", Standing: "landed", Step: "s", Leftovers: []string{"dk-4-x not on main"}},
		{Unit: "dk-5", Project: "docket", Title: "T", Standing: "landed", Step: "s"},
		{Unit: "dk-6", Project: "docket", Title: "T", Standing: "landed", Step: "s"},
	}
	require.Equal(t, want, got, "expected the scan to return dk-4, dk-5 and dk-6")
}

func TestShown_keeps_a_landed_unit_while_a_leftover_is_not_on_main_and_drops_it_otherwise(t *testing.T) {
	sessions := landedUnitsFixture(t)

	got := work.Shown(scanned(sessions))

	want := []work.Unit{{Unit: "dk-4", Project: "docket", Title: "T", Standing: "landed", Step: "s", Leftovers: []string{"dk-4-x not on main"}}}
	require.Equal(t, want, got, "expected only dk-4, with its not-on-main leftover")
}

// scanLocated reads the session files of sessionsDir and scans with them, and
// hands back what could not be read, the sessions folder first, as the server
// does.
func scanLocated(sessionsDir string, remembered ...string) ([]work.Located, work.ScanStats, []*fs.PathError) {
	files, unreadable := sessionfile.Read(sessionsDir)
	located, stats, unlisted := work.ScanLocated(files, remembered...)
	return located, stats, append(unreadable, unlisted...)
}

// scan makes the calls the server makes to list the units of the sessions of
// sessionsDir and of the remembered projects.
func scan(sessionsDir string, remembered ...string) []work.Unit {
	located, _, _ := scanLocated(sessionsDir, remembered...)
	return work.Order(work.UnitsOf(located))
}

// scanned scans and blanks the fields the board does not show, which
// changed_test.go covers, so a unit compares on what it shows.
func scanned(sessionsDir string, remembered ...string) []work.Unit {
	units := scan(sessionsDir, remembered...)
	for i := range units {
		units[i].Session, units[i].ProjectPath, units[i].State = "", "", ""
	}
	return units
}

func TestScan_scans_a_remembered_project_with_no_live_session_once_and_marks_its_dead_unit_stopped(t *testing.T) {
	sessions, project := t.TempDir(), t.TempDir()
	dead := testsetup.DeadPID(t)
	testsetup.WriteFile(t, filepath.Join(project, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-dead", dead))

	got := scanned(sessions, project, project)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	require.Equal(t, want, got, "expected the remembered project's unit once, stopped")
}

func TestScan_lists_a_project_both_live_and_remembered_once(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), record("working", "/p/docket", "T", "s"))

	got := scan(sessions, cwd)

	require.Len(t, got, 1, "expected one unit for a project both live and remembered")
}

// scannedWithin scans in the background so a scan that never returns fails
// the test instead of hanging it.
func scannedWithin(t *testing.T, sessionsDir string) []work.Unit {
	t.Helper()
	var scanning sync.WaitGroup
	done := make(chan []work.Unit, 1)
	scanning.Go(func() { done <- scanned(sessionsDir) })
	select {
	case got := <-done:
		scanning.Wait()
		return got
	case <-time.After(5 * time.Second):
		require.FailNow(t, "expected the scan to return promptly, but it was still reading")
		return nil
	}
}

func paddedRecord(size int) string {
	base := record("working", "/p/docket", "Padded", "")
	return base + "note: " + strings.Repeat("x", size-len(base)-len("note: ")-1) + "\n"
}

// paddedSession is a session file of size bytes whose cwd is cwd.
func paddedSession(cwd string, size int) string {
	head := `{"pid":1,"cwd":"` + cwd + `","pad":"`
	return head + strings.Repeat("x", size-len(head)-len(`"}`)) + `"}`
}

func TestScan_skips_a_record_that_is_not_a_regular_file_and_lists_the_rest(t *testing.T) {
	elsewhere := t.TempDir()
	testsetup.WriteFile(t, filepath.Join(elsewhere, "real"), record("working", "/p/docket", "Linked", "go"))
	fifo := filepath.Join(elsewhere, "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o644), "setup: make a FIFO")
	for name, target := range map[string]string{
		"to-zero":   "/dev/zero",
		"to-fifo":   fifo,
		"to-record": filepath.Join(elsewhere, "real"),
	} {
		t.Run(name, func(t *testing.T) {
			sessions, cwd := t.TempDir(), t.TempDir()
			session(t, sessions, os.Getpid(), cwd)
			testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Real", "go"))
			require.NoError(t, os.Symlink(target, filepath.Join(cwd, ".dispatch/a/work-status/dk-2")), "setup: link the record")

			got := scannedWithin(t, sessions)

			want := []work.Unit{{Unit: "dk-1", Project: "docket", Title: "Real", Standing: "working", Step: "go"}}
			require.Equal(t, want, got, "expected the symlinked record skipped and the real one listed")
		})
	}
}

func TestScan_skips_a_record_over_64_KiB_and_reads_one_of_exactly_64_KiB(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), paddedRecord(testsetup.ReadCap))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), paddedRecord(testsetup.ReadCap+1))

	got := scannedWithin(t, sessions)

	want := []work.Unit{{Unit: "dk-1", Project: "docket", Title: "Padded", Standing: "working"}}
	require.Equal(t, want, got, "expected only the record at the cap")
}

func TestScan_skips_a_session_file_that_is_not_a_regular_file_or_is_over_64_KiB(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o644), "setup: make a FIFO")
	for name, setup := range map[string]func(t *testing.T, sessions, cwd string){
		"symlink to zero": func(t *testing.T, sessions, _ string) {
			t.Helper()
			require.NoError(t, os.Symlink("/dev/zero", filepath.Join(sessions, "1.json")), "setup: link the session file")
		},
		"symlink to fifo": func(t *testing.T, sessions, _ string) {
			t.Helper()
			require.NoError(t, os.Symlink(fifo, filepath.Join(sessions, "1.json")), "setup: link the session file")
		},
		"over the cap": func(t *testing.T, sessions, cwd string) {
			t.Helper()
			testsetup.WriteFile(t, filepath.Join(sessions, "1.json"), paddedSession(cwd, testsetup.ReadCap+1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			sessions, cwd := t.TempDir(), t.TempDir()
			setup(t, sessions, cwd)
			testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "T", "s"))

			got := scannedWithin(t, sessions)

			require.Empty(t, got, "expected the session's cwd not scanned")
		})
	}
}

func TestScan_marks_a_unit_stopped_without_reading_its_session_file_when_that_is_a_fifo(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	testsetup.WriteFile(t, filepath.Join(sessions, "locator.json"), `{"pid":1,"sessionId":"s-locator","cwd":"`+cwd+`"}`)
	fifo := filepath.Join(t.TempDir(), "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o644), "setup: make a FIFO")
	require.NoError(t, os.Symlink(fifo, filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")), "setup: link the session file")
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-1", os.Getpid()))

	got := scannedWithin(t, sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	require.Equal(t, want, got, "expected the unit stopped, its session file being a FIFO")
}

func unitNames(units []work.Unit) []string {
	names := []string{}
	for _, u := range units {
		names = append(names, u.Unit)
	}
	return names
}

func TestScan_lists_nothing_from_the_working_directory_for_a_blank_remembered_path(t *testing.T) {
	sessions, here := t.TempDir(), t.TempDir()
	testsetup.WriteFile(t, filepath.Join(here, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Decoy", "x"))
	t.Chdir(here)

	got := scan(sessions, "")

	require.Equal(t, []work.Unit{}, got, "expected a blank remembered path to scan nothing")
}

func TestScan_lists_nothing_for_a_relative_remembered_path(t *testing.T) {
	sessions, here := t.TempDir(), t.TempDir()
	testsetup.WriteFile(t, filepath.Join(here, "rel/dir/.dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Decoy", "x"))
	testsetup.WriteFile(t, filepath.Join(here, ".dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Decoy", "x"))
	t.Chdir(filepath.Join(here, "rel/dir"))

	got := scan(sessions, "rel/dir", "../..", ".", "")

	require.Equal(t, []work.Unit{}, got, "expected relative remembered paths to scan nothing")
}

func TestScan_lists_nothing_for_a_remembered_path_that_is_not_clean(t *testing.T) {
	sessions, root := t.TempDir(), t.TempDir()
	testsetup.WriteFile(t, filepath.Join(root, "y/.dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Decoy", "x"))

	got := scan(sessions, root+"/x/../y", root+"/y/", root+"//y", root+"/./y")

	require.Equal(t, []work.Unit{}, got, "expected paths that are not clean to scan nothing")
}

func TestScan_does_not_read_a_remembered_path_as_a_glob(t *testing.T) {
	sessions, root := t.TempDir(), t.TempDir()
	testsetup.WriteFile(t, filepath.Join(root, "one/.dispatch/a/work-status/dk-1"), record("working", "/p/docket", "Decoy", "x"))
	testsetup.WriteFile(t, filepath.Join(root, "two/.dispatch/a/work-status/dk-2"), record("working", "/p/docket", "Decoy", "x"))

	got := scan(sessions, root+"/*", root+"/[ot]*", root+"/on?")

	require.Equal(t, []work.Unit{}, got, "expected a remembered path with glob characters to match no directory")
}

func TestScan_lists_the_records_of_a_session_cwd_whose_name_has_glob_characters(t *testing.T) {
	sessions, root := t.TempDir(), t.TempDir()
	cwd := filepath.Join(root, "proj[1]*?")
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "First", "x"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".claude/worktrees/w/.dispatch/b/work-status/dk-2"), record("working", "/p/docket", "Second", "x"))

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-1", Project: "docket", Title: "First", Standing: "working", Step: "x"},
		{Unit: "dk-2", Project: "docket", Title: "Second", Standing: "working", Step: "x"},
	}
	require.Equal(t, want, got, "expected both records of the directory with glob characters in its name")
}

func TestScan_lists_the_records_of_a_remembered_path_whose_name_has_glob_characters(t *testing.T) {
	sessions, root := t.TempDir(), t.TempDir()
	project := filepath.Join(root, "proj[1]*?")
	testsetup.WriteFile(t, filepath.Join(project, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "First", "x"))
	testsetup.WriteFile(t, filepath.Join(project, ".claude/worktrees/w/.dispatch/b/work-status/dk-2"), record("working", "/p/docket", "Second", "x"))

	got := scan(sessions, project)

	want := []string{"dk-1", "dk-2"}
	require.Equal(t, want, unitNames(got), "expected both records of the remembered directory with glob characters in its name")
}

func TestScanLocated_counts_the_session_files_directories_and_records_it_read(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	session(t, sessions, os.Getpid()+1, "/p/other")
	testsetup.WriteFile(t, filepath.Join(sessions, "notes.txt"), "not a session")
	testsetup.WriteFile(t, filepath.Join(sessions, "bad.json"), "{not json")
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "One", "go"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), "garbage that is no record")
	testsetup.WriteFile(t, filepath.Join(cwd, ".claude/worktrees/w/.dispatch/w/work-status/dk-3"), "version: 2\nstanding: working\n")
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/empty/notes.txt"), "no work-status here")

	located, got, _ := scanLocated(sessions)

	want := work.ScanStats{SessionFiles: 3, Dirs: 2, Records: 3}
	require.Equal(t, want, got, "expected the scan to count what it read")
	require.Len(t, located, 1, "expected one parsed unit")
}

func TestScanLocated_carries_each_records_lines_without_a_colon_with_its_path(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	testsetup.WriteFile(t, path, "version: 1\nunit: dk-9\nstanding working\n")

	got, _, _ := scanLocated(sessions)

	require.Len(t, got, 1, "expected one located unit")
	require.Equal(t, path, got[0].Path, "expected the record path")
	want := []work.Line{{Number: 3, Text: "standing working"}}
	require.Equal(t, want, got[0].NoColon, "expected the record's colonless lines")
}

func TestScanLocated_carries_each_records_unreadable_progress_values_with_its_path(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	path := filepath.Join(cwd, ".dispatch/run1/work-status/dk-9")
	testsetup.WriteFile(t, path, "version: 1\nunit: dk-9\nworked: ten\n")

	got, _, _ := scanLocated(sessions)

	require.Len(t, got, 1, "expected one located unit")
	require.Equal(t, path, got[0].Path, "expected the record path")
	want := []work.Line{{Number: 3, Text: "worked: ten"}}
	require.Equal(t, want, got[0].UnreadableProgress, "expected the record's unreadable progress values")
}

func setMtime(t *testing.T, path string, mtime time.Time) {
	t.Helper()
	require.NoError(t, os.Chtimes(path, mtime, mtime), "setup: set the modification time of %s", path)
}

func TestScan_lists_a_record_once_when_a_main_checkout_session_and_a_worktree_session_both_reach_it(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	worktree := filepath.Join(cwd, ".claude/worktrees/w")
	session(t, sessions, os.Getpid(), cwd)
	session(t, sessions, os.Getpid()+1, worktree)
	testsetup.WriteFile(t, filepath.Join(worktree, ".dispatch/run1/work-status/dk-1"), record("working", "/p/docket", "Style guide", "build"))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working", Step: "build"}}
	require.Equal(t, want, got, "expected the record listed once")
}

type pathTime struct {
	Path     string
	Modified time.Time
}

func pathTimes(located []work.Located) []pathTime {
	var times []pathTime
	for _, l := range located {
		times = append(times, pathTime{l.Path, l.Modified.UTC()})
	}
	return times
}

func TestScanLocated_returns_every_record_of_one_unit_with_its_modification_time(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	older := filepath.Join(cwd, ".dispatch/run1/work-status/dk-1")
	newer := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	testsetup.WriteFile(t, older, record("working", "/p/docket", "Style guide", "build"))
	testsetup.WriteFile(t, newer, record("done", "/p/docket", "Style guide", "ready"))
	olderTime := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	newerTime := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	setMtime(t, older, olderTime)
	setMtime(t, newer, newerTime)

	got, _, _ := scanLocated(sessions)

	want := []pathTime{{older, olderTime}, {newer, newerTime}}
	require.Equal(t, want, pathTimes(got), "expected both records with their modification times")
}

func TestUnitsOf_keeps_the_record_modified_last_where_the_first_of_its_pair_sat(t *testing.T) {
	early := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	late := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	located := []work.Located{
		{Path: "/a/dk-1", Modified: early, Unit: work.Unit{Unit: "dk-1", ProjectPath: "/p/docket", Step: "old"}},
		{Path: "/a/dk-2", Modified: early, Unit: work.Unit{Unit: "dk-2", ProjectPath: "/p/docket", Step: "only"}},
		{Path: "/b/dk-1", Modified: late, Unit: work.Unit{Unit: "dk-1", ProjectPath: "/p/docket", Step: "new"}},
		{Path: "/b/dk-1", Modified: late, Unit: work.Unit{Unit: "dk-1", ProjectPath: "/p/docket", Step: "new"}},
	}

	got := work.UnitsOf(located)

	want := []work.Unit{
		{Unit: "dk-1", ProjectPath: "/p/docket", Step: "new"},
		{Unit: "dk-2", ProjectPath: "/p/docket", Step: "only"},
	}
	require.Equal(t, want, got, "expected one unit per pair at the first record's place")
}

func TestScan_lists_the_record_whose_path_sorts_first_when_it_is_also_the_first_found_and_modification_times_are_equal(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	first := filepath.Join(cwd, ".dispatch/run1/work-status/dk-1")
	second := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	testsetup.WriteFile(t, first, record("working", "/p/docket", "Style guide", "build"))
	testsetup.WriteFile(t, second, record("done", "/p/docket", "Style guide", "ready"))
	same := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	setMtime(t, first, same)
	setMtime(t, second, same)

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working", Step: "build"}}
	require.Equal(t, want, got, "expected the record whose path sorts first")
}

func TestScan_lists_the_record_modified_last_when_two_records_hold_one_project_path_and_unit_name(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	older := filepath.Join(cwd, ".claude/worktrees/w/.dispatch/run1/work-status/dk-1")
	newer := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	testsetup.WriteFile(t, older, record("working", "/p/docket", "Style guide", "build"))
	testsetup.WriteFile(t, newer, record("done", "/p/docket", "Style guide", "ready"))
	setMtime(t, older, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	setMtime(t, newer, time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "done", Step: "ready"}}
	require.Equal(t, want, got, "expected only the record modified last")
}

func TestScan_lists_the_record_whose_path_sorts_first_when_two_records_of_one_unit_share_a_modification_time(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	first := filepath.Join(cwd, ".claude/worktrees/w/.dispatch/run1/work-status/dk-1")
	second := filepath.Join(cwd, ".dispatch/run2/work-status/dk-1")
	testsetup.WriteFile(t, first, record("working", "/p/docket", "Style guide", "build"))
	testsetup.WriteFile(t, second, record("done", "/p/docket", "Style guide", "ready"))
	same := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	setMtime(t, first, same)
	setMtime(t, second, same)

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working", Step: "build"}}
	require.Equal(t, want, got, "expected only the record whose path sorts first")
}

func TestScan_lists_two_units_when_one_unit_name_has_two_project_paths(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/run1/work-status/dk-1"), record("working", "/p/docket", "Style guide", "build"))
	testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/run3/work-status/dk-1"), record("working", "/p/shop", "Cart", "build"))

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-1", Project: "docket", Title: "Style guide", Standing: "working", Step: "build"},
		{Unit: "dk-1", Project: "shop", Title: "Cart", Standing: "working", Step: "build"},
	}
	require.Equal(t, want, got, "expected one unit per project path")
}

func TestScan_names_a_units_session_by_the_name_of_the_session_file_that_holds_its_id(t *testing.T) {
	pid := os.Getpid()
	cases := []struct {
		name        string
		fileBody    string
		sessionLine string
		want        work.Unit
	}{
		{
			name:        "the file's own session id",
			fileBody:    `"sessionId":"s-1","name":"Docket main"`,
			sessionLine: "session: s-1\n",
			want:        work.Unit{Session: "s-1", SessionName: "Docket main"},
		},
		{
			name:        "a former session id of the file",
			fileBody:    `"sessionId":"s-3","name":"Docket main","formerNames":[{"sessionId":"s-2"}]`,
			sessionLine: "session: s-2\n",
			want:        work.Unit{Session: "s-2", SessionName: "Docket main"},
		},
		{
			name:        "no file holds the session id",
			fileBody:    `"sessionId":"s-1","name":"Docket main"`,
			sessionLine: "session: s-9\n",
			want:        work.Unit{Session: "s-9", SessionName: ""},
		},
		{
			name:        "the record names no session, though a file has an empty id",
			fileBody:    `"sessionId":"","name":"Docket main"`,
			sessionLine: "",
			want:        work.Unit{Session: "", SessionName: ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sessions, cwd := t.TempDir(), t.TempDir()
			testsetup.SessionFile(t, sessions, pid, `{"pid":`+strconv.Itoa(pid)+`,`+tc.fileBody+`,"cwd":"`+cwd+`"}`)
			testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
				"version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n"+tc.sessionLine)

			got := scan(sessions)

			require.Len(t, got, 1, "expected one unit")
			require.Equal(t, tc.want, work.Unit{Session: got[0].Session, SessionName: got[0].SessionName},
				"expected the record's session and the name of the file that holds it")
		})
	}
}

func TestUnit_BlockedOn_gives_what_a_blocked_unit_waits_on(t *testing.T) {
	u := work.Unit{Standing: "blocked", WaitingOn: "human"}

	on, isBlocked := u.BlockedOn()

	require.True(t, isBlocked, "expected the unit to be blocked")
	require.Equal(t, "human", on, "expected what the unit waits on")
}

func TestUnit_BlockedOn_says_a_unit_of_another_standing_is_not_blocked_though_it_names_what_it_waits_on(t *testing.T) {
	u := work.Unit{Standing: "working", WaitingOn: "human"}

	on, isBlocked := u.BlockedOn()

	require.False(t, isBlocked, "expected the unit not to be blocked")
	require.Empty(t, on, "expected nothing it waits on")
}
