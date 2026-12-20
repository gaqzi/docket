package work_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"docket/internal/work"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func session(t *testing.T, dir string, pid int, cwd string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, strconv.Itoa(pid)+".json"),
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
	writeFile(t, filepath.Join(cwd, ".claude/worktrees/dk-9-x/.dispatch/dk-9-x/work-status/dk-9"),
		record("working", "/p/docket", "Style guide", "review round 2"))
	writeFile(t, filepath.Join(cwd, ".dispatch/majordomo-abc/work-status/worker-scan"),
		record("working", "/p/other", "Scan sessions", "reading"))

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "review round 2"},
		{Unit: "worker-scan", Project: "other", Title: "Scan sessions", Standing: "working", Step: "reading"},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected both records as units\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_lists_a_record_with_a_line_without_a_colon_as_a_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-4"),
		"version: 1\ngarbage\nstanding: working\nproject: /p/docket\ntitle: Fourth\nstep: go\n"+liveSessionFields())

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-4", Project: "docket", Title: "Fourth", Standing: "working", Step: "go"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the record as a unit despite the stray line\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_skips_a_bad_record_and_goes_on(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), "version: 2\nstanding: working\n")
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), "not a record at all")
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-3"), record("working", "/p/docket", "Third", "go"))
	writeFile(t, filepath.Join(sessions, "junk.json"), "{")

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-3", Project: "docket", Title: "Third", Standing: "working", Step: "go"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected only the good record\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_orders_by_standing_then_project_then_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	for _, r := range []struct{ unit, standing, project string }{
		{"u1", "landed", "/p/a"},
		{"u2", "working", "/p/b"},
		{"u3", "working", "/p/a"},
		{"u5", "working", "/p/a"},
		{"u4", "blocked", "/p/z"},
		{"u6", "done", "/p/z"},
	} {
		writeFile(t, filepath.Join(cwd, ".dispatch/l/work-status/"+r.unit), record(r.standing, r.project, "t", "s")+"leftover: x not on main\n")
	}

	got := scanned(sessions)

	var units []string
	for _, u := range got {
		units = append(units, u.Unit)
	}
	want := []string{"u6", "u4", "u3", "u5", "u2", "u1"}
	if !reflect.DeepEqual(want, units) {
		t.Fatalf("expected done, blocked, working, landed, then project, then unit\nwant %q\ngot  %q", want, units)
	}
}

func TestScan_of_a_missing_sessions_dir_finds_nothing(t *testing.T) {
	got := scanned(filepath.Join(t.TempDir(), "absent"))

	if len(got) != 0 {
		t.Fatalf("expected no units, got %#v", got)
	}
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
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), blocked("human", "2 questions"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-7"), blocked("2026-12-18T14:30:00+01:00", "usage pause"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-6"), blocked("2026-12-18T14:30+01:00", "dispatch pause"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-5"),
		"version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\nwaiting on: 2026-12-18T14:30:00+01:00\nwhy: stale\n"+liveSessionFields())

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-6", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "2026-12-18T14:30+01:00", Until: "14:30", Why: "dispatch pause"},
		{Unit: "dk-7", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "2026-12-18T14:30:00+01:00", Until: "14:30", Why: "usage pause"},
		{Unit: "dk-9", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "human", Until: "", Why: "2 questions"},
		{Unit: "dk-5", Project: "docket", Title: "T", Standing: "working", Step: "s", WaitingOn: "2026-12-18T14:30:00+01:00", Until: "", Why: "stale"},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected waiting on, why and the time in the record's offset\nwant %#v\ngot  %#v", want, got)
	}
}

// deadPID is the pid of a process that has run and been waited for.
func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=NONE")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func sessionFile(t *testing.T, dir string, pid int, body string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, strconv.Itoa(pid)+".json"), body)
}

func recordOf(standing, sessionID string, pid int) string {
	return "version: 1\nstanding: " + standing + "\nproject: /p/docket\ntitle: T\nstep: s\nsession: " + sessionID +
		"\nsession pid: " + strconv.Itoa(pid) + "\n"
}

func TestScan_marks_a_working_unit_stopped_when_its_session_pid_no_longer_runs(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	dead := deadPID(t)
	sessionFile(t, sessions, dead, `{"pid":`+strconv.Itoa(dead)+`,"sessionId":"s-dead","cwd":"`+cwd+`"}`)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-dead", dead))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the unit of a dead process to be stopped\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_marks_a_unit_stopped_when_its_pid_runs_but_holds_another_session(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := os.Getpid()
	sessionFile(t, sessions, pid, `{"pid":`+strconv.Itoa(pid)+`,"sessionId":"s-1","cwd":"`+cwd+`"}`)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-2", pid))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected a running pid holding session s-1 not to keep s-2 alive\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_counts_a_former_session_id_as_live(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	pid := os.Getpid()
	sessionFile(t, sessions, pid, `{"pid":`+strconv.Itoa(pid)+`,"sessionId":"s-3","formerNames":[{"sessionId":"s-2"}],"cwd":"`+cwd+`"}`)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-2", pid))

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected a former session id to count as live\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_never_marks_done_or_landed_units_stopped_and_keeps_a_stopped_unit_in_its_standings_place(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	dead := deadPID(t)
	for unit, standing := range map[string]string{"u1": "landed", "u2": "working", "u3": "done", "u4": "blocked"} {
		writeFile(t, filepath.Join(cwd, ".dispatch/l/work-status/"+unit), recordOf(standing, "s-dead", dead)+"leftover: u1-x not on main\n")
	}

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "u3", Project: "docket", Title: "T", Standing: "done", Step: "s"},
		{Unit: "u4", Project: "docket", Title: "T", Standing: "blocked", Step: "s", Stopped: true},
		{Unit: "u2", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true},
		{Unit: "u1", Project: "docket", Title: "T", Standing: "landed", Step: "s", Leftovers: []string{"u1-x not on main"}},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected only working and blocked units stopped, in standing order\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_marks_a_working_unit_with_no_session_pid_stopped(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
		"version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n")

	got := scanned(sessions)

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected a record naming no session pid to be stopped\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_gives_a_done_record_its_branch_and_land_question_and_lists_done_before_blocked_before_working(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), record("working", "/p/docket", "One", "building"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), blocked("human", "2 questions"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-3"),
		"version: 1\nstanding: done\nproject: /p/docket\ntitle: Three\nstep: reviewed\nbranch: dk-3-thing\nland: Land dk-3 on main?\n"+liveSessionFields())

	got := scanned(sessions)

	want := []work.Unit{
		{Unit: "dk-3", Project: "docket", Title: "Three", Standing: "done", Step: "reviewed", Branch: "dk-3-thing", Land: "Land dk-3 on main?"},
		{Unit: "dk-2", Project: "docket", Title: "T", Standing: "blocked", Step: "s", WaitingOn: "human", Why: "2 questions"},
		{Unit: "dk-1", Project: "docket", Title: "One", Standing: "working", Step: "building"},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the done unit first, with its branch and land question\nwant %#v\ngot  %#v", want, got)
	}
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
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-4"),
		landed("/p/docket/.claude/worktrees/dk-4-x on main", "dk-4-x not on main"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-5"), landed("dk-5-x on main"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-6"), landed())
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
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected Scan to return dk-4, dk-5 and dk-6\nwant %#v\ngot  %#v", want, got)
	}
}

func TestShown_keeps_a_landed_unit_while_a_leftover_is_not_on_main_and_drops_it_otherwise(t *testing.T) {
	sessions := landedUnitsFixture(t)

	got := work.Shown(scanned(sessions))

	want := []work.Unit{{Unit: "dk-4", Project: "docket", Title: "T", Standing: "landed", Step: "s", Leftovers: []string{"dk-4-x not on main"}}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected only dk-4, with its not-on-main leftover\nwant %#v\ngot  %#v", want, got)
	}
}

// scanned scans and blanks the fields the board does not show, which
// changed_test.go covers, so a unit compares on what it shows.
func scanned(sessionsDir string) []work.Unit {
	units := work.Scan(sessionsDir)
	for i := range units {
		units[i].Session, units[i].ProjectPath, units[i].State = "", "", ""
	}
	return units
}

func TestScan_scans_a_remembered_project_with_no_live_session_once_and_marks_its_dead_unit_stopped(t *testing.T) {
	sessions, project := t.TempDir(), t.TempDir()
	dead := deadPID(t)
	writeFile(t, filepath.Join(project, ".dispatch/a/work-status/dk-9"), recordOf("working", "s-dead", dead))

	got := work.Scan(sessions, project, project)
	for i := range got {
		got[i].Session, got[i].ProjectPath, got[i].State = "", "", ""
	}

	want := []work.Unit{{Unit: "dk-9", Project: "docket", Title: "T", Standing: "working", Step: "s", Stopped: true}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the remembered project's unit once, stopped\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_lists_a_project_both_live_and_remembered_once(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, os.Getpid(), cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), record("working", "/p/docket", "T", "s"))

	got := work.Scan(sessions, cwd)

	if len(got) != 1 {
		t.Fatalf("expected one unit for a project both live and remembered, got %#v", got)
	}
}
