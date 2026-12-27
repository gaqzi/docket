package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// serverAndBoard is the story's background: four files, and six commits to
// internal/server, two of which also touched internal/board.
func serverAndBoard() ([]file, [][]string) {
	files := []file{
		{path: "internal/board/board.go", lines: 300},
		{path: "internal/server/notes.md", lines: 40},
		{path: "internal/server/server.go", lines: 200},
		{path: "internal/server/server_test.go", lines: 500},
	}
	both := []string{"internal/server/server.go", "internal/board/board.go"}
	server := []string{"internal/server/server.go"}
	return files, [][]string{both, both, server, server, server, server}
}

func TestTree(t *testing.T) {
	background, history := serverAndBoard()
	board := file{path: "internal/board/board.go", lines: 300}
	server := file{path: "internal/server/server.go", lines: 200}
	tests := []struct {
		name    string
		files   []file
		commits [][]string
		named   string
		want    []row
	}{
		{
			name:    "a plain run adds folders up, at every depth, the most code first",
			files:   background,
			commits: history,
			named:   "",
			want: []row{
				{path: "total", code: 500, tests: 500, docs: 40, files: 4, commits: 6, largest: board},
				{path: "internal", code: 500, tests: 500, docs: 40, files: 4, commits: 6, largest: board},
				{path: "internal/board", code: 300, files: 1, commits: 2, largest: board},
				{path: "internal/server", code: 200, tests: 500, docs: 40, files: 3, commits: 6, largest: server},
			},
		},
		{
			name:    "a named folder lists its files, equal code by path",
			files:   append([]file{{path: "internal/serverless/a.go", lines: 9}}, background...),
			commits: history,
			named:   "internal/server",
			want: []row{
				{path: "internal/server", code: 200, tests: 500, docs: 40, files: 3, commits: 6, largest: server},
				{path: "internal/server/server.go", code: 200, commits: 6, isFile: true},
				{path: "internal/server/notes.md", docs: 40, isFile: true},
				{path: "internal/server/server_test.go", tests: 500, isFile: true},
			},
		},
		{
			name:    "a named file shows only its own row",
			files:   background,
			commits: [][]string{{"internal/server/server_test.go"}, {"internal/server/server.go"}},
			named:   "internal/server/server_test.go",
			want:    []row{{path: "internal/server/server_test.go", tests: 500, commits: 1, isFile: true}},
		},
		{
			name:  "files in the root count in the total and get no row",
			files: []file{{path: "a/x.go", lines: 1}, {path: "top.go", lines: 5}},
			named: "",
			want: []row{
				{path: "total", code: 6, files: 2, largest: file{path: "top.go", lines: 5}},
				{path: "a", code: 1, files: 1, largest: file{path: "a/x.go", lines: 1}},
			},
		},
		{
			name:  "the root named lists every file and folder below it",
			files: []file{{path: "a/x.go", lines: 1}, {path: "top.go", lines: 5}},
			named: ".",
			want: []row{
				{path: ".", code: 6, files: 2, largest: file{path: "top.go", lines: 5}},
				{path: "top.go", code: 5, isFile: true},
				{path: "a", code: 1, files: 1, largest: file{path: "a/x.go", lines: 1}},
				{path: "a/x.go", code: 1, isFile: true},
			},
		},
		{
			name: "a named folder lists each file under its folder, files and folders ranked together",
			files: []file{
				{path: "a/sub/y.go", lines: 100},
				{path: "a/sub/z.go", lines: 5},
				{path: "a/w.go", lines: 200},
				{path: "a/x.go", lines: 50},
			},
			named: "a",
			want: []row{
				{path: "a", code: 355, files: 4, largest: file{path: "a/w.go", lines: 200}},
				{path: "a/w.go", code: 200, isFile: true},
				{path: "a/sub", code: 105, files: 2, largest: file{path: "a/sub/y.go", lines: 100}},
				{path: "a/sub/y.go", code: 100, isFile: true},
				{path: "a/sub/z.go", code: 5, isFile: true},
				{path: "a/x.go", code: 50, isFile: true},
			},
		},
		{
			name:  "folders with equal code go by path, each followed by those below it",
			files: []file{{path: "c/x.go", lines: 10}, {path: "b/z.go", lines: 5}, {path: "b/d/q.go", lines: 5}},
			named: "",
			want: []row{
				{path: "total", code: 20, files: 3, largest: file{path: "c/x.go", lines: 10}},
				{path: "b", code: 10, files: 2, largest: file{path: "b/d/q.go", lines: 5}},
				{path: "b/d", code: 5, files: 1, largest: file{path: "b/d/q.go", lines: 5}},
				{path: "c", code: 10, files: 1, largest: file{path: "c/x.go", lines: 10}},
			},
		},
		{
			name:  "the first by path stays the largest when a later file ties it",
			files: []file{{path: "a/x.go", lines: 5}, {path: "a/y.go", lines: 5}},
			named: "",
			want: []row{
				{path: "total", code: 10, files: 2, largest: file{path: "a/x.go", lines: 5}},
				{path: "a", code: 10, files: 2, largest: file{path: "a/x.go", lines: 5}},
			},
		},
		{
			name:  "a folder without code has no largest file",
			files: []file{{path: "docs/a.md", lines: 3}},
			named: "",
			want: []row{
				{path: "total", docs: 3, files: 1},
				{path: "docs", docs: 3, files: 1},
			},
		},
		{
			name:    "a commit counts once a folder, and only for files counted now",
			files:   []file{{path: "a/x.go", lines: 2}, {path: "a/y.go", lines: 1}},
			commits: [][]string{{"a/x.go", "a/y.go"}, {"a/gone.go"}, {"gone.go"}},
			named:   "",
			want: []row{
				{path: "total", code: 3, files: 2, commits: 1, largest: file{path: "a/x.go", lines: 2}},
				{path: "a", code: 3, files: 2, commits: 1, largest: file{path: "a/x.go", lines: 2}},
			},
		},
		{
			name:    "a commit to a file that is now a folder does not count for the folder",
			files:   []file{{path: "a/x.go", lines: 1}},
			commits: [][]string{{"a"}, {"a", "a/x.go"}},
			named:   "",
			want: []row{
				{path: "total", code: 1, files: 1, commits: 1, largest: file{path: "a/x.go", lines: 1}},
				{path: "a", code: 1, files: 1, commits: 1, largest: file{path: "a/x.go", lines: 1}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tree(tt.files, tt.commits, tt.named)

			require.Equal(t, tt.want, got, "expected the rows of tree named %q", tt.named)
		})
	}
}

func TestWriteTree(t *testing.T) {
	board := file{path: "internal/board/board.go", lines: 300}
	tests := []struct {
		name string
		rows []row
		want string
	}{
		{
			name: "folders are laid out in columns",
			rows: []row{
				{path: "total", code: 500, tests: 500, docs: 40, files: 4, commits: 6, largest: board},
				{path: "internal", code: 500, tests: 500, docs: 40, files: 4, commits: 6, largest: board},
				{path: "internal/board", code: 300, files: 1, commits: 2, largest: board},
				{path: "internal/server", code: 200, tests: 500, docs: 40, files: 3, commits: 6, largest: file{path: "internal/server/server.go", lines: 200}},
			},
			want: "TREE\n" +
				"code  tests  docs  files  commits  path             largest\n" +
				" 500    500    40      4        6  total            internal/board/board.go 300\n" +
				" 500    500    40      4        6  internal         internal/board/board.go 300\n" +
				" 300      0     0      1        2  internal/board   internal/board/board.go 300\n" +
				" 200    500    40      3        6  internal/server  internal/server/server.go 200\n",
		},
		{
			name: "a file and a folder without code have a dash for what they lack",
			rows: []row{
				{path: ".", docs: 3, files: 1, commits: 1},
				{path: "a.md", docs: 3, commits: 1, isFile: true},
			},
			want: "TREE\n" +
				"code  tests  docs  files  commits  path  largest\n" +
				"   0      0     3      1        1  .     -\n" +
				"   0      0     3      -        1  a.md  -\n",
		},
		{
			name: "a name that could forge a row is quoted in both columns",
			rows: []row{
				{path: "a\nb", code: 1, files: 1, commits: 1, largest: file{path: "a\nb/c\u2028d", lines: 1}},
			},
			want: "TREE\n" +
				"code  tests  docs  files  commits  path    largest\n" +
				`   1      0     0      1        1  "a\nb"  "a\nb/c\u2028d" 1` + "\n",
		},
		{
			name: "a name that is not valid UTF-8 is quoted",
			rows: []row{{path: "a\x9b.go", code: 1, commits: 1, isFile: true}},
			want: "TREE\n" +
				"code  tests  docs  files  commits  path        largest\n" +
				`   1      0     0      -        1  "a\x9b.go"  -` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			err := writeTree(&out, tt.rows)

			require.NoError(t, err, "expected the tree to be written")
			require.Equal(t, tt.want, out.String(), "expected the layout of the tree")
		})
	}
}

func TestWriteTree_widens_a_column_for_a_number_wider_than_its_name(t *testing.T) {
	rows := []row{
		{path: "a", code: 12345, isFile: true},
		{path: "b", code: 1, isFile: true},
	}
	var out strings.Builder

	err := writeTree(&out, rows)

	require.NoError(t, err, "expected the tree to be written")
	require.Contains(t, out.String(), "\n"+
		"12345      0     0      -        0  a     -\n"+
		"    1      0     0      -        0  b     -\n", "expected the rows to stay aligned")
}

var errWrite = errors.New("disk full")

type fullWriter struct{}

func (fullWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestWriteTree_returns_a_write_error(t *testing.T) {
	err := writeTree(fullWriter{}, []row{{path: "total"}})

	require.ErrorIs(t, err, errWrite, "expected the write error")
}
