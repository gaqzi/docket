package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var errGit = errors.New("git failed")

// standIn is the repo git is stood in for: its root on disk, the paths git
// lists, what git log prints, and the subcommand that fails.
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
	err := os.Chmod(dir, 0)
	require.NoError(t, err, "expected the folder to be closed")
	t.Cleanup(func() {
		err := os.Chmod(dir, 0o700)
		require.NoError(t, err, "expected the folder to be opened again")
	})
	return dir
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
		log: "\x00\x00\na/x.go\x00" + "\x00\x00\na/x.go\x00top.go\x00" + "\x00\x00\na/gone.go\x00",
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
			requireArgs(t, args, "-z", "--no-merges", "--no-renames", "--name-only", "--format=%x00", "HEAD")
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

func requireDir(t *testing.T, want, got string) {
	t.Helper()
	require.Equal(t, want, got, "expected the folder git runs in")
}

// shownPaths is the path column of the rows of a tree.
func shownPaths(t *testing.T, stdout string) []string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	require.Greater(t, len(lines), 2, "expected a tree with rows, got %q", stdout)
	var paths []string
	for _, line := range lines[2:] {
		fields := strings.Fields(line)
		require.Greater(t, len(fields), 5, "expected a row, got %q", line)
		paths = append(paths, fields[5])
	}
	return paths
}

func TestRun_prints_the_tree_of_the_counted_files(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "without a mode", args: nil},
		{name: "with the tree mode alone", args: []string{"tree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run(tt.args, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the run to succeed")
			require.Equal(t, "TREE\n"+
				"code  tests  docs  files  commits  path   largest\n"+
				"   6      1     0      4        2  total  top.go 3\n"+
				"   2      1     0      2        2  a      a/x.go 2\n"+
				"   1      0     0      1        0  tree   tree/t.go 1\n", stdout.String(), "expected the tree")
		})
	}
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

			err := run(tt.args, dir, repo.git(t, dir), &stdout, &stderr)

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

	err := run([]string{"."}, dir, repo.git(t, dir), &stdout, &stderr)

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

			err := run([]string{path}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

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
		path  string
		wants []string
	}{
		{name: "a mistyped folder", path: "internal/sever", wants: []string{"internal/sever", missing}},
		{name: "an empty path", path: "", wants: []string{missing}},
		{name: "a path outside the repo", path: "..", wants: []string{"..", outside}},
		{name: "an untracked file", path: "untracked.go", wants: []string{"untracked.go", uncounted}},
		{name: "a lockfile", path: "sum/go.sum", wants: []string{"sum/go.sum", uncounted}},
		{name: "a folder of a lockfile only", path: "sum", wants: []string{"sum", uncounted}},
		{name: "a symlink", path: "a/link.go", wants: []string{"a/link.go", uncounted}},
		{name: "a folder replaced by a symlink", path: "old", wants: []string{"old", uncounted}},
		{name: "a name with a control character", path: "no\nsuch", wants: []string{`"no\nsuch"`, missing}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			var stdout, stderr strings.Builder

			err := run([]string{tt.path}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			requireRefusal(t, err, tt.wants...)
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_stops_when_git_finds_no_repo(t *testing.T) {
	repo := newRepo(t)
	repo.fails = "rev-parse"
	var stdout, stderr strings.Builder

	err := run(nil, repo.root, repo.git(t, repo.root), &stdout, &stderr)

	require.ErrorIs(t, err, errGit, "expected git's failure")
	_, usage := errors.AsType[usageError](err)
	require.False(t, usage, "expected no usage error, got %v", err)
	require.Equal(t, []string{"rev-parse"}, repo.calls, "expected no further git call")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
}

func TestRun_fails_when_git_fails(t *testing.T) {
	tests := []struct {
		name  string
		fails string
	}{
		{name: "listing the files", fails: "ls-files"},
		{name: "reading the commits", fails: "log"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			repo.fails = tt.fails
			var stdout, stderr strings.Builder

			err := run(nil, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			require.ErrorIs(t, err, errGit, "expected git's failure")
			_, usage := errors.AsType[usageError](err)
			require.False(t, usage, "expected no usage error, got %v", err)
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}

func TestRun_returns_a_write_error(t *testing.T) {
	repo := newRepo(t)

	err := run(nil, repo.root, repo.git(t, repo.root), fullWriter{}, io.Discard)

	require.ErrorIs(t, err, errWrite, "expected the write error")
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

			err := run(tt.args, repo.root, repo.git(t, repo.root), &stdout, &stderr)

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

			err := run([]string{tt.flag}, repo.root, repo.git(t, repo.root), &stdout, &stderr)

			require.NoError(t, err, "expected the help to succeed")
			requireMentions(t, stderr.String(), "tree", "code", "tests", "docs", "files", "commits", "path", "largest", "places to look")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
		})
	}
}
