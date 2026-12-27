package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// commitsFormat is the format git log is given in the commits mode.
const commitsFormat = "%x00%ct %H %h %s"

// The full hashes of the commits, and the short ones git prints for them.
var (
	hashA = strings.Repeat("a", 40)
	hashB = strings.Repeat("b", 40)
	hashC = strings.Repeat("c", 40)
)

const (
	shortA = "aaaaaaaaa"
	shortB = "bbbbbbbbb"
	shortC = "ccccccccc"
)

// logged is one commit as git logs it in the commits mode.
type logged struct {
	at      time.Time
	hash    string
	subject string
	names   []string
}

// commitLog is what git log -z --name-only prints for the commits in the
// commits mode.
func commitLog(commits []logged) string {
	var b strings.Builder
	for _, c := range commits {
		fmt.Fprintf(&b, "\x00%d %s %s %s\x00", c.at.Unix(), c.hash, c.hash[:len(shortA)], c.subject)
		if len(c.names) > 0 {
			b.WriteString("\n" + strings.Join(c.names, "\x00") + "\x00")
		}
	}
	return b.String()
}

func day(d int) time.Time {
	return time.Date(2026, time.December, d, 10, 0, 0, 0, time.UTC)
}

// fillers is n of the code files in f/.
func fillers(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("f/f%02d.go", i)
	}
	return names
}

// sharingRepo is a repo whose log is that of the commits mode. It holds the
// code files a/x.go, a/other.go, a/sub/s.go, b/y.go, commits/c.go, top.go and
// 29 in f/, the test file a/x_test.go and the docs file a/notes.md.
func sharingRepo(t *testing.T, commits ...logged) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temp dir to resolve")
	repo := &standIn{root: root, format: commitsFormat, log: commitLog(commits)}
	repo.listed = append([]string{
		"a/x.go", "a/other.go", "a/sub/s.go", "a/x_test.go", "a/notes.md", "b/y.go", "commits/c.go", "top.go",
	}, fillers(29)...)
	for _, name := range repo.listed {
		writeFile(t, root, name, "1\n")
	}
	return repo
}

func TestRun_lists_the_commits_two_folders_share_newest_first(t *testing.T) {
	both := []string{"internal/board/board.go", "internal/server/server.go"}
	repo := sharingRepo(t,
		logged{at: day(20), hash: hashA, subject: "Move a card", names: both},
		logged{at: day(23), hash: hashC, subject: "Change nothing", names: nil},
		logged{at: day(22), hash: hashC, subject: "Fix a typo", names: []string{"internal/board/board.go"}},
		logged{at: day(21), hash: hashB, subject: "Close a card", names: both},
	)
	writeFile(t, repo.root, "internal/board/board.go", "1\n")
	writeFile(t, repo.root, "internal/server/server.go", "1\n")
	repo.listed = append(repo.listed, both...)
	var stdout, stderr strings.Builder

	err := run([]string{"commits", "internal/board", "internal/server"}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	want := "2026-12-21  " + shortB + "  Close a card\n" +
		"2026-12-20  " + shortA + "  Move a card\n"
	require.Equal(t, want, stdout.String(), "expected the shared commits, newest first")
}

func TestRun_lists_the_commits_its_two_paths_share(t *testing.T) {
	// shared is a commit that every pair of a row's sides shares, and other one
	// that the row's sides do not.
	shared := func(names ...string) logged {
		return logged{at: day(21), hash: hashA, subject: "shared", names: names}
	}
	other := func(names ...string) logged {
		return logged{at: day(22), hash: hashB, subject: "other", names: names}
	}
	alone := func(name string) []logged {
		one := other(name)
		return []logged{one, one, one, one}
	}
	const (
		listed = "2026-12-21  " + shortA + "  shared\n"
		none   = "none\n"
	)
	tests := []struct {
		name    string
		from    string
		args    []string
		commits []logged
		want    string
	}{
		{
			name:    "one of a pair below 30 percent",
			from:    ".",
			args:    []string{"a/x.go", "b/y.go"},
			commits: append(append(alone("a/x.go"), alone("b/y.go")...), shared("a/x.go", "b/y.go")),
			want:    listed,
		},
		{
			name:    "a commit of 30 code files",
			from:    ".",
			args:    []string{"a/x.go", "b/y.go"},
			commits: []logged{shared(append(fillers(28), "a/x.go", "b/y.go")...)},
			want:    listed,
		},
		{
			name:    "no commit of 31 code files",
			from:    ".",
			args:    []string{"a/x.go", "b/y.go"},
			commits: []logged{other(append(fillers(29), "a/x.go", "b/y.go")...)},
			want:    none,
		},
		{
			name:    "tests, docs and deleted files do not add to the 30",
			from:    ".",
			args:    []string{"a/x.go", "b/y.go"},
			commits: []logged{shared(append(fillers(28), "a/x.go", "b/y.go", "a/x_test.go", "a/notes.md", "a/gone.go")...)},
			want:    listed,
		},
		{
			name:    "for a folder, not those of its subfolders only",
			from:    ".",
			args:    []string{"a", "b"},
			commits: []logged{other("a/sub/s.go", "b/y.go"), shared("a/other.go", "b/y.go")},
			want:    listed,
		},
		{
			name:    "for a folder, not those of its tests, docs and deleted files only",
			from:    ".",
			args:    []string{"a", "b"},
			commits: []logged{other("a/x_test.go", "a/notes.md", "a/gone.go", "b/y.go"), shared("a/x.go", "b/y.go")},
			want:    listed,
		},
		{
			name:    "for a file and a folder, those of that file",
			from:    ".",
			args:    []string{"a/x.go", "b"},
			commits: []logged{other("a/other.go", "b/y.go"), shared("a/x.go", "b/y.go")},
			want:    listed,
		},
		{
			name:    "for the root, those of the files directly in it",
			from:    ".",
			args:    []string{".", "b"},
			commits: []logged{other("a/x.go", "b/y.go"), shared("top.go", "b/y.go")},
			want:    listed,
		},
		{
			name:    "for paths read from the caller's folder",
			from:    "a",
			args:    []string{"x.go", "../b"},
			commits: []logged{shared("a/x.go", "b/y.go")},
			want:    listed,
		},
		{
			name:    "for a folder spelled like the mode",
			from:    ".",
			args:    []string{"./commits", "b"},
			commits: []logged{shared("commits/c.go", "b/y.go")},
			want:    listed,
		},
		{
			name:    "none when the two never changed together",
			from:    ".",
			args:    []string{"a", "b"},
			commits: []logged{other("a/x.go"), other("b/y.go")},
			want:    none,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := sharingRepo(t, tt.commits...)
			dir := filepath.Join(repo.root, tt.from)
			var stdout, stderr strings.Builder

			err := run(append([]string{"commits"}, tt.args...), dir, repo.git(t, dir), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, stdout.String(), "expected the commits of %q from %q", tt.args, tt.from)
		})
	}
}

// useZone makes zone the local one until the test ends.
func useZone(t *testing.T, zone *time.Location) {
	t.Helper()
	local := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = local })
}

func TestRun_dates_a_shared_commit_by_its_utc_day(t *testing.T) {
	tests := []struct {
		name string
		zone *time.Location
		at   time.Time
	}{
		{name: "late in the day, east of UTC", zone: time.FixedZone("east", 2*60*60), at: time.Date(2026, time.December, 20, 23, 30, 0, 0, time.UTC)},
		{name: "early in the day, west of UTC", zone: time.FixedZone("west", -2*60*60), at: time.Date(2026, time.December, 20, 0, 30, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useZone(t, tt.zone)
			repo := sharingRepo(t, logged{at: tt.at, hash: hashA, subject: "shared", names: []string{"a/x.go", "b/y.go"}})
			var stdout, stderr strings.Builder

			err := run([]string{"commits", "a", "b"}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, "2026-12-20  "+shortA+"  shared\n", stdout.String(), "expected the UTC day of %s", tt.at)
		})
	}
}

func TestRun_orders_commits_of_one_day_newest_first(t *testing.T) {
	both := []string{"a/x.go", "b/y.go"}
	repo := sharingRepo(t,
		logged{at: day(20), hash: hashA, subject: "older", names: both},
		logged{at: day(20).Add(time.Second), hash: hashB, subject: "newer", names: both},
	)
	var stdout, stderr strings.Builder

	err := run([]string{"commits", "a", "b"}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	want := "2026-12-20  " + shortB + "  newer\n" +
		"2026-12-20  " + shortA + "  older\n"
	require.Equal(t, want, stdout.String(), "expected the newer commit first")
}

func TestRun_orders_commits_of_the_same_instant_by_hash(t *testing.T) {
	both := []string{"a/x.go", "b/y.go"}
	repo := sharingRepo(t,
		logged{at: day(20), hash: hashB, subject: "first logged", names: both},
		logged{at: day(20), hash: hashC, subject: "second logged", names: both},
		logged{at: day(20), hash: hashA, subject: "third logged", names: both},
	)
	var stdout, stderr strings.Builder

	err := run([]string{"commits", "a", "b"}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	want := "2026-12-20  " + shortA + "  third logged\n" +
		"2026-12-20  " + shortB + "  first logged\n" +
		"2026-12-20  " + shortC + "  second logged\n"
	require.Equal(t, want, stdout.String(), "expected the commits by hash")
}

func TestRun_prints_the_subject_of_a_shared_commit(t *testing.T) {
	tests := []struct {
		name    string
		subject string
		want    string
	}{
		{name: "whole, with its spaces", subject: "Move  a card to Done", want: "Move  a card to Done"},
		{name: "quoted when it holds a control character", subject: "Ring \x1b[31m the bell", want: `"Ring \x1b[31m the bell"`},
		{name: "quoted when it is not valid UTF-8", subject: "Ring \x9b the bell", want: `"Ring \x9b the bell"`},
		{name: "as nothing when it is empty", subject: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := sharingRepo(t, logged{at: day(20), hash: hashA, subject: tt.subject, names: []string{"a/x.go", "b/y.go"}})
			var stdout, stderr strings.Builder

			err := run([]string{"commits", "a", "b"}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, "2026-12-20  "+shortA+"  "+tt.want+"\n", stdout.String(), "expected the line of %q", tt.subject)
		})
	}
}

func TestRun_answers_commits_without_two_different_paths_with_the_usage(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no path", args: []string{"commits"}},
		{name: "one path", args: []string{"commits", "a"}},
		{name: "three paths", args: []string{"commits", "a", "b", "top.go"}},
		{name: "the same path twice", args: []string{"commits", "a", "a"}},
		{name: "the same path spelled two ways", args: []string{"commits", "a", "./a"}},
		{name: "the same path twice, not in the repo", args: []string{"commits", "nope", "nope"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := sharingRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			usage, ok := errors.AsType[usageError](err)
			require.True(t, ok, "expected a usage error, got %v", err)
			require.Contains(t, usage.Error(), "sniff commits A B", "expected the usage of the commits mode")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_refuses_a_side_of_commits_that_forms_no_pair(t *testing.T) {
	const (
		missing = "no such file or folder"
		notCode = "only code files form pairs"
	)
	tests := []struct {
		name  string
		args  []string
		wants []string
	}{
		{name: "a missing first path", args: []string{"nope", "b"}, wants: []string{"nope", missing}},
		{name: "a missing second path", args: []string{"a", "nope"}, wants: []string{"nope", missing}},
		{name: "a path outside the repo", args: []string{"a", ".."}, wants: []string{"..", "outside the repo"}},
		{name: "an uncounted path", args: []string{"go.sum", "b"}, wants: []string{"go.sum", "holds no counted file"}},
		{name: "a test file", args: []string{"a/x_test.go", "b"}, wants: []string{"a/x_test.go", notCode}},
		{name: "a docs file", args: []string{"b", "a/notes.md"}, wants: []string{"a/notes.md", notCode}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := sharingRepo(t)
			writeFile(t, repo.root, "go.sum", "1\n")
			repo.listed = append(repo.listed, "go.sum")
			var stdout, stderr strings.Builder

			err := run(append([]string{"commits"}, tt.args...), repo.root, repo.git(t, repo.root), &stdout, &stderr)

			requireRefusal(t, err, tt.wants...)
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_returns_a_write_error_of_the_shared_commits(t *testing.T) {
	repo := sharingRepo(t, logged{at: day(20), hash: hashA, subject: "shared", names: []string{"a/x.go", "b/y.go"}})

	err := run([]string{"commits", "a", "b"}, repo.root, repo.git(t, repo.root), fullWriter{}, io.Discard)

	require.ErrorIs(t, err, errWrite, "expected the write error")
}

func TestRun_reads_a_path_named_commits_written_with_a_dot(t *testing.T) {
	repo := sharingRepo(t)
	repo.format = plainFormat
	var stdout, stderr strings.Builder

	err := run([]string{"./commits"}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	require.Equal(t, []string{"commits", "commits/c.go"}, shownPaths(t, stdout.String()), "expected the rows of commits/")
}
