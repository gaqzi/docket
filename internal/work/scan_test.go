package work_test

import (
	"os"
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

func record(standing, project, title, step string) string {
	return "version: 1\nstanding: " + standing + "\nproject: " + project + "\ntitle: " + title + "\nstep: " + step + "\n"
}

func TestScan_finds_records_at_both_globbed_paths_and_names_the_unit_by_file_and_project_by_last_element(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, 100, cwd)
	writeFile(t, filepath.Join(cwd, ".claude/worktrees/dk-9-x/.dispatch/dk-9-x/work-status/dk-9"),
		record("working", "/p/docket", "Style guide", "review round 2"))
	writeFile(t, filepath.Join(cwd, ".dispatch/majordomo-abc/work-status/worker-scan"),
		record("working", "/p/other", "Scan sessions", "reading"))

	got := work.Scan(sessions)

	want := []work.Unit{
		{Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "review round 2"},
		{Unit: "worker-scan", Project: "other", Title: "Scan sessions", Standing: "working", Step: "reading"},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected both records as units\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_skips_a_bad_record_and_goes_on(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, 100, cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-1"), "version: 2\nstanding: working\n")
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-2"), "not a record at all")
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-3"), record("working", "/p/docket", "Third", "go"))
	writeFile(t, filepath.Join(sessions, "junk.json"), "{")

	got := work.Scan(sessions)

	want := []work.Unit{{Unit: "dk-3", Project: "docket", Title: "Third", Standing: "working", Step: "go"}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected only the good record\nwant %#v\ngot  %#v", want, got)
	}
}

func TestScan_orders_by_standing_then_project_then_unit(t *testing.T) {
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, 100, cwd)
	for _, r := range []struct{ unit, standing, project string }{
		{"u1", "landed", "/p/a"},
		{"u2", "working", "/p/b"},
		{"u3", "working", "/p/a"},
		{"u5", "working", "/p/a"},
		{"u4", "blocked", "/p/z"},
		{"u6", "done", "/p/z"},
	} {
		writeFile(t, filepath.Join(cwd, ".dispatch/l/work-status/"+r.unit), record(r.standing, r.project, "t", "s"))
	}

	got := work.Scan(sessions)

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
	got := work.Scan(filepath.Join(t.TempDir(), "absent"))

	if len(got) != 0 {
		t.Fatalf("expected no units, got %#v", got)
	}
}

func blocked(waitingOn, why string) string {
	return "version: 1\nstanding: blocked\nproject: /p/docket\ntitle: T\nstep: s\nwaiting on: " + waitingOn + "\nwhy: " + why + "\n"
}

func TestScan_gives_a_blocked_record_its_waiting_on_until_and_why(t *testing.T) {
	zone := time.Local
	time.Local = time.FixedZone("far", -8*3600)
	t.Cleanup(func() { time.Local = zone })
	sessions, cwd := t.TempDir(), t.TempDir()
	session(t, sessions, 100, cwd)
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"), blocked("human", "2 questions"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-7"), blocked("2026-12-18T14:30:00+01:00", "usage pause"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-6"), blocked("2026-12-18T14:30+01:00", "dispatch pause"))
	writeFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-5"),
		"version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\nwaiting on: 2026-12-18T14:30:00+01:00\nwhy: stale\n")

	got := work.Scan(sessions)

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
