package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var errGit = errors.New("git failed")

// logFormat is the format git log is given.
const logFormat = "%x00%ct %H %h %s"

// standIn is the repo git is stood in for: its root on disk, the paths git
// lists, what git log prints and the subcommand that fails.
type standIn struct {
	root   string
	listed []string
	log    string
	fails  string
	calls  []string
}

func writeFile(t *testing.T, root, path, content string) {
	t.Helper()
	full := filepath.Join(root, path)
	err := os.MkdirAll(filepath.Dir(full), 0o700)
	require.NoError(t, err, "expected the folder of %s", path)
	err = os.WriteFile(full, []byte(content), 0o600)
	require.NoError(t, err, "expected %s to be written", path)
}

func symlink(t *testing.T, target, root, path string) {
	t.Helper()
	err := os.Symlink(target, filepath.Join(root, path))
	require.NoError(t, err, "expected the symlink %s", path)
}

// unreadableFolder is a folder that nothing can be looked up in until the test
// ends, unless the tests run as root.
func unreadableFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	closeUntilEnd(t, dir)
	return dir
}

// closeUntilEnd lets nothing read or look into path until the test ends,
// unless the tests run as root.
func closeUntilEnd(t *testing.T, path string) {
	t.Helper()
	err := os.Chmod(path, 0)
	require.NoError(t, err, "expected %s to be closed", path)
	t.Cleanup(func() {
		err := os.Chmod(path, 0o700)
		require.NoError(t, err, "expected %s to be opened again", path)
	})
}

// changes is what git log prints for n commits that each touched names.
func changes(n int, names ...string) string {
	c := logged{at: day(1), hash: hashA, subject: "change", names: names}
	return commitLog(slices.Repeat([]logged{c}, n))
}

// newRepo is a repo of two files in a/, one at the root and one in tree/, and,
// all listed by git but not to be counted, a missing file, a symlink, a symlink
// to itself, a symlink into a folder the caller cannot read, a submodule, a
// binary file, a lockfile, a file in old/, a folder that is now a symlink to
// tree/, and a file in gone/, a folder that is now a symlink to itself.
// untracked.go is not listed.
func newRepo(t *testing.T) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temp dir to resolve")
	writeFile(t, root, "a/x.go", "1\n2\n")
	writeFile(t, root, "a/x_test.go", "1\n")
	writeFile(t, root, "top.go", "1\n2\n3\n")
	writeFile(t, root, "tree/t.go", "1\n")
	writeFile(t, root, "a/blob", "1\n\x00\n")
	writeFile(t, root, "sum/go.sum", "1\n")
	writeFile(t, root, "sub/inner.go", "1\n")
	writeFile(t, root, "untracked.go", "1\n")
	symlink(t, "x.go", root, "a/link.go")
	symlink(t, "tree", root, "old")
	symlink(t, "loop", root, "loop")
	symlink(t, "gone", root, "gone")
	symlink(t, filepath.Join(unreadableFolder(t), "x"), root, "priv")
	return &standIn{
		root: root,
		listed: []string{
			"a/blob", "a/gone.go", "a/link.go", "a/x.go", "a/x_test.go",
			"gone/x.go", "loop", "old/t.go", "priv", "sub", "sum/go.sum", "top.go", "tree/t.go",
		},
		log: changes(1, "a/x.go") + changes(1, "a/x.go", "top.go") + changes(1, "a/gone.go"),
	}
}

// git is the stand-in for a caller in dir.
func (s *standIn) git(t *testing.T, dir string) gitFunc {
	t.Helper()
	return func(gitDir string, args ...string) ([]byte, error) {
		t.Helper()
		s.calls = append(s.calls, args[0])
		if args[0] == s.fails {
			return nil, errGit
		}
		switch args[0] {
		case "rev-parse":
			requireArgs(t, args, "--show-toplevel")
			requireDir(t, dir, gitDir)
			return []byte(s.root + "\n"), nil
		case "ls-files":
			requireArgs(t, args, "-z", "--deduplicate")
			requireDir(t, s.root, gitDir)
			return []byte(strings.Join(s.listed, "\x00") + "\x00"), nil
		case "log":
			requireArgs(t, args, "-z", "--no-merges", "--no-renames", "--name-only", "--format="+logFormat, "HEAD")
			requireNoPeriod(t, args)
			return []byte(s.log), nil
		}
		t.Errorf("unexpected git %q", args)
		return nil, errGit
	}
}

func requireArgs(t *testing.T, args []string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		require.Contains(t, args, want, "expected git %s to be given %s", args[0], want)
	}
}

// requireNoPeriod refuses git's own --since and --after, which read a typo as
// now.
func requireNoPeriod(t *testing.T, args []string) {
	t.Helper()
	for _, arg := range args {
		require.NotRegexp(t, `^--(since|after)`, arg, "expected git %s not to pick the period", args[0])
	}
}

func requireDir(t *testing.T, want, got string) {
	t.Helper()
	require.Equal(t, want, got, "expected the folder git runs in")
}

// shownPaths is the path column of the rows of the tree, the first part of the
// output.
func shownPaths(t *testing.T, stdout string) []string {
	t.Helper()
	treePart, _, _ := strings.Cut(stdout, "\n\n")
	lines := strings.Split(strings.TrimSuffix(treePart, "\n"), "\n")
	require.Greater(t, len(lines), 2, "expected a tree with rows, got %q", stdout)
	var paths []string
	for _, line := range lines[2:] {
		fields := strings.Fields(line)
		require.Greater(t, len(fields), 5, "expected a row, got %q", line)
		paths = append(paths, fields[5])
	}
	return paths
}

// The parts of the output for newRepo.
const (
	newRepoTree = "TREE\n" +
		"code  tests  docs  files  commits  path   largest\n" +
		"   6      1     0      4        2  total  top.go 3\n" +
		"   2      1     0      2        2  a      a/x.go 2\n" +
		"   1      0     0      1        0  tree   tree/t.go 1\n"
	newRepoHot = "HOTSPOTS\n" +
		"commits  lines  path\n" +
		"      2      2  a/x.go\n" +
		"      1      3  top.go\n"
	newRepoPairs = noPairs
)

// noPairs is the two pair parts of a repo without a pair.
const noPairs = "FILE PAIRS\nnone\n\nFOLDER PAIRS\nnone\n"

func TestRun_prints_the_parts_its_mode_asks_for(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "without a mode, the tree, the hotspots and then the pairs", args: nil, want: newRepoTree + "\n" + newRepoHot + "\n" + newRepoPairs},
		{name: "with the tree mode, only the tree", args: []string{"tree"}, want: newRepoTree},
		{name: "with the hot mode, only the hotspots", args: []string{"hot"}, want: newRepoHot},
		{name: "with the pairs mode, only the pairs", args: []string{"pairs"}, want: newRepoPairs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, stdout.String(), "expected the output of %q", tt.args)
		})
	}
}

func TestRun_lists_the_hotspots_of_a_path_under_hot(t *testing.T) {
	tests := []struct {
		name string
		from string
		args []string
		want string
	}{
		{
			name: "a folder read from the caller's folder",
			from: "a",
			args: []string{"hot", "."},
			want: "HOTSPOTS\ncommits  lines  path\n      2      2  a/x.go\n",
		},
		{name: "none for a test file", from: ".", args: []string{"hot", "a/x_test.go"}, want: "HOTSPOTS\nnone\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			dir := filepath.Join(repo.root, tt.from)
			var stdout, stderr strings.Builder

			err := run(tt.args, dir, today, repo.git(t, dir), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, stdout.String(), "expected the hotspots of %q from %q", tt.args, tt.from)
		})
	}
}

// afterTree is what follows the tree and the blank line after it.
func afterTree(t *testing.T, stdout string) string {
	t.Helper()
	_, after, found := strings.Cut(stdout, "\n\n")
	require.True(t, found, "expected a blank line after the tree, got %q", stdout)
	return after
}

func TestRun_follows_the_tree_of_a_path_with_its_hotspots_and_pairs(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "only those below it", path: "a", want: "HOTSPOTS\ncommits  lines  path\n      2      2  a/x.go\n\n" + noPairs},
		{name: "none for a folder without a commit", path: "./tree", want: "HOTSPOTS\nnone\n\n" + noPairs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run([]string{tt.path}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, afterTree(t, stdout.String()), "expected what follows the tree of %q", tt.path)
		})
	}
}

func TestRun_reads_a_path_named_hot_written_with_a_dot(t *testing.T) {
	const hot = "HOTSPOTS\ncommits  lines  path\n      1      1  hot/h.go\n"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "without a mode",
			args: []string{"./hot"},
			want: "TREE\n" +
				"code  tests  docs  files  commits  path      largest\n" +
				"   1      0     0      1        1  hot       hot/h.go 1\n" +
				"   1      0     0      -        1  hot/h.go  -\n" +
				"\n" + hot + "\n" + noPairs,
		},
		{name: "after the hot mode", args: []string{"hot", "./hot"}, want: hot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			writeFile(t, repo.root, "hot/h.go", "1\n")
			repo.listed = append(repo.listed, "hot/h.go")
			repo.log += changes(1, "hot/h.go")
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, stdout.String(), "expected the output of %q", tt.args)
		})
	}
}

// busyRepo is a repo whose folder app/ holds 11 code files with commits:
// board.go with 100 lines and 8 commits, server.go with 2000 lines and 6, and
// f1.go to f9.go with 1 line and 1 commit each. server_test.go and README.md,
// each of 5000 lines, have 9 commits.
func busyRepo(t *testing.T) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temp dir to resolve")
	repo := &standIn{root: root}
	add := func(path string, lines, commits int) {
		t.Helper()
		writeFile(t, root, path, strings.Repeat("\n", lines))
		repo.listed = append(repo.listed, path)
		repo.log += changes(commits, path)
	}
	add("app/README.md", 5000, 9)
	add("app/board.go", 100, 8)
	for _, name := range []string{"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9"} {
		add("app/"+name+".go", 1, 1)
	}
	add("app/server.go", 2000, 6)
	add("app/server_test.go", 5000, 9)
	return repo
}

// tenHotspots is the hotspots of busyRepo without the last by path, f9.go.
const tenHotspots = "HOTSPOTS\n" +
	"commits  lines  path\n" +
	"      8    100  app/board.go\n" +
	"      6   2000  app/server.go\n" +
	"      1      1  app/f1.go\n" +
	"      1      1  app/f2.go\n" +
	"      1      1  app/f3.go\n" +
	"      1      1  app/f4.go\n" +
	"      1      1  app/f5.go\n" +
	"      1      1  app/f6.go\n" +
	"      1      1  app/f7.go\n" +
	"      1      1  app/f8.go\n"

func TestRun_keeps_the_hotspots_short_without_a_mode(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "for the whole repo", args: nil},
		{name: "for a path", args: []string{"app"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := busyRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tenHotspots+"\n"+noPairs, afterTree(t, stdout.String()), "expected 10 hotspots of %q", tt.args)
		})
	}
}

func TestRun_lists_every_hotspot_under_hot(t *testing.T) {
	repo := busyRepo(t)
	var stdout, stderr strings.Builder

	err := run([]string{"hot"}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	require.Equal(t, tenHotspots+"      1      1  app/f9.go\n", stdout.String(), "expected all 11 hotspots")
}

// pairedRepo is a repo of 11 file pairs and 11 folder pairs, lNN/f.go and
// rNN/f.go of each having changed together in 5 commits.
func pairedRepo(t *testing.T) *standIn {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temp dir to resolve")
	repo := &standIn{root: root}
	for _, n := range []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11"} {
		left, right := "l"+n+"/f.go", "r"+n+"/f.go"
		writeFile(t, root, left, "1\n")
		writeFile(t, root, right, "1\n")
		repo.listed = append(repo.listed, left, right)
		repo.log += changes(5, left, right)
	}
	return repo
}

// The first 10 pairs of each list of pairedRepo.
const (
	tenFilePairs = "FILE PAIRS\n" +
		"shared  percent  a         b\n" +
		"     5     100%  l01/f.go  r01/f.go\n" +
		"     5     100%  l02/f.go  r02/f.go\n" +
		"     5     100%  l03/f.go  r03/f.go\n" +
		"     5     100%  l04/f.go  r04/f.go\n" +
		"     5     100%  l05/f.go  r05/f.go\n" +
		"     5     100%  l06/f.go  r06/f.go\n" +
		"     5     100%  l07/f.go  r07/f.go\n" +
		"     5     100%  l08/f.go  r08/f.go\n" +
		"     5     100%  l09/f.go  r09/f.go\n" +
		"     5     100%  l10/f.go  r10/f.go\n"
	tenFolderPairs = "FOLDER PAIRS\n" +
		"shared  percent  a    b\n" +
		"     5     100%  l01  r01\n" +
		"     5     100%  l02  r02\n" +
		"     5     100%  l03  r03\n" +
		"     5     100%  l04  r04\n" +
		"     5     100%  l05  r05\n" +
		"     5     100%  l06  r06\n" +
		"     5     100%  l07  r07\n" +
		"     5     100%  l08  r08\n" +
		"     5     100%  l09  r09\n" +
		"     5     100%  l10  r10\n"
)

// pairParts is the output from the file pairs on.
func pairParts(t *testing.T, stdout string) string {
	t.Helper()
	const heading = "FILE PAIRS\n"
	_, after, found := strings.Cut(stdout, "\n\n"+heading)
	require.True(t, found, "expected the file pairs after a blank line, got %q", stdout)
	return heading + after
}

func TestRun_keeps_the_pairs_short_without_a_mode(t *testing.T) {
	const eleventh = "FILE PAIRS\n" +
		"shared  percent  a         b\n" +
		"     5     100%  l11/f.go  r11/f.go\n" +
		"\n" +
		"FOLDER PAIRS\n" +
		"shared  percent  a    b\n" +
		"     5     100%  l11  r11\n"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "the first 10 of each list", args: nil, want: tenFilePairs + "\n" + tenFolderPairs},
		{name: "those of a path, also one past the first 10", args: []string{"r11"}, want: eleventh},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := pairedRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, pairParts(t, stdout.String()), "expected the pairs of %q", tt.args)
		})
	}
}

func TestRun_lists_every_pair_under_pairs(t *testing.T) {
	repo := pairedRepo(t)
	var stdout, stderr strings.Builder

	err := run([]string{"pairs"}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	want := tenFilePairs + "     5     100%  l11/f.go  r11/f.go\n" +
		"\n" + tenFolderPairs + "     5     100%  l11  r11\n"
	require.Equal(t, want, stdout.String(), "expected all 11 pairs of each list")
}

func TestRun_reads_a_path_named_pairs_written_with_a_dot_after_the_mode(t *testing.T) {
	repo := newRepo(t)
	writeFile(t, repo.root, "pairs/p.go", "1\n")
	repo.listed = append(repo.listed, "pairs/p.go")
	repo.log += changes(5, "pairs/p.go", "top.go")
	var stdout, stderr strings.Builder

	err := run([]string{"pairs", "./pairs"}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	want := "FILE PAIRS\n" +
		"shared  percent  a           b\n" +
		"     5      91%  pairs/p.go  top.go\n" +
		"\n" +
		"FOLDER PAIRS\n" +
		"shared  percent  a  b\n" +
		"     5      91%  .  pairs\n"
	require.Equal(t, want, stdout.String(), "expected the pairs of the folder pairs/")
}

func TestRun_reads_a_path_from_the_callers_folder(t *testing.T) {
	root := []string{".", "top.go", "a", "a/x.go", "a/x_test.go", "tree", "tree/t.go"}
	folderA := []string{"a", "a/x.go", "a/x_test.go"}
	tests := []struct {
		name string
		from string
		args []string
		want []string
	}{
		{name: "a folder from the root", from: ".", args: []string{"a"}, want: folderA},
		{name: "a folder after the tree mode", from: ".", args: []string{"tree", "a"}, want: folderA},
		{name: "a subfolder's own dot", from: "a", args: []string{"."}, want: folderA},
		{name: "a file from a subfolder", from: "a", args: []string{"x.go"}, want: []string{"a/x.go"}},
		{name: "the root from a subfolder", from: "a", args: []string{".."}, want: root},
		{name: "a folder spelled like a mode", from: ".", args: []string{"./tree"}, want: []string{"tree", "tree/t.go"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			dir := filepath.Join(repo.root, tt.from)
			var stdout, stderr strings.Builder

			err := run(tt.args, dir, today, repo.git(t, dir), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, tt.want, shownPaths(t, stdout.String()), "expected the rows of %q from %q", tt.args, tt.from)
		})
	}
}

func TestRun_reads_a_path_from_a_symlink_to_a_folder_of_the_repo(t *testing.T) {
	repo := newRepo(t)
	links := t.TempDir()
	symlink(t, filepath.Join(repo.root, "a"), links, "here")
	dir := filepath.Join(links, "here")
	var stdout, stderr strings.Builder

	err := run([]string{"."}, dir, today, repo.git(t, dir), &stdout, &stderr)

	require.NoError(t, err, "expected the run to succeed")
	require.Equal(t, []string{"a", "a/x.go", "a/x_test.go"}, shownPaths(t, stdout.String()), "expected the rows of a")
}

func TestRun_reads_an_absolute_path_to_a_folder(t *testing.T) {
	tests := []struct {
		name   string
		suffix string
	}{
		{name: "without a trailing slash", suffix: ""},
		{name: "with a trailing slash", suffix: "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			path := filepath.Join(repo.root, "a") + tt.suffix
			var stdout, stderr strings.Builder

			err := run([]string{path}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, []string{"a", "a/x.go", "a/x_test.go"}, shownPaths(t, stdout.String()), "expected the rows of a")
		})
	}
}

func requireRefusal(t *testing.T, err error, wants ...string) {
	t.Helper()
	require.Error(t, err, "expected the run to be refused")
	_, usage := errors.AsType[usageError](err)
	require.False(t, usage, "expected no usage error, got %v", err)
	for _, want := range wants {
		require.ErrorContains(t, err, want, "expected the refusal to say %q", want)
	}
	require.NotContains(t, err.Error(), "\n", "expected the refusal on one line")
}

func TestRun_refuses_a_path_it_cannot_show(t *testing.T) {
	const (
		missing   = "no such file or folder"
		outside   = "outside the repo"
		uncounted = "holds no counted file"
	)
	tests := []struct {
		name  string
		args  []string
		wants []string
	}{
		{name: "a mistyped folder", args: []string{"internal/sever"}, wants: []string{"internal/sever", missing}},
		{name: "an empty path", args: []string{""}, wants: []string{missing}},
		{name: "a path outside the repo", args: []string{".."}, wants: []string{"..", outside}},
		{name: "an untracked file", args: []string{"untracked.go"}, wants: []string{"untracked.go", uncounted}},
		{name: "a lockfile", args: []string{"sum/go.sum"}, wants: []string{"sum/go.sum", uncounted}},
		{name: "a folder of a lockfile only", args: []string{"sum"}, wants: []string{"sum", uncounted}},
		{name: "a symlink", args: []string{"a/link.go"}, wants: []string{"a/link.go", uncounted}},
		{name: "a folder replaced by a symlink", args: []string{"old"}, wants: []string{"old", uncounted}},
		{name: "a name with a control character", args: []string{"no\nsuch"}, wants: []string{`"no\nsuch"`, missing}},
		{name: "a mistyped folder under hot", args: []string{"hot", "internal/sever"}, wants: []string{"internal/sever", missing}},
		{name: "an untracked file under hot", args: []string{"hot", "untracked.go"}, wants: []string{"untracked.go", uncounted}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			requireRefusal(t, err, tt.wants...)
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_stops_at_a_tracked_file_it_cannot_read(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		closed string
		want   string
	}{
		{name: "a file without read permission", file: "a/z.go", closed: "a/z.go", want: "read a/z.go: permission denied"},
		{name: "a name to quote in a closed folder", file: "a/\nlead.go", closed: "a", want: `read "a/\nlead.go": permission denied`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			writeFile(t, repo.root, tt.file, "1\n")
			repo.listed = []string{tt.file}
			closeUntilEnd(t, filepath.Join(repo.root, tt.closed))
			var stdout, stderr strings.Builder

			err := run(nil, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			requireRefusal(t, err, tt.want)
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_stops_when_git_finds_no_repo(t *testing.T) {
	repo := newRepo(t)
	repo.fails = "rev-parse"
	var stdout, stderr strings.Builder

	err := run(nil, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

	require.ErrorIs(t, err, errGit, "expected git's failure")
	_, usage := errors.AsType[usageError](err)
	require.False(t, usage, "expected no usage error, got %v", err)
	require.Equal(t, []string{"rev-parse"}, repo.calls, "expected no further git call")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
}

func TestRun_fails_when_git_fails(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		fails string
	}{
		{name: "listing the files", args: nil, fails: "ls-files"},
		{name: "reading the commits", args: nil, fails: "log"},
		{name: "reading the commits two paths share", args: []string{"commits", "a", "tree"}, fails: "log"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			repo.fails = tt.fails
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.ErrorIs(t, err, errGit, "expected git's failure")
			_, usage := errors.AsType[usageError](err)
			require.False(t, usage, "expected no usage error, got %v", err)
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

// shortWriter takes left bytes and fails the write that goes past them.
type shortWriter struct{ left int }

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > w.left {
		return 0, errWrite
	}
	w.left -= len(p)
	return len(p), nil
}

func TestRun_returns_a_write_error(t *testing.T) {
	tests := []struct {
		name string
		args []string
		out  io.Writer
	}{
		{name: "for the first part", args: nil, out: fullWriter{}},
		{name: "for the hotspots after the tree", args: nil, out: &shortWriter{left: len(newRepoTree)}},
		{name: "for the hot mode", args: []string{"hot"}, out: fullWriter{}},
		{name: "for the folder pairs after the file pairs", args: []string{"pairs"}, out: &shortWriter{left: len("FILE PAIRS\nnone\n\n")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), tt.out, io.Discard)

			require.ErrorIs(t, err, errWrite, "expected the write error")
		})
	}
}

func TestRun_answers_a_mistake_in_the_command_line_with_the_usage(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "an unknown flag", args: []string{"--nope"}},
		{name: "two paths", args: []string{"a", "tree"}},
		{name: "two paths after the mode", args: []string{"tree", "a", "tree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			usage, ok := errors.AsType[usageError](err)
			require.True(t, ok, "expected a usage error, got %v", err)
			require.Contains(t, strings.ToLower(usage.Error()), "usage", "expected the usage in the message")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestExitStatus_tells_a_mistake_in_the_command_line_from_other_failures(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "no error", err: nil, want: 0},
		{name: "a usage error", err: usageError{msg: "unknown flag --nope"}, want: 2},
		{name: "any other error", err: errGit, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exitStatus(tt.err)

			require.Equal(t, tt.want, got, "expected the exit status for %v", tt.err)
		})
	}
}

func requireMentions(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		require.Contains(t, got, want, "expected the help to say %q", want)
	}
}

func TestRun_shows_the_help(t *testing.T) {
	tests := []struct {
		name string
		flag string
	}{
		{name: "for -h", flag: "-h"},
		{name: "for --help", flag: "--help"},
		{name: "for -help", flag: "-help"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run([]string{tt.flag}, repo.root, today, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the help to succeed")
			requireMentions(t, stderr.String(), "tree", "code", "tests", "docs", "files", "commits", "path", "largest", "places to look")
			usageLine, rest, _ := strings.Cut(stderr.String(), "\n")
			require.Regexp(t, `\bhot\b`, usageLine, "expected the usage to show the hot mode")
			require.Regexp(t, `\bhot\b`, rest, "expected the help to explain the hot mode")
			require.Regexp(t, `\bpairs\b`, usageLine, "expected the usage to show the pairs mode")
			require.Regexp(t, `\bpairs\b`, rest, "expected the help to explain the pairs mode")
			usageBlock, explained, _ := strings.Cut(stderr.String(), "\n\n")
			require.Contains(t, usageBlock, "sniff commits A B", "expected the usage to show the commits mode")
			require.Regexp(t, `\bcommits\s+(mode|A\s+B)\b`, explained, "expected the help to explain the commits mode")
			require.Regexp(t, `\b5\b`, rest, "expected the help to give the cutoff of shared commits")
			require.Regexp(t, `\b30%`, rest, "expected the help to give the cutoff percentage")
			require.Regexp(t, `\b30\s+(code\s+)?files\b`, rest, "expected the help to give the cutoff of files in a commit")
			requireMentions(t, stderr.String(), "--since", "2026-12-20", "14d")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}
