package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// today is the time the tests run sniff at.
var today = time.Date(2026, time.December, 27, 13, 0, 0, 0, time.UTC)

// oneFileRepo is a repo of a.go, 100 lines long, with one commit.
func oneFileRepo(t *testing.T, committed time.Time) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temp dir to resolve")
	writeFile(t, root, "a.go", strings.Repeat("\n", 100))
	log := commitLog([]logged{{at: committed, hash: hashA, subject: "change", names: []string{"a.go"}}})
	return &standIn{root: root, listed: []string{"a.go"}, log: log}
}

func TestRun_counts_commits_from_midnight_UTC_of_the_first_day(t *testing.T) {
	const (
		header  = "TREE\ncode  tests  docs  files  commits  path  largest\n"
		counted = header + " 100      0     0      -        1  a.go  -\n"
		leftOut = header + " 100      0     0      -        0  a.go  -\n"
	)
	east := time.FixedZone("east", 2*60*60)
	west := time.FixedZone("west", -5*60*60)
	var (
		midnight20 = time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)
		before20   = time.Date(2026, time.December, 19, 23, 59, 59, 0, time.UTC)
	)
	tests := []struct {
		name      string
		now       time.Time
		since     string
		committed time.Time
		want      string
	}{
		{name: "a date, at its midnight", now: today, since: "2026-12-20", committed: midnight20, want: counted},
		{name: "a date, a second before", now: today, since: "2026-12-20", committed: before20, want: leftOut},
		{name: "days ago, at its midnight", now: today, since: "7d", committed: midnight20, want: counted},
		{name: "days ago, a second before", now: today, since: "7d", committed: before20, want: leftOut},
		{
			name:      "a commit dated that day east of UTC, before it in UTC",
			now:       today,
			since:     "2026-12-20",
			committed: time.Date(2026, time.December, 19, 23, 0, 0, 0, time.UTC).In(east),
			want:      leftOut,
		},
		{
			name:      "a commit dated the day before west of UTC, on it in UTC",
			now:       today,
			since:     "2026-12-20",
			committed: time.Date(2026, time.December, 20, 3, 0, 0, 0, time.UTC).In(west),
			want:      counted,
		},
		{
			name:      "no days ago, at today's midnight",
			now:       today,
			since:     "0d",
			committed: time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC),
			want:      counted,
		},
		{
			name:      "no days ago, a second before today's midnight",
			now:       today,
			since:     "0d",
			committed: time.Date(2026, time.December, 26, 23, 59, 59, 0, time.UTC),
			want:      leftOut,
		},
		{
			name:      "days ago from the UTC day, the day before the one east of UTC",
			now:       time.Date(2026, time.December, 26, 23, 0, 0, 0, time.UTC).In(east),
			since:     "7d",
			committed: time.Date(2026, time.December, 19, 0, 0, 0, 0, time.UTC),
			want:      counted,
		},
		{
			name:      "days ago from the UTC day, the day after the one west of UTC",
			now:       time.Date(2026, time.December, 27, 3, 0, 0, 0, time.UTC).In(west),
			since:     "7d",
			committed: before20,
			want:      leftOut,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := oneFileRepo(t, tt.committed)
			var stdout, stderr strings.Builder

			err := run([]string{"tree", "a.go", "--since", tt.since}, repo.root, tt.now, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, stdout.String(), "expected the commits since %s of one at %s", tt.since, tt.committed)
		})
	}
}

// agedRepo is a repo of a/x.go and b/y.go, which changed together in three
// commits on 2026-12-19 and five on 2026-12-21.
func agedRepo(t *testing.T) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temp dir to resolve")
	writeFile(t, root, "a/x.go", "1\n")
	writeFile(t, root, "b/y.go", "1\n")
	both := []string{"a/x.go", "b/y.go"}
	older := logged{at: day(19), hash: hashB, subject: "older", names: both}
	newer := logged{at: day(21), hash: hashA, subject: "newer", names: both}
	log := commitLog(append(slices.Repeat([]logged{older}, 3), slices.Repeat([]logged{newer}, 5)...))
	return &standIn{root: root, listed: both, log: log}
}

func TestRun_leaves_out_the_commits_before_since(t *testing.T) {
	const (
		tree = "TREE\n" +
			"code  tests  docs  files  commits  path   largest\n" +
			"   2      0     0      2        5  total  a/x.go 1\n" +
			"   1      0     0      1        5  a      a/x.go 1\n" +
			"   1      0     0      1        5  b      b/y.go 1\n"
		hot = "HOTSPOTS\n" +
			"commits  lines  path\n" +
			"      5      1  a/x.go\n" +
			"      5      1  b/y.go\n"
		pairs = "FILE PAIRS\n" +
			"shared  percent  a       b\n" +
			"     5     100%  a/x.go  b/y.go\n" +
			"\n" +
			"FOLDER PAIRS\n" +
			"shared  percent  a  b\n" +
			"     5     100%  a  b\n"
		line    = "2026-12-21  " + shortA + "  newer\n"
		commits = line + line + line + line + line
	)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "without a mode", args: []string{"--since", "2026-12-20"}, want: tree + "\n" + hot + "\n" + pairs},
		{name: "after the tree mode", args: []string{"tree", "--since", "2026-12-20"}, want: tree},
		{name: "before the hot mode", args: []string{"--since", "2026-12-20", "hot"}, want: hot},
		{name: "after the pairs mode", args: []string{"pairs", "--since", "2026-12-20"}, want: pairs},
		{name: "after the paths of commits", args: []string{"commits", "a", "b", "--since", "2026-12-20"}, want: commits},
		{name: "before the commits mode", args: []string{"--since", "2026-12-20", "commits", "a", "b"}, want: commits},
		{name: "between the commits mode and its paths", args: []string{"commits", "--since", "2026-12-20", "a", "b"}, want: commits},
		{name: "no hotspot with no commit in the period", args: []string{"hot", "--since", "2026-12-22"}, want: "HOTSPOTS\nnone\n"},
		{name: "no pair with no commit in the period", args: []string{"pairs", "--since", "2026-12-22"}, want: noPairs},
		{name: "no shared commit with none in the period", args: []string{"commits", "a", "b", "--since", "2026-12-22"}, want: "none\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := agedRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, stdout.String(), "expected the output of %q", tt.args)
		})
	}
}

func TestRun_refuses_a_since_it_cannot_read(t *testing.T) {
	tests := []struct {
		name  string
		since string
	}{
		{name: "a word", since: "banana"},
		{name: "a date that does not exist", since: "2026-13-01"},
		{name: "a negative number of days", since: "-3d"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run([]string{"--since", tt.since}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			usage, ok := errors.AsType[usageError](err)
			require.True(t, ok, "expected a usage error, got %v", err)
			require.ErrorContains(t, usage, tt.since, "expected the value as typed")
			require.ErrorContains(t, usage, "2026-12-20", "expected the form of a date")
			require.ErrorContains(t, usage, "14d", "expected the form of a number of days")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_answers_a_since_without_one_value_with_the_usage(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no value", args: []string{"--since"}},
		{name: "given twice", args: []string{"--since", "7d", "--since", "14d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			usage, ok := errors.AsType[usageError](err)
			require.True(t, ok, "expected a usage error, got %v", err)
			require.Contains(t, usage.Error(), "usage", "expected the usage in the message")
			require.NotContains(t, usage.Error(), "unknown flag", "expected --since to be a known flag")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}
