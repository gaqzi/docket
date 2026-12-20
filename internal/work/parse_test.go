package work_test

import (
	"reflect"
	"testing"

	"docket/internal/work"
)

func TestParse_reads_the_common_and_working_fields(t *testing.T) {
	text := "version: 1\n" +
		"unit: dk-9\n" +
		"title: Style guide\n" +
		"mode: dispatcher\n" +
		"project: /p/docket\n" +
		"session: s-1\n" +
		"session pid: 4242\n" +
		"standing: working\n" +
		"state: reviewing\n" +
		"asked: 2\n" +
		"step: review round 2\n"

	got, err := work.Parse(text)

	if err != nil {
		t.Fatalf("expected the record to parse, got %v", err)
	}
	want := work.Record{
		Unit: "dk-9", Title: "Style guide", Mode: "dispatcher", Project: "/p/docket",
		Session: "s-1", SessionPID: "4242", Standing: "working", State: "reviewing",
		Asked: "2", Step: "review round 2",
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the common fields\nwant %#v\ngot  %#v", want, got)
	}
}

func TestParse_splits_a_line_at_its_first_colon(t *testing.T) {
	got, err := work.Parse("version: 1\ntitle: Fix: the thing\nstep: at 10:30:00\n")

	if err != nil {
		t.Fatalf("expected the record to parse, got %v", err)
	}
	if got.Title != "Fix: the thing" || got.Step != "at 10:30:00" {
		t.Fatalf("expected values to keep their later colons, got title %q step %q", got.Title, got.Step)
	}
}

func TestParse_ignores_unknown_fields(t *testing.T) {
	got, err := work.Parse("version: 1\nflavour: mint\nstanding: working\n")

	if err != nil {
		t.Fatalf("expected an unknown field to be ignored, got %v", err)
	}
	if !reflect.DeepEqual(work.Record{Standing: "working"}, got) {
		t.Fatalf("expected only standing set, got %#v", got)
	}
}

func TestParse_keeps_repeated_leftover_fields_in_order(t *testing.T) {
	text := "version: 1\nstanding: landed\nmain at: abc123\n" +
		"leftover: /w/one on not on main\nleftover: branch-two on main\nleftover: /w/three on main\n"

	got, err := work.Parse(text)

	if err != nil {
		t.Fatalf("expected the record to parse, got %v", err)
	}
	want := []string{"/w/one on not on main", "branch-two on main", "/w/three on main"}
	if !reflect.DeepEqual(want, got.Leftover) || got.MainAt != "abc123" {
		t.Fatalf("expected leftovers %q and main at abc123, got %q and %q", want, got.Leftover, got.MainAt)
	}
}

func TestParse_reads_the_blocked_and_done_fields(t *testing.T) {
	blocked, err := work.Parse("version: 1\nstanding: blocked\nwaiting on: human\nwhy: pick a name\nanswer in: uds:/tmp/x.sock\n")
	if err != nil {
		t.Fatalf("expected the blocked record to parse, got %v", err)
	}
	done, err := work.Parse("version: 1\nstanding: done\nland: ok to land\nbranch: feat\nat: 2026-12-19T10:00:00+01:00\n")
	if err != nil {
		t.Fatalf("expected the done record to parse, got %v", err)
	}

	wantBlocked := work.Record{Standing: "blocked", WaitingOn: "human", Why: "pick a name", AnswerIn: "uds:/tmp/x.sock"}
	wantDone := work.Record{Standing: "done", Land: "ok to land", Branch: "feat", At: "2026-12-19T10:00:00+01:00"}
	if !reflect.DeepEqual(wantBlocked, blocked) || !reflect.DeepEqual(wantDone, done) {
		t.Fatalf("expected the standing fields\nwant %#v and %#v\ngot  %#v and %#v", wantBlocked, wantDone, blocked, done)
	}
}

func TestParse_refuses_a_record_that_is_not_version_1_first(t *testing.T) {
	cases := map[string]string{
		"version 2":         "version: 2\nstanding: working\n",
		"version not first": "standing: working\nversion: 1\n",
		"empty":             "",
		"no version":        "standing: working\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := work.Parse(text)

			if err == nil {
				t.Fatalf("expected an error for %q, got none", text)
			}
		})
	}
}

func TestParse_returns_a_line_without_a_colon_and_reads_the_rest(t *testing.T) {
	got, err := work.Parse("version: 1\ngarbage\nstanding: working\nstep: go\n")

	if err != nil {
		t.Fatalf("expected a line without a colon not to fail the record, got %v", err)
	}
	want := work.Record{Standing: "working", Step: "go", NoColon: []work.Line{{Number: 2, Text: "garbage"}}}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected standing, step and the returned colonless line\nwant %#v\ngot  %#v", want, got)
	}
}

func FuzzParse(f *testing.F) {
	f.Add("version: 1\nstanding: working\n")
	f.Add("version: 2\n")
	f.Add(":\n:::\nversion: 1")
	f.Fuzz(func(t *testing.T, text string) {
		work.Parse(text)
	})
}

func TestParse_returns_each_line_without_a_colon_with_its_number_counted_from_the_version_line(t *testing.T) {
	got, err := work.Parse("version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n\tno colon here\n")

	if err != nil {
		t.Fatalf("expected the record to parse, got %v", err)
	}
	want := work.Record{
		Unit: "dk-9", Title: "Style guide",
		NoColon: []work.Line{{Number: 3, Text: "standing working"}, {Number: 5, Text: "\tno colon here"}},
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the colonless lines on the record\nwant %#v\ngot  %#v", want, got)
	}
}

func TestParse_leaves_out_blank_and_whitespace_only_lines_from_the_lines_without_a_colon(t *testing.T) {
	got, err := work.Parse("version: 1\n\n  \n\t\nunit: dk-9\n \t \n")

	if err != nil {
		t.Fatalf("expected the record to parse, got %v", err)
	}
	if !reflect.DeepEqual(work.Record{Unit: "dk-9"}, got) {
		t.Fatalf("expected no colonless lines for blank lines, got %#v", got)
	}
}
