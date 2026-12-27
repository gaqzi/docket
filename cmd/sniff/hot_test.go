package main

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// commitsTo returns n commits that each touched the named files.
func commitsTo(n int, names ...string) [][]string {
	commits := make([][]string, n)
	for i := range commits {
		commits[i] = names
	}
	return commits
}

func TestHotspots(t *testing.T) {
	tests := []struct {
		name    string
		files   []file
		commits [][]string
		named   string
		want    []hotspot
	}{
		{
			name: "code files rank by commits, without tests and docs",
			files: []file{
				{path: "README.md", lines: 5000},
				{path: "board.go", lines: 100},
				{path: "server.go", lines: 2000},
				{path: "server_test.go", lines: 5000},
			},
			commits: slices.Concat(
				commitsTo(8, "board.go"),
				commitsTo(6, "server.go"),
				commitsTo(9, "server_test.go", "README.md"),
			),
			named: "",
			want: []hotspot{
				{path: "board.go", lines: 100, commits: 8},
				{path: "server.go", lines: 2000, commits: 6},
			},
		},
		{
			name:    "files with as many commits go by lines, largest first, then by path",
			files:   []file{{path: "c.go", lines: 1}, {path: "b.go", lines: 1}, {path: "d.go", lines: 2}},
			commits: [][]string{{"c.go", "b.go", "d.go"}},
			named:   "",
			want: []hotspot{
				{path: "d.go", lines: 2, commits: 1},
				{path: "b.go", lines: 1, commits: 1},
				{path: "c.go", lines: 1, commits: 1},
			},
		},
		{
			name:    "a file without a commit and a name no longer counted are left out",
			files:   []file{{path: "a.go", lines: 1}, {path: "new.go", lines: 9}},
			commits: [][]string{{"a.go", "gone.go"}},
			named:   "",
			want:    []hotspot{{path: "a.go", lines: 1, commits: 1}},
		},
		{
			name: "a named folder keeps only the files below it",
			files: []file{
				{path: "internal/server/http/a.go", lines: 1},
				{path: "internal/server/b.go", lines: 2},
				{path: "internal/serverless/c.go", lines: 3},
				{path: "top.go", lines: 4},
			},
			commits: [][]string{{"internal/server/http/a.go", "internal/server/b.go", "internal/serverless/c.go", "top.go"}},
			named:   "internal/server",
			want: []hotspot{
				{path: "internal/server/b.go", lines: 2, commits: 1},
				{path: "internal/server/http/a.go", lines: 1, commits: 1},
			},
		},
		{
			name:    "a named file keeps only itself",
			files:   []file{{path: "a.go", lines: 1}, {path: "b.go", lines: 2}},
			commits: [][]string{{"a.go", "b.go"}},
			named:   "a.go",
			want:    []hotspot{{path: "a.go", lines: 1, commits: 1}},
		},
		{
			name:    "the root named keeps every file",
			files:   []file{{path: "a/x.go", lines: 1}, {path: "top.go", lines: 2}},
			commits: [][]string{{"a/x.go", "top.go"}},
			named:   ".",
			want: []hotspot{
				{path: "top.go", lines: 2, commits: 1},
				{path: "a/x.go", lines: 1, commits: 1},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hotspots(tt.files, tt.commits, tt.named)

			require.Equal(t, tt.want, got, "expected the hotspots named %q", tt.named)
		})
	}
}

func TestLayHot(t *testing.T) {
	tests := []struct {
		name  string
		spots []hotspot
		want  string
	}{
		{
			name: "the numbers are aligned to the right and widen their column",
			spots: []hotspot{
				{path: "internal/board/board.go", commits: 8, lines: 123456},
				{path: "a.go", commits: 6, lines: 2000},
			},
			want: "HOTSPOTS\n" +
				"commits   lines  path\n" +
				"      8  123456  internal/board/board.go\n" +
				"      6    2000  a.go\n",
		},
		{
			name:  "a name that could forge a row is quoted",
			spots: []hotspot{{path: "a\nb", commits: 1, lines: 1}},
			want: "HOTSPOTS\n" +
				"commits  lines  path\n" +
				`      1      1  "a\nb"` + "\n",
		},
		{
			name:  "a list with nothing in it says none",
			spots: nil,
			want:  "HOTSPOTS\nnone\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := layHot(tt.spots)

			require.Equal(t, tt.want, got, "expected the layout of the hotspots")
		})
	}
}
