package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// repository is a real one in a temporary folder, on main, whose branch fonts
// is checked out nowhere and has one commit made before main's newest. env
// keeps git away from the user's and the machine's config.
type repository struct {
	dir string
	env []string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	root := t.TempDir()
	config := filepath.Join(root, "gitconfig")
	writeTo(t, config, "[user]\n\tname = Shop\n\temail = shop@example.com\n[commit]\n\tgpgsign = false\n")
	r := repository{dir: filepath.Join(root, "shop"), env: []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + root,
		"GIT_CONFIG_GLOBAL=" + config,
		"GIT_CONFIG_NOSYSTEM=1",
	}}
	require.NoError(t, os.MkdirAll(filepath.Join(r.dir, "script"), 0o700), "expected the repository's folder")
	r.git(t, "init", "-q", "-b", "main")
	r.commit(t, "script/test", "#!/bin/sh\nexit 0\n", "initial")
	r.git(t, "switch", "-q", "-c", "fonts")
	r.commit(t, "fonts.txt", "serif\n", "fonts")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "prices.txt", "apple 2\n", "newest")
	return r
}

func writeTo(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "expected %s to be written", path)
}

// git runs git in the repository and returns what it wrote, without the last
// newline.
func (r repository) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = r.dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "expected git %v to succeed, got:\n%s", args, out)
	return strings.TrimSuffix(string(out), "\n")
}

func (r repository) commit(t *testing.T, path, content, subject string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, path), []byte(content), 0o700), "expected %s to be written", path)
	r.git(t, "add", "-A")
	r.git(t, "commit", "-q", "-m", subject)
}

// With the branch in no worktree, git's rebase.updateRefs would move it.
func TestLand_leaves_the_branch_where_it_was_with_rebase_updateRefs(t *testing.T) {
	r := newRepository(t)
	r.git(t, "config", "rebase.updateRefs", "true")
	fonts := r.git(t, "rev-parse", "fonts")
	passes := func(string, string) (verdict, error) { return verdict{passed: true, runs: 1}, nil }

	got, err := land(gitWith(t.Context(), r.env), passes, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: r.git(t, "rev-parse", "main"), Tests: 1}, got, "expected the landed outcome")
	require.Equal(t, fonts, r.git(t, "rev-parse", "fonts"), "expected fonts where it was")
}

func TestLand_lands_a_branch_holding_a_merge_without_it_with_rebase_rebaseMerges(t *testing.T) {
	r := newRepository(t)
	r.git(t, "config", "rebase.rebaseMerges", "true")
	r.git(t, "switch", "-q", "-c", "icons", "fonts")
	r.commit(t, "icons.txt", "star\n", "icons")
	r.git(t, "switch", "-q", "fonts")
	r.commit(t, "sizes.txt", "12\n", "sizes")
	r.git(t, "merge", "-q", "--no-ff", "-m", "merge icons", "icons")
	r.git(t, "switch", "-q", "main")
	passes := func(string, string) (verdict, error) { return verdict{passed: true, runs: 1}, nil }

	_, err := land(gitWith(t.Context(), r.env), passes, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Empty(t, r.git(t, "rev-list", "--merges", "main"), "expected no merge commit on main")
}

// refs is where main, fonts and the main checkout's HEAD are, and what HEAD
// names.
func (r repository) refs(t *testing.T) string {
	t.Helper()
	return r.git(t, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads") + "\n" +
		r.git(t, "rev-parse", "HEAD") + " " + r.git(t, "rev-parse", "--symbolic-full-name", "HEAD")
}

// path is the main checkout's folder, as git names it.
func (r repository) path(t *testing.T) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(r.dir)
	require.NoError(t, err, "expected the main checkout's real path")
	return path
}

// write writes a file of the main checkout, and the folders it needs.
func (r repository) write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(r.dir, path)), 0o700), "expected the folder of %s", path)
	writeTo(t, filepath.Join(r.dir, path), content)
}

// files is what every file of the main checkout holds, git's own folders left
// out.
func (r repository) files(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(r.dir, func(path string, entry fs.DirEntry, err error) error {
		t.Helper()
		if err != nil {
			return fmt.Errorf("walk %s: %w", path, err)
		}
		if entry.IsDir() {
			return skipGit(entry.Name())
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		files[strings.TrimPrefix(path, r.dir+string(filepath.Separator))] = string(content)
		return nil
	})
	require.NoError(t, err, "expected the files to be listed")
	return files
}

func skipGit(folder string) error {
	if folder == ".git" {
		return fs.SkipDir
	}
	return nil
}

// newWorkRepository is a repository whose branch fonts changes a.txt, adds
// f.txt and sub/n.txt and renames old.txt, and leaves z.txt.
// Its script/test adds a line to the file runs, outside the repository, and
// then does during, in which $shop is the main checkout.
func newWorkRepository(t *testing.T, during string) (repository, string) {
	t.Helper()
	r := newRepository(t)
	runs := filepath.Join(t.TempDir(), "runs")
	r.write(t, "a.txt", "1\n")
	r.write(t, "z.txt", "1\n")
	r.commit(t, "old.txt", "1\n", "files")
	r.commit(t, "script/test", fmt.Sprintf("#!/bin/sh\nshop='%s'\necho run >>'%s'\n%s\n", r.path(t), runs, during), "record the runs")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.git(t, "mv", "old.txt", "new.txt")
	r.write(t, "a.txt", "2\n")
	r.write(t, "sub/n.txt", "fonts\n")
	r.commit(t, "f.txt", "fonts\n", "fonts")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "prices.txt", "apple 3\n", "newer")
	return r, runs
}

// runCount is how many times the script/test of a work repository ran.
func runCount(t *testing.T, runs string) int {
	t.Helper()
	content, err := os.ReadFile(runs)
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	require.NoError(t, err, "expected the runs to be read")
	return strings.Count(string(content), "\n")
}

func TestRun_refuses_a_call_with_nothing_to_try(t *testing.T) {
	for _, tc := range []struct {
		name    string
		arrange func(*testing.T, repository)
		branch  string
		reason  string // {shop} stands for the main checkout's folder
	}{
		{
			name:    "main itself is given",
			arrange: func(*testing.T, repository) {},
			branch:  "main",
			reason:  "main cannot be landed on main",
		},
		{
			name: "only a branch below the given name is there",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "branch", "nope/x", "fonts")
			},
			branch: "nope",
			reason: "there is no branch nope",
		},
		{
			name: "main has no script of checks, though the branch has one",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "rm", "-q", "script/test")
				r.git(t, "commit", "-q", "-m", "no script")
			},
			branch: "fonts",
			reason: "main has no script/test",
		},
		{
			name: "main's script of checks is a folder",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "rm", "-q", "script/test")
				r.write(t, "script/test/unit", "#!/bin/sh\n")
				r.git(t, "add", "-A")
				r.git(t, "commit", "-q", "-m", "a folder of tests")
			},
			branch: "fonts",
			reason: "main has no script/test",
		},
		{
			name: "the main checkout has another branch checked out",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "switch", "-q", "-c", "cart")
			},
			branch: "fonts",
			reason: "{shop} has cart checked out, not main",
		},
		{
			name: "the main checkout has a commit checked out",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "switch", "-q", "--detach", "main")
			},
			branch: "fonts",
			reason: "{shop} has no branch checked out",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepository(t)
			tc.arrange(t, r)
			refs, worktrees, cache := r.refs(t), r.git(t, "worktree", "list", "--porcelain"), t.TempDir()
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, tc.branch}, r.env, cacheIn(cache), &stdout, &stderr)

			require.Equal(t, 2, status, "expected exit status 2, stdout %q, stderr %q", stdout.String(), stderr.String())
			require.Equal(t, strings.ReplaceAll(tc.reason, "{shop}", r.path(t)), lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.NoDirExists(t, filepath.Join(cache, "land-branches"), "expected no worktree, no log and so no run of script/test")
			require.Equal(t, refs, r.refs(t), "expected every branch and HEAD where it was")
			require.Equal(t, worktrees, r.git(t, "worktree", "list", "--porcelain"), "expected no worktree made")
		})
	}
}

func TestRun_refuses_a_folder_that_is_in_no_repository_by_its_full_path(t *testing.T) {
	notes, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "expected the temporary folder's real path")
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + notes, "GIT_CONFIG_NOSYSTEM=1"}
	t.Chdir(notes)
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"fonts"}, env, cacheIn(t.TempDir()), &stdout, &stderr)

	require.Equal(t, 2, status, "expected exit status 2, stderr %q", stderr.String())
	require.Equal(t, notes+" is not in a git repository", lastLine(stderr.String()), "expected the reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
}

func TestRun_stops_when_git_cannot_look_for_a_repository(t *testing.T) {
	r := newRepository(t)
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", filepath.Join(r.dir, "gone"), "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
	require.Regexp(t, `\Afatal: cannot change to `, lastLine(stderr.String()), "expected git's reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
}

// With the recorded resolution staged, no file would be left in conflict.
func TestLand_says_conflict_where_rerere_has_a_recorded_resolution(t *testing.T) {
	r := newRepository(t)
	r.git(t, "config", "rerere.enabled", "true")
	r.git(t, "config", "rerere.autoupdate", "true")
	r.commit(t, "fonts.txt", "slab\n", "other fonts")
	r.git(t, "switch", "-q", "-c", "practice", "fonts")
	r.gitStops(t, "rebase", "main")
	r.write(t, "fonts.txt", "serif slab\n")
	r.git(t, "add", "fonts.txt")
	r.git(t, "-c", "core.editor=true", "rebase", "--continue")
	r.git(t, "switch", "-q", "main")
	onto := r.git(t, "rev-parse", "main")
	unwanted := func(string, string) (verdict, error) {
		t.Errorf("expected no check of a branch that conflicts")
		return verdict{}, errors.New("unwanted check")
	}

	got, err := land(gitWith(t.Context(), r.env), unwanted, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected a conflict to be no error")
	require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: onto, Files: []string{"fonts.txt"}}, got, "expected the conflict outcome")
}

// gitStops runs a git command in the repository that must fail.
func (r repository) gitStops(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = r.dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	require.Error(t, err, "expected git %v to stop, got:\n%s", args, out)
}

func TestRun_stops_when_a_hook_refuses_the_rebase(t *testing.T) {
	r := newRepository(t)
	require.NoError(t, os.WriteFile(filepath.Join(r.dir, ".git", "hooks", "pre-rebase"), []byte("#!/bin/sh\nexit 1\n"), 0o700), "expected the hook")
	refs, worktrees := r.refs(t), r.git(t, "worktree", "list", "--porcelain")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
	require.Regexp(t, `\Aerror: The pre-rebase hook refused to rebase`, lastLine(stderr.String()), "expected git's reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
	require.Equal(t, refs, r.refs(t), "expected every branch and HEAD where it was")
	require.Equal(t, worktrees, r.git(t, "worktree", "list", "--porcelain"), "expected no worktree left")
}

func TestRun_stops_before_the_checks_at_uncommitted_work_the_branch_would_overwrite(t *testing.T) {
	for _, tc := range []struct {
		name      string
		autoStash string // merge.autoStash in the owner's settings
		arrange   func(*testing.T, repository)
		reason    string // {shop} stands for the main checkout's folder
	}{
		{
			name:      "an edit of a file the branch changes",
			autoStash: "false",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.write(t, "a.txt", "mine\n")
			},
			reason: "a.txt has uncommitted changes in {shop}",
		},
		{
			name:      "such an edit with merge.autoStash",
			autoStash: "true",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.write(t, "a.txt", "mine\n")
			},
			reason: "a.txt has uncommitted changes in {shop}",
		},
		{
			name:      "a staged edit",
			autoStash: "false",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.write(t, "a.txt", "mine\n")
				r.git(t, "add", "a.txt")
			},
			reason: "a.txt has uncommitted changes in {shop}",
		},
		{
			name:      "a staged rename of a file the branch changes",
			autoStash: "false",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "mv", "a.txt", "mine.txt")
			},
			reason: "a.txt has uncommitted changes in {shop}",
		},
		{
			name:      "a new file where the branch adds one, with merge.autoStash",
			autoStash: "true",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.write(t, "f.txt", "mine\n")
			},
			reason: "f.txt has uncommitted changes in {shop}",
		},
		{
			name:      "an ignored file where the branch adds one",
			autoStash: "false",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.write(t, ".git/info/exclude", "f.txt\n")
				r.write(t, "f.txt", "mine\n")
			},
			reason: "f.txt has uncommitted changes in {shop}",
		},
		{
			name:      "several files, one of them one the branch renames",
			autoStash: "false",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.write(t, "old.txt", "mine\n")
				r.write(t, "f.txt", "mine\n")
				r.write(t, "z.txt", "mine\n")
			},
			reason: "f.txt, old.txt have uncommitted changes in {shop}",
		},
		{
			name:      "a repository of its own where the branch adds a file",
			autoStash: "false",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "init", "-q", "sub")
				r.write(t, "sub/mine.txt", "mine\n")
			},
			reason: "sub has uncommitted changes in {shop}",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, runs := newWorkRepository(t, "")
			r.git(t, "config", "merge.autoStash", tc.autoStash)
			tc.arrange(t, r)
			refs, files, worktrees := r.refs(t), r.files(t), r.git(t, "worktree", "list", "--porcelain")
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stdout %q, stderr %q", stdout.String(), stderr.String())
			require.Equal(t, strings.ReplaceAll(tc.reason, "{shop}", r.path(t)), lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, 0, runCount(t, runs), "expected script/test not run")
			require.Equal(t, refs, r.refs(t), "expected every branch and HEAD where it was")
			require.Equal(t, files, r.files(t), "expected the main checkout's files kept")
			require.Equal(t, worktrees, r.git(t, "worktree", "list", "--porcelain"), "expected no worktree left")
		})
	}
}

func TestRun_lands_beside_uncommitted_work_the_branch_does_not_touch(t *testing.T) {
	for _, tc := range []struct {
		name      string
		autoStash string
		path      string
		status    string // git's status of the main checkout afterwards
	}{
		{name: "an edit of another file", autoStash: "false", path: "z.txt", status: " M z.txt"},
		{name: "such an edit with merge.autoStash", autoStash: "true", path: "z.txt", status: " M z.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, runs := newWorkRepository(t, "")
			r.git(t, "config", "merge.autoStash", tc.autoStash)
			r.write(t, tc.path, "mine\n")
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

			require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
			require.Empty(t, stderr.String(), "expected nothing on stderr")
			require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
			require.Equal(t, "fonts", r.git(t, "log", "-1", "--format=%s", "main"), "expected fonts on main")
			require.Equal(t, "mine\n", r.files(t)[tc.path], "expected the uncommitted work kept")
			require.Equal(t, tc.status, r.git(t, "status", "--porcelain"), "expected it still not committed")
		})
	}
}

// What is done in the main checkout while script/test runs is found only when
// main is to be moved.
func TestRun_moves_nothing_over_what_was_done_during_the_checks(t *testing.T) {
	for _, tc := range []struct {
		name   string
		during string // shell, in which $shop is the main checkout
		path   string
		want   string // what path holds afterwards
		reason string // a pattern
	}{
		{
			name:   "an edit, with merge.autoStash",
			during: `echo mine >"$shop/a.txt"`,
			path:   "a.txt",
			want:   "mine\n",
			reason: `\Aerror: Your local changes to the following files would be overwritten by merge`,
		},
		{
			name:   "an ignored file",
			during: `echo f.txt >>"$shop/.git/info/exclude"; echo mine >"$shop/f.txt"`,
			path:   "f.txt",
			want:   "mine\n",
			reason: `\Aerror: The following untracked working tree files would be overwritten by merge`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, runs := newWorkRepository(t, tc.during)
			r.git(t, "config", "merge.autoStash", "true")
			main, worktrees := r.git(t, "rev-parse", "main"), r.git(t, "worktree", "list", "--porcelain")
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stdout %q, stderr %q", stdout.String(), stderr.String())
			require.Regexp(t, tc.reason, lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
			require.Equal(t, main, r.git(t, "rev-parse", "main"), "expected main where it was")
			require.Equal(t, tc.want, r.files(t)[tc.path], "expected the file as it was left")
			require.Equal(t, worktrees, r.git(t, "worktree", "list", "--porcelain"), "expected no worktree left")
		})
	}
}

// newSubmoduleRepository is a repository whose main has the submodule lib,
// which the branch fonts replaces with a file, with git told by setting before
// that. The main checkout has lib
// checked out, and its script/test adds a line to the file runs.
func newSubmoduleRepository(t *testing.T, setting []string) (repository, string) {
	t.Helper()
	r, library := newRepository(t), newRepository(t)
	runs := filepath.Join(t.TempDir(), "runs")
	r.commit(t, "script/test", fmt.Sprintf("#!/bin/sh\necho run >>'%s'\n", runs), "record the runs")
	r.git(t, "-c", "protocol.file.allow=always", "submodule", "add", "-q", library.dir, "lib")
	r.git(t, setting...)
	r.git(t, "add", "-A")
	r.git(t, "commit", "-q", "-m", "add lib")
	fonts := filepath.Join(t.TempDir(), "fonts")
	r.git(t, "worktree", "add", "-q", "-B", "fonts", fonts, "main")
	r.git(t, "-C", fonts, "rm", "-q", "lib")
	writeTo(t, filepath.Join(fonts, "lib"), "fonts\n")
	r.git(t, "-C", fonts, "add", "-A")
	r.git(t, "-C", fonts, "commit", "-q", "-m", "a file for lib")
	r.git(t, "worktree", "remove", fonts)
	r.commit(t, "prices.txt", "apple 3\n", "newer")
	return r, runs
}

// git status can be told to leave a submodule's uncommitted work out, and git
// merge then deletes it with the submodule's folder.
func TestRun_stops_at_uncommitted_work_in_a_submodule_that_git_is_told_to_ignore(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setting []string // the git command that sets it
	}{
		{name: "by .gitmodules", setting: []string{"config", "-f", ".gitmodules", "submodule.lib.ignore", "all"}},
		{name: "by diff.ignoreSubmodules", setting: []string{"config", "diff.ignoreSubmodules", "all"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, runs := newSubmoduleRepository(t, tc.setting)
			r.write(t, "lib/mine.txt", "mine\n")
			refs, files := r.refs(t), r.files(t)
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stdout %q, stderr %q", stdout.String(), stderr.String())
			require.Equal(t, "lib has uncommitted changes in "+r.path(t), lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, 0, runCount(t, runs), "expected script/test not run")
			require.Equal(t, refs, r.refs(t), "expected every branch and HEAD where it was")
			require.Equal(t, files, r.files(t), "expected the main checkout's files kept")
		})
	}
}
