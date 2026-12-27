package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// commitsApart returns the commits of two files changed by a and by b commits,
// shared of which changed both.
func commitsApart(a, b, shared int) [][]string {
	return slices.Concat(
		commitsTo(shared, "a.go", "b.go"),
		commitsTo(a-shared, "a.go"),
		commitsTo(b-shared, "b.go"),
	)
}

func TestFilePairs_lists_a_pair_from_5_shared_commits_and_30_percent(t *testing.T) {
	tests := []struct {
		name    string
		commits [][]string
		want    []pair
	}{
		{name: "5 shared commits are listed", commits: commitsApart(5, 5, 5), want: []pair{{a: "a.go", b: "b.go", shared: 5, percent: 100}}},
		{name: "4 shared commits are not", commits: commitsApart(4, 4, 4), want: nil},
		{name: "30 percent is listed", commits: commitsApart(20, 20, 6), want: []pair{{a: "a.go", b: "b.go", shared: 6, percent: 30}}},
		{name: "below 30 percent is not", commits: commitsApart(21, 21, 6), want: nil},
		{name: "29.7 percent is not, though it rounds to 30", commits: commitsApart(50, 51, 15), want: nil},
		{name: "the shared commits are divided by the average of both sides", commits: commitsApart(8, 6, 6), want: []pair{{a: "a.go", b: "b.go", shared: 6, percent: 86}}},
		{name: "83.3 percent is printed as 83", commits: commitsApart(7, 5, 5), want: []pair{{a: "a.go", b: "b.go", shared: 5, percent: 83}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := []file{{path: "a.go", lines: 1}, {path: "b.go", lines: 1}}

			got := filePairs(files, tt.commits, "")

			require.Equal(t, tt.want, got, "expected the file pairs")
		})
	}
}

// spread returns n code files, taking turns between the folders a and b.
func spread(n int) ([]file, []string) {
	files := make([]file, n)
	names := make([]string, n)
	for i := range files {
		names[i] = fmt.Sprintf("%c/f%02d.go", "ab"[i%2], i)
		files[i] = file{path: names[i], lines: 1}
	}
	return files, names
}

func TestPairs_leave_out_a_commit_of_more_than_30_code_files(t *testing.T) {
	uncounted := []string{"a/x_test.go", "a/notes.md", "a/gone.go"}
	tests := []struct {
		name        string
		codeFiles   int
		also        []string
		filePairs   int
		folderPairs int
	}{
		{name: "30 code files link each other", codeFiles: 30, also: nil, filePairs: 435, folderPairs: 1},
		{name: "31 code files link nothing", codeFiles: 31, also: nil, filePairs: 0, folderPairs: 0},
		{name: "tests, docs and deleted files do not add to the 30", codeFiles: 30, also: uncounted, filePairs: 435, folderPairs: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, names := spread(tt.codeFiles)
			files = append(files, file{path: "a/x_test.go", lines: 1}, file{path: "a/notes.md", lines: 1})
			commits := commitsTo(5, slices.Concat(names, tt.also)...)

			gotFiles := filePairs(files, commits, "")
			gotFolders := folderPairs(files, commits, "")

			require.Len(t, gotFiles, tt.filePairs, "expected this many file pairs")
			require.Len(t, gotFolders, tt.folderPairs, "expected this many folder pairs")
		})
	}
}

func TestFilePairs_do_not_count_a_sweeping_commit_for_either_side(t *testing.T) {
	files, names := spread(31)
	commits := slices.Concat(commitsTo(20, names...), commitsTo(5, "a/f00.go", "b/f01.go"))

	got := filePairs(files, commits, "")

	require.Equal(t, []pair{{a: "a/f00.go", b: "b/f01.go", shared: 5, percent: 100}}, got, "expected only the small commits counted")
}

func TestPairs_are_formed_by_the_code_files_the_repo_holds(t *testing.T) {
	files := []file{
		{path: "e2e/y.ts", lines: 1},
		{path: "guide/x.md", lines: 1},
		{path: "src/b.go", lines: 1},
		{path: "web/a.elm", lines: 1},
	}
	commits := commitsTo(5, "web/a.elm", "guide/x.md", "e2e/y.ts", "old/gone.go", "src/b.go")

	gotFiles := filePairs(files, commits, "")
	gotFolders := folderPairs(files, commits, "")

	require.Equal(t, []pair{{a: "src/b.go", b: "web/a.elm", shared: 5, percent: 100}}, gotFiles, "expected one file pair")
	require.Equal(t, []pair{{a: "src", b: "web", shared: 5, percent: 100}}, gotFolders, "expected one folder pair")
}

func TestFolderPairs(t *testing.T) {
	tests := []struct {
		name    string
		files   []file
		commits [][]string
		want    []pair
	}{
		{
			name:  "a folder is touched only by the files directly in it",
			files: []file{{path: "web/a.elm", lines: 1}, {path: "web/src/b.elm", lines: 1}},
			commits: slices.Concat(
				commitsTo(5, "web/src/b.elm", "web/a.elm"),
				commitsTo(10, "web/src/b.elm"),
			),
			want: []pair{{a: "web", b: "web/src", shared: 5, percent: 50}},
		},
		{
			name:    "the root is a folder printed as a dot",
			files:   []file{{path: "top.go", lines: 1}, {path: "web/a.elm", lines: 1}},
			commits: commitsTo(5, "web/a.elm", "top.go"),
			want:    []pair{{a: ".", b: "web", shared: 5, percent: 100}},
		},
		{
			name:    "a commit touching two files of a folder counts once for it",
			files:   []file{{path: "a/x.go", lines: 1}, {path: "a/y.go", lines: 1}, {path: "b/z.go", lines: 1}},
			commits: commitsTo(5, "a/x.go", "a/y.go", "b/z.go"),
			want:    []pair{{a: "a", b: "b", shared: 5, percent: 100}},
		},
		{
			name:    "equal pairs go by the first path, then the second",
			files:   []file{{path: "c/z.go", lines: 1}, {path: "b/y.go", lines: 1}, {path: "a/x.go", lines: 1}},
			commits: commitsTo(5, "c/z.go", "b/y.go", "a/x.go"),
			want: []pair{
				{a: "a", b: "b", shared: 5, percent: 100},
				{a: "a", b: "c", shared: 5, percent: 100},
				{a: "b", b: "c", shared: 5, percent: 100},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := folderPairs(tt.files, tt.commits, "")

			require.Equal(t, tt.want, got, "expected the folder pairs")
		})
	}
}

func TestFilePairs_rank_by_percentage_then_shared_commits_then_paths(t *testing.T) {
	tests := []struct {
		name    string
		files   []file
		commits [][]string
		want    []pair
	}{
		{
			name: "at one percentage, more shared commits go first, then the paths",
			files: []file{
				{path: "s.go", lines: 1}, {path: "r.go", lines: 1}, {path: "q.go", lines: 1},
				{path: "p.go", lines: 1}, {path: "c.go", lines: 1}, {path: "b.go", lines: 1}, {path: "a.go", lines: 1},
			},
			commits: slices.Concat(
				commitsTo(5, "q.go", "p.go"),
				commitsTo(5, "c.go", "b.go", "a.go"),
				commitsTo(6, "s.go", "r.go"),
			),
			want: []pair{
				{a: "r.go", b: "s.go", shared: 6, percent: 100},
				{a: "a.go", b: "b.go", shared: 5, percent: 100},
				{a: "a.go", b: "c.go", shared: 5, percent: 100},
				{a: "b.go", b: "c.go", shared: 5, percent: 100},
				{a: "p.go", b: "q.go", shared: 5, percent: 100},
			},
		},
		{
			name:  "the exact percentage goes before the shared commits, also when both print alike",
			files: []file{{path: "c.go", lines: 1}, {path: "d.go", lines: 1}, {path: "x.go", lines: 1}, {path: "y.go", lines: 1}},
			commits: slices.Concat(
				commitsTo(59, "c.go", "d.go"),
				commitsTo(10, "c.go"),
				commitsTo(10, "d.go"),
				commitsTo(6, "x.go", "y.go"),
				commitsTo(1, "x.go"),
				commitsTo(1, "y.go"),
			),
			want: []pair{
				{a: "x.go", b: "y.go", shared: 6, percent: 86},
				{a: "c.go", b: "d.go", shared: 59, percent: 86},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filePairs(tt.files, tt.commits, "")

			require.Equal(t, tt.want, got, "expected the file pairs in rank order")
		})
	}
}

func TestPairs_of_a_named_path_keep_the_partners_outside_it(t *testing.T) {
	files := []file{
		{path: "internal/board/board.go", lines: 1},
		{path: "internal/server/server.go", lines: 1},
		{path: "web/a.elm", lines: 1},
		{path: "web/b.elm", lines: 1},
	}
	commits := slices.Concat(
		commitsTo(6, "internal/board/board.go", "internal/server/server.go"),
		commitsTo(2, "internal/server/server.go"),
		commitsTo(6, "web/a.elm", "web/b.elm"),
	)
	boardAndServer := []pair{{a: "internal/board/board.go", b: "internal/server/server.go", shared: 6, percent: 86}}
	boardAndServerFolders := []pair{{a: "internal/board", b: "internal/server", shared: 6, percent: 86}}
	tests := []struct {
		name    string
		named   string
		files   []pair
		folders []pair
	}{
		{name: "a folder holding the first side", named: "internal/board", files: boardAndServer, folders: boardAndServerFolders},
		{name: "a folder holding the second side", named: "internal/server", files: boardAndServer, folders: boardAndServerFolders},
		{name: "a file, which no folder is at or below", named: "internal/board/board.go", files: boardAndServer, folders: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotFiles := filePairs(files, commits, tt.named)
			gotFolders := folderPairs(files, commits, tt.named)

			require.Equal(t, tt.files, gotFiles, "expected the file pairs named %q", tt.named)
			require.Equal(t, tt.folders, gotFolders, "expected the folder pairs named %q", tt.named)
		})
	}
}

func TestLayPairs(t *testing.T) {
	tests := []struct {
		name    string
		heading string
		pairs   []pair
		want    string
	}{
		{
			name:    "the numbers are aligned to the right and the paths to the left",
			heading: "FILE PAIRS",
			pairs: []pair{
				{a: "internal/board/board.go", b: "internal/server/server.go", shared: 12, percent: 100},
				{a: "a.go", b: "b.go", shared: 6, percent: 86},
			},
			want: "FILE PAIRS\n" +
				"shared  percent  a                        b\n" +
				"    12     100%  internal/board/board.go  internal/server/server.go\n" +
				"     6      86%  a.go                     b.go\n",
		},
		{
			name:    "a name that could forge a row is quoted on either side",
			heading: "FOLDER PAIRS",
			pairs:   []pair{{a: "a\nb", b: "c\nd", shared: 5, percent: 100}},
			want: "FOLDER PAIRS\n" +
				"shared  percent  a       b\n" +
				`     5     100%  "a\nb"  "c\nd"` + "\n",
		},
		{
			name:    "a list with nothing in it says none",
			heading: "FOLDER PAIRS",
			pairs:   nil,
			want:    "FOLDER PAIRS\nnone\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := layPairs(tt.heading, tt.pairs)

			require.Equal(t, tt.want, got, "expected the layout of the pairs")
		})
	}
}
