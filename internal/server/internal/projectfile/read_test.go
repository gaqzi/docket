package projectfile_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server/internal/projectfile"
)

// gitEnv runs git with no configuration but a name.
func gitEnv() []string {
	return append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
}

// realGit runs the git on the path, as the server does.
func realGit() projectfile.Git {
	return func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = gitEnv()
		return cmd.Output()
	}
}

// noGit fails the test when git is run, for a read that must not ask it.
func noGit(t *testing.T) projectfile.Git {
	t.Helper()
	return func(_ context.Context, dir string, args ...string) ([]byte, error) {
		t.Helper()
		t.Errorf("expected no git run, got git %v in %s", args, dir)
		return nil, errors.New("git is not to be run")
	}
}

// gitIn runs the real git in dir.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "expected git %v to work: %s", args, out)
}

// newProject makes a git work tree.
func newProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	return dir
}

// put writes a file of the directory, making its folders.
func put(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755), "expected the file's folders to be made")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644), "expected the file to be written")
}

// read plans the path as the server does and reads it through files and git.
func read(t *testing.T, reader *projectfile.Reader, project, asked string) projectfile.Answer {
	t.Helper()
	plan, refusal := projectfile.PlanPath(project, asked)
	require.Nil(t, refusal, "expected %s to be planned", asked)
	got, err := reader.Read(t.Context(), plan, project, asked)
	require.NoError(t, err, "expected %s to be answered", asked)
	return got
}

func shownText(text string) projectfile.Answer {
	return projectfile.Answer{Status: 200, Text: text}
}

func denied(status int, text string) projectfile.Answer {
	return projectfile.Answer{Status: status, Refusal: text}
}

// gitListing answers for a work tree at project whose ls-files of web/cart.go
// prints output.
func gitListing(t *testing.T, project, output string) projectfile.Git {
	t.Helper()
	top := []string{"rev-parse", "--show-toplevel"}
	list := []string{"--literal-pathspecs", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", "web/cart.go"}
	return func(_ context.Context, dir string, args ...string) ([]byte, error) {
		t.Helper()
		if dir != project {
			t.Errorf("expected git run in %s, got %s", project, dir)
		}
		if slices.Equal(args, top) {
			return []byte(project + "\n"), nil
		}
		if !slices.Equal(args, list) {
			t.Errorf("expected git %v, got %v", list, args)
		}
		return []byte(output), nil
	}
}

// failingGit is gitListing with web/cart.go listed, but the run with the
// argument failing returns cause.
func failingGit(t *testing.T, project, failing string, cause error) projectfile.Git {
	t.Helper()
	listing := gitListing(t, project, "web/cart.go\x00")
	return func(ctx context.Context, dir string, args ...string) ([]byte, error) {
		t.Helper()
		out, err := listing(ctx, dir, args...)
		if slices.Contains(args, failing) {
			return nil, cause
		}
		return out, err
	}
}

// failSecondLstat fails the second Lstat of name with err.
type failSecondLstat struct {
	projectfile.OS

	name  string
	err   error
	looks *int
}

func (f failSecondLstat) Lstat(dir *os.Root, name string) (fs.FileInfo, error) {
	if name == f.name {
		*f.looks++
		if *f.looks == 2 {
			return nil, f.err
		}
	}
	return f.OS.Lstat(dir, name)
}

func TestReader_Read_a_file_in_the_place_of_a_folder_of_the_path_is_not_found(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/a.txt", "plain")

	got := read(t, projectfile.NewReader(projectfile.OS{}, noGit(t)), shop, "tmp/a.txt/x")

	require.Equal(t, denied(404, "tmp/a.txt/x was not found in "+shop), got, "expected a path through a file to be not found")
}

func TestReader_Read_a_project_that_is_a_named_pipe_is_answered_at_once(t *testing.T) {
	t.Parallel()
	shop := filepath.Join(t.TempDir(), "shop")
	require.NoError(t, syscall.Mkfifo(shop, 0o644), "expected the pipe to be made")
	t.Cleanup(func() { freePipe(t, shop) })

	got := readWithin(t, 2*time.Second, projectfile.NewReader(projectfile.OS{}, noGit(t)), shop, "tmp/out.txt", shop)

	require.Equal(t, denied(500, "cannot open "+shop+": open "+shop+"/.: not a directory"), got, "expected a project that is a pipe to be refused")
}

func TestReader_Read_a_second_look_that_fails_answers_500_and_shows_nothing(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/sub/out.txt", "plain")
	cases := []struct {
		name   string
		failed string
		want   projectfile.Answer
	}{
		{"at a folder of the path", "sub", denied(500, "cannot look at tmp/sub/out.txt in "+shop+": disk gone")},
		{"at the file", "out.txt", denied(500, "cannot look at tmp/sub/out.txt: disk gone")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := failSecondLstat{name: c.failed, err: errors.New("disk gone"), looks: new(int)}

			got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/sub/out.txt")

			require.Equal(t, c.want, got, "expected the failed look to be answered")
		})
	}
}

func TestReader_Read_returns_a_GitError_and_no_answer_when_git_fails(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	put(t, project, "web/cart.go", "package cart")
	cases := []struct {
		name    string
		failing string
	}{
		{"at rev-parse", "rev-parse"},
		{"at ls-files", "ls-files"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("git broke")
			reader := projectfile.NewReader(projectfile.OS{}, failingGit(t, project, c.failing, cause))
			plan, refusal := projectfile.PlanPath(project, "web/cart.go")
			require.Nil(t, refusal, "expected web/cart.go to be planned")

			got, err := reader.Read(t.Context(), plan, project, "web/cart.go")

			var failed *projectfile.GitError
			require.ErrorAs(t, err, &failed, "expected a GitError from the failed git run")
			require.ErrorIs(t, err, cause, "expected what git returned to stay reachable")
			require.Equal(t, project, failed.Dir, "expected the folder git ran in")
			require.Equal(t, projectfile.Answer{}, got, "expected no answer")
		})
	}
}

func TestReader_Read_shows_a_file_git_lists_once_or_once_per_stage_and_no_other(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	put(t, project, "web/cart.go", "package cart")
	shown := shownText("package cart")
	refused := denied(403, "web/cart.go is not a file git shows in "+project)
	cases := []struct {
		name   string
		output string
		want   projectfile.Answer
	}{
		{"the path once", "web/cart.go\x00", shown},
		{"nothing", "", refused},
		{"the path three times", "web/cart.go\x00web/cart.go\x00web/cart.go\x00", shown},
		{"another path only", "web/other.go\x00", refused},
		{"the path and another", "web/cart.go\x00web/other.go\x00", refused},
		{"the path without its NUL", "web/cart.go", refused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			reader := projectfile.NewReader(projectfile.OS{}, gitListing(t, project, c.output))

			got := read(t, reader, project, "web/cart.go")

			require.Equal(t, c.want, got, "expected this answer when git lists %q", c.output)
		})
	}
}
