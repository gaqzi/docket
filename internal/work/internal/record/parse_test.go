package record_test

import (
	"reflect"
	"testing"

	"docket/internal/work/internal/record"

	"github.com/stretchr/testify/require"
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

	got, err := record.Parse(text)

	require.NoError(t, err, "expected the record to parse")
	want := record.Record{
		Unit: "dk-9", Title: "Style guide", Mode: "dispatcher", Project: "/p/docket",
		Session: "s-1", SessionPID: "4242", Standing: "working", State: "reviewing",
		Asked: "2", Step: "review round 2",
	}
	require.Equal(t, want, got, "expected the common fields")
}

func TestParse_splits_a_line_at_its_first_colon(t *testing.T) {
	got, err := record.Parse("version: 1\ntitle: Fix: the thing\nstep: at 10:30:00\n")

	require.NoError(t, err, "expected the record to parse")
	require.Equal(t, "Fix: the thing", got.Title, "expected the title to keep its later colon")
	require.Equal(t, "at 10:30:00", got.Step, "expected the step to keep its later colons")
}

func TestParse_ignores_unknown_fields(t *testing.T) {
	got, err := record.Parse("version: 1\nflavour: mint\nstanding: working\n")

	require.NoError(t, err, "expected an unknown field to be ignored")
	require.Equal(t, record.Record{Standing: "working"}, got, "expected only standing set")
}

func TestParse_keeps_repeated_leftover_fields_in_order(t *testing.T) {
	text := "version: 1\nstanding: landed\nmain at: abc123\n" +
		"leftover: /w/one on not on main\nleftover: branch-two on main\nleftover: /w/three on main\n"

	got, err := record.Parse(text)

	require.NoError(t, err, "expected the record to parse")
	want := []string{"/w/one on not on main", "branch-two on main", "/w/three on main"}
	require.Equal(t, want, got.Leftover, "expected the leftovers in file order")
	require.Equal(t, "abc123", got.MainAt, "expected main at abc123")
}

func TestParse_reads_the_blocked_and_done_fields(t *testing.T) {
	blocked, err := record.Parse("version: 1\nstanding: blocked\nwaiting on: human\nwhy: pick a name\nanswer in: uds:/tmp/x.sock\n")
	require.NoError(t, err, "expected the blocked record to parse")
	done, err := record.Parse("version: 1\nstanding: done\nland: ok to land\nbranch: feat\nat: 2026-12-19T10:00:00+01:00\n")
	require.NoError(t, err, "expected the done record to parse")

	wantBlocked := record.Record{Standing: "blocked", WaitingOn: "human", Why: "pick a name", AnswerIn: "uds:/tmp/x.sock"}
	wantDone := record.Record{Standing: "done", Land: "ok to land", Branch: "feat", At: "2026-12-19T10:00:00+01:00"}
	require.Equal(t, wantBlocked, blocked, "expected the blocked fields")
	require.Equal(t, wantDone, done, "expected the done fields")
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
			_, err := record.Parse(text)

			require.Error(t, err, "expected an error for %q", text)
		})
	}
}

func TestParse_returns_a_line_without_a_colon_and_reads_the_rest(t *testing.T) {
	got, err := record.Parse("version: 1\ngarbage\nstanding: working\nstep: go\n")

	require.NoError(t, err, "expected a line without a colon not to fail the record")
	want := record.Record{Standing: "working", Step: "go", NoColon: []record.Line{{Number: 2, Text: "garbage"}}}
	require.Equal(t, want, got, "expected standing, step and the returned colonless line")
}

func FuzzParse(f *testing.F) {
	f.Add("version: 1\nstanding: working\n")
	f.Add("version: 2\n")
	f.Add(":\n:::\nversion: 1")
	f.Add(group)
	f.Fuzz(func(t *testing.T, text string) {
		got, err := record.Parse(text)

		require.True(t, err == nil || reflect.DeepEqual(record.Record{}, got), "expected Parse to give no record with an error, for %q", text)
	})
}

func TestParse_returns_each_line_without_a_colon_with_its_number_counted_from_the_version_line(t *testing.T) {
	got, err := record.Parse("version: 1\nunit: dk-9\nstanding working\ntitle: Style guide\n\tno colon here\n")

	require.NoError(t, err, "expected the record to parse")
	want := record.Record{
		Unit: "dk-9", Title: "Style guide",
		NoColon: []record.Line{{Number: 3, Text: "standing working"}, {Number: 5, Text: "\tno colon here"}},
	}
	require.Equal(t, want, got, "expected the colonless lines on the record")
}

func TestParse_leaves_out_blank_and_whitespace_only_lines_from_the_lines_without_a_colon(t *testing.T) {
	got, err := record.Parse("version: 1\n\n  \n\t\nunit: dk-9\n \t \n")

	require.NoError(t, err, "expected the record to parse")
	require.Equal(t, record.Record{Unit: "dk-9"}, got, "expected no colonless lines for blank lines")
}
