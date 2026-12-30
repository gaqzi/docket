package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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

// The driver is named by a relative path, so git runs the file of that name in
// the folder it merges in. The branch has the old one, which keeps main's side.
func TestLand_lands_by_main_s_copy_of_a_merge_driver_named_by_a_relative_path(t *testing.T) {
	r := newRepository(t)
	r.git(t, "config", "merge.docs.driver", "./script/merge-doc %A %O %B")
	r.commit(t, ".gitattributes", "doc.txt merge=docs\n", "merge doc.txt by a driver")
	r.commit(t, "script/merge-doc", "#!/bin/sh\nexit 0\n", "a driver that keeps main's side")
	r.commit(t, "doc.txt", "one\ntwo\nthree\nfour\nfive\n", "add doc")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "doc.txt", "ONE\ntwo\nthree\nfour\nfive\n", "the branch's line")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "script/merge-doc", "#!/bin/sh\nexec git merge-file \"$1\" \"$2\" \"$3\"\n", "a driver that merges")
	r.commit(t, "doc.txt", "one\ntwo\nthree\nfour\nFIVE\n", "main's line")
	passes := func(string, string) (verdict, error) { return verdict{passed: true, runs: 1}, nil }

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), passes, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, "ONE\ntwo\nthree\nfour\nFIVE", r.git(t, "show", "main:doc.txt"), "expected both lines on main")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: r.git(t, "rev-parse", "main"), Tests: 1}, got, "expected the landed outcome")
}

func TestLand_tests_and_lands_a_branch_already_on_top_of_main_as_the_commit_it_is(t *testing.T) {
	r := newRepository(t)
	r.git(t, "rebase", "-q", "main", "fonts")
	r.git(t, "switch", "-q", "main")
	fonts := r.git(t, "rev-parse", "fonts")
	tested := ""
	passes := func(tree, _ string) (verdict, error) {
		tested = r.git(t, "-C", tree, "rev-parse", "HEAD")
		return verdict{passed: true, runs: 1}, nil
	}

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), passes, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, fonts, tested, "expected the checks to see the branch's own commit")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: fonts, Tests: 1}, got, "expected the branch's own commit landed")
}

// With the branch in no worktree, git's rebase.updateRefs would move it.
func TestLand_leaves_the_branch_where_it_was_with_rebase_updateRefs(t *testing.T) {
	r := newRepository(t)
	r.git(t, "config", "rebase.updateRefs", "true")
	fonts := r.git(t, "rev-parse", "fonts")
	passes := func(string, string) (verdict, error) { return verdict{passed: true, runs: 1}, nil }

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), passes, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: r.git(t, "rev-parse", "main"), Tests: 1}, got, "expected the landed outcome")
	require.Equal(t, fonts, r.git(t, "rev-parse", "fonts"), "expected fonts where it was")
}

// main has a merge commit when the run begins, and the checks move main back
// to before it, so that the next rebase would leave it out.
func TestLand_stops_at_a_merge_commit_once_the_checks_have_moved_main_back_past_it(t *testing.T) {
	r := newRepository(t)
	before := r.git(t, "rev-parse", "main")
	r.git(t, "switch", "-q", "-c", "icons")
	r.commit(t, "icons.txt", "star\n", "icons")
	r.git(t, "switch", "-q", "main")
	r.git(t, "merge", "-q", "--no-ff", "-m", "merge icons", "icons")
	merged := r.git(t, "rev-parse", "main")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "fonts.txt", "serif\n", "fonts")
	r.git(t, "switch", "-q", "main")
	runs, cache := 0, t.TempDir()
	movesMainBack := func(string, string) (verdict, error) {
		runs++
		r.git(t, "reset", "-q", "--hard", before)
		return verdict{passed: true, runs: 1}, nil
	}

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), movesMainBack, withSignals(realLook()), &workLock{}, cache, r.dir, "fonts", io.Discard)

	reason := "fonts has a merge commit, " + merged[:8] + ". Rebase it on main without losing what that commit changed"
	require.Error(t, err, "expected the run stopped at the merge commit")
	require.Equal(t, reason, lastLine(err.Error()), "expected the reason last")
	require.Equal(t, statusStopped, errorStatus(err), "expected status 4, not a refusal")
	require.Equal(t, outcome{}, got, "expected no outcome")
	require.Equal(t, 1, runs, "expected one run of the checks")
	require.Equal(t, before, r.git(t, "rev-parse", "main"), "expected main where the checks moved it")
	require.Empty(t, r.git(t, "rev-list", "--merges", "main"), "expected no merge commit on main")
	trees, err := filepath.Glob(filepath.Join(cache, "land-branches", "*", "tree"))
	require.NoError(t, err, "expected the worktrees to be listed")
	require.Empty(t, trees, "expected the worktree removed")
}

// With rebase.rebaseMerges, a rebase of a branch that shares no commit with
// main makes a commit that is not on main.
func TestLand_lands_a_branch_that_shares_no_commit_with_main_with_rebase_rebaseMerges(t *testing.T) {
	r := newRepository(t)
	r.git(t, "config", "rebase.rebaseMerges", "true")
	r.git(t, "switch", "-q", "--orphan", "icons")
	r.commit(t, "icons.txt", "star\n", "add a star")
	r.commit(t, "icons.txt", "moon\n", "change to a moon")
	r.git(t, "switch", "-q", "main")
	passes := func(string, string) (verdict, error) { return verdict{passed: true, runs: 1}, nil }

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), passes, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "icons", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "icons", Commit: r.git(t, "rev-parse", "main"), Tests: 1}, got, "expected the landed outcome")
	require.Equal(t, "change to a moon\nadd a star\nnewest\ninitial", r.git(t, "log", "--format=%s", "main"), "expected the two commits on main's newest")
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
		reason  string // {shop} stands for the main checkout's folder, {merge} for the commit before fonts' last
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
			name: "the branch has merged main into itself twice and gone on",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.git(t, "switch", "-q", "fonts")
				r.git(t, "merge", "-q", "--no-ff", "-m", "merge main", "main")
				r.git(t, "switch", "-q", "main")
				r.commit(t, "prices.txt", "apple 3\n", "newer")
				r.git(t, "switch", "-q", "fonts")
				r.git(t, "merge", "-q", "--no-ff", "--no-commit", "main")
				r.commit(t, "labels.txt", "kg\n", "merge main again")
				r.commit(t, "sizes.txt", "12\n", "sizes")
				r.git(t, "switch", "-q", "main")
			},
			branch: "fonts",
			reason: "fonts has a merge commit, {merge}. Rebase it on main without losing what that commit changed",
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

			status := run(t.Context(), []string{"--repo", r.dir, tc.branch}, r.env, cacheIn(cache), ample, &stdout, &stderr)

			require.Equal(t, 2, status, "expected exit status 2, stdout %q, stderr %q", stdout.String(), stderr.String())
			want := strings.NewReplacer("{shop}", r.path(t), "{merge}", r.git(t, "rev-parse", "fonts~1")[:8]).Replace(tc.reason)
			require.Equal(t, want, lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.NoDirExists(t, treeIn(t, cache, r), "expected no worktree")
			require.NoDirExists(t, filepath.Join(filepath.Dir(treeIn(t, cache, r)), "logs"), "expected no log and so no run of script/test")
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
	cache := t.TempDir()
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"fonts"}, env, cacheIn(cache), ample, &stdout, &stderr)

	require.Equal(t, 2, status, "expected exit status 2, stderr %q", stderr.String())
	require.Equal(t, notes+" is not in a git repository", lastLine(stderr.String()), "expected the reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
	require.NoDirExists(t, filepath.Join(cache, "land-branches"), "expected no lock taken, and so no wait")
}

func TestRun_stops_when_git_cannot_look_for_a_repository(t *testing.T) {
	r := newRepository(t)
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", filepath.Join(r.dir, "gone"), "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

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

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), unwanted, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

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

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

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

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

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

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

			require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
			require.Empty(t, stderr.String(), "expected nothing on stderr")
			require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
			require.Equal(t, "fonts", r.git(t, "log", "-1", "--format=%s", "main"), "expected fonts on main")
			require.Equal(t, "mine\n", r.files(t)[tc.path], "expected the uncommitted work kept")
			require.Equal(t, tc.status, r.git(t, "status", "--porcelain"), "expected it still not committed")
		})
	}
}

// git merge would do each of these without a word: stash the edit and leave it
// in conflict, or overwrite the ignored file.
func TestMoveMain_keeps_main_and_the_file_that_the_merge_would_change(t *testing.T) {
	for _, tc := range []struct {
		name      string
		autoStash string // merge.autoStash in the owner's settings
		exclude   string // the main checkout's own list of ignored files
		path      string // written before the merge, and fonts changes or adds it
	}{
		{name: "an edit, with merge.autoStash", autoStash: "true", exclude: "", path: "a.txt"},
		{name: "an ignored file", autoStash: "false", exclude: "f.txt\n", path: "f.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newWorkRepository(t, "")
			r.git(t, "rebase", "-q", "main", "fonts")
			r.git(t, "switch", "-q", "main")
			r.git(t, "config", "merge.autoStash", tc.autoStash)
			r.write(t, ".git/info/exclude", tc.exclude)
			r.write(t, tc.path, "mine\n")
			onto, tested := r.git(t, "rev-parse", "main"), r.git(t, "rev-parse", "fonts")

			overtaken, err := moveMain(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), places{main: r.dir, tree: r.dir}, onto, tested, io.Discard)

			require.Error(t, err, "expected the merge to be refused")
			require.False(t, overtaken, "expected no new try, as main has not moved")
			require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
			require.Equal(t, "mine\n", r.files(t)[tc.path], "expected the file as it was left")
		})
	}
}

// The commit to main comes after the last read of main, so only git's own
// refusal of the fast-forward can see it.
func TestLand_tests_again_when_git_refuses_to_move_a_main_that_just_moved(t *testing.T) {
	r := newRepository(t)
	realGit := gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup)
	moved := false
	movingBeforeMerge := func(dir string, args ...string) ([]byte, error) {
		t.Helper()
		commitBeforeFirstMerge(t, r, args[0], &moved)
		return realGit(dir, args...)
	}
	runs := 0
	passes := func(string, string) (verdict, error) {
		runs++
		return verdict{passed: true, runs: 1}, nil
	}

	got, err := land(t.Context(), movingBeforeMerge, passes, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to land")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: r.git(t, "rev-parse", "main"), Tests: 2}, got, "expected the landed outcome")
	require.Equal(t, 2, runs, "expected two runs of the checks")
	require.Equal(t, "fonts\nAdd the cart\nnewest\ninitial", r.git(t, "log", "--format=%s", "main"), "expected fonts on top of the other commit")
}

// commitBeforeFirstMerge commits to main when command is the first merge.
func commitBeforeFirstMerge(t *testing.T, r repository, command string, done *bool) {
	t.Helper()
	if command != "merge" || *done {
		return
	}
	*done = true
	r.commit(t, "cart.txt", "cart\n", "Add the cart")
}

// duringFirstRun is shell for the script/test of a work repository that does
// first in its first run only, and then what later says in the ones after it.
// Each run adds the commit it is on to the file heads, beside the repository.
func duringFirstRun(first, later string) string {
	return `git rev-parse HEAD >>"$shop/../heads"
if [ ! -e "$shop/../ran" ]; then
: >"$shop/../ran"
` + first + `
else
` + later + `
fi`
}

// commitToMain is shell that commits a file to main in the main checkout.
// script/test has no GIT_ variables, so the commit is told who makes it.
func commitToMain(path, subject string) string {
	return fmt.Sprintf(`echo theirs >"$shop/%[1]s"
git -C "$shop" add %[1]s
git -C "$shop" -c user.name=Other -c user.email=other@example.com -c commit.gpgsign=false commit -q -m '%[2]s'`, path, subject)
}

// beside is what the file name beside the repository holds.
func (r repository) beside(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(filepath.Dir(r.dir), name))
	require.NoError(t, err, "expected %s to be read", name)
	return string(content)
}

func TestRun_tests_again_on_the_new_main_when_main_moves_during_the_checks(t *testing.T) {
	r, runs := newWorkRepository(t, duringFirstRun(commitToMain("cart.txt", "Add the cart"), ":"))
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	landed := r.git(t, "rev-parse", "main")
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+landed+`","tests":2}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 2, runCount(t, runs), "expected script/test run twice")
	heads := strings.Fields(r.beside(t, "heads"))
	require.Equal(t, landed, heads[len(heads)-1], "expected the second run on the commit that landed")
	require.Equal(t, "fonts\nAdd the cart", r.git(t, "log", "-2", "--format=%s", "main"), "expected fonts on top of the other commit")
}

// fonts is built on cart, so once main is at cart's commit, the rebase onto it
// makes the commit that was already tested.
func TestRun_does_not_test_again_when_main_moves_to_what_the_branch_was_built_on(t *testing.T) {
	r, runs := newWorkRepository(t, `git -C "$shop" merge -q --ff-only cart
exit 1`)
	r.git(t, "switch", "-q", "-c", "cart")
	r.commit(t, "cart.txt", "cart\n", "Add the cart")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "f.txt", "fonts\n", "fonts")
	r.git(t, "switch", "-q", "main")
	cart, cache := r.git(t, "rev-parse", "cart"), t.TempDir()
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), ample, &stdout, &stderr)

	require.Equal(t, 1, status, "expected exit status 1, stderr %q", stderr.String())
	require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
	logs, err := filepath.Glob(filepath.Join(cache, "land-branches", "*", "logs", "*.log"))
	require.NoError(t, err, "expected the logs to be listed")
	require.Len(t, logs, 1, "expected one log")
	require.JSONEq(t, `{"outcome":"failed","branch":"fonts","onto":"`+cart+`","log":"`+logs[0]+`","tests":1}`, stdout.String(), "expected the failed line")
}

// Without its file .git the worktree is, to git, a folder of whatever
// repository holds the cache folder.
func TestRun_leaves_a_repository_around_the_cache_folder_alone(t *testing.T) {
	r, _ := newWorkRepository(t, "rm .git\n"+commitToMain("cart.txt", "Add the cart"))
	outer := repository{dir: t.TempDir(), env: r.env}
	outer.git(t, "init", "-q", "-b", "main")
	outer.commit(t, "notes.txt", "saved\n", "notes")
	outer.write(t, "notes.txt", "saved\nunsaved\n")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(filepath.Join(outer.dir, "cache")), ample, &stdout, &stderr)

	require.Equal(t, "saved\nunsaved\n", outer.files(t)["notes.txt"], "expected the outer repository's unsaved line kept")
	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
	require.Regexp(t, `\Afatal: not a git repository`, lastLine(stderr.String()), "expected git's reason last")
	require.Empty(t, stdout.String(), "expected nothing on stdout")
}

// The first run leaves an ignored file, which shows the worktree is the same,
// and what git does not ignore: a file, a folder, a repository of its own and
// an edit of a tracked file, which would stop the next rebase.
func TestRun_runs_the_second_checks_in_the_same_worktree_with_only_ignored_files_left(t *testing.T) {
	leave := `echo built >kept.cache
echo junk >junk.txt
mkdir junk
echo junk >junk/n.txt
git init -q nested
echo spoiled >a.txt
` + commitToMain("cart.txt", "Add the cart")
	look := `for left in kept.cache junk.txt junk nested; do
if [ -e "$left" ]; then echo "$left"; fi
done >"$shop/../seen"
cat a.txt >>"$shop/../seen"`
	r, _ := newWorkRepository(t, duringFirstRun(leave, look))
	r.write(t, ".git/info/exclude", "*.cache\n")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, "kept.cache\n2\n", r.beside(t, "seen"), "expected only the ignored file left, and fonts' own a.txt")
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

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stdout %q, stderr %q", stdout.String(), stderr.String())
			require.Equal(t, "lib has uncommitted changes in "+r.path(t), lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, 0, runCount(t, runs), "expected script/test not run")
			require.Equal(t, refs, r.refs(t), "expected every branch and HEAD where it was")
			require.Equal(t, files, r.files(t), "expected the main checkout's files kept")
		})
	}
}

// newLandingRepository is a repository whose branch fonts has two commits made
// before main's newest: the first adds f.txt and the second changes a line of
// it. Its script/test adds a line to the file runs, outside the repository.
func newLandingRepository(t *testing.T) (repository, string) {
	t.Helper()
	r := newRepository(t)
	runs := filepath.Join(t.TempDir(), "runs")
	r.commit(t, "script/test", fmt.Sprintf("#!/bin/sh\necho run >>'%s'\n", runs), "record the runs")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "f.txt", "serif\nsans\n", "add f")
	r.commit(t, "f.txt", "serif\nmono\n", "change f")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "prices.txt", "apple 3\n", "newer")
	return r, runs
}

// main has the two commits as other ones, on which the rebase of fonts would
// stop at a conflict.
func TestRun_says_landed_without_a_run_beside_an_uncommitted_edit_of_a_file_the_branch_changes(t *testing.T) {
	r, runs := newLandingRepository(t)
	r.git(t, "cherry-pick", "main..fonts")
	r.write(t, "f.txt", "mine\n")
	main := r.git(t, "rev-parse", "main")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stdout %q, stderr %q", stdout.String(), stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+main+`","tests":0}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 0, runCount(t, runs), "expected script/test not run")
	require.Equal(t, main, r.git(t, "rev-parse", "main"), "expected main where it was")
	require.Equal(t, "mine\n", r.files(t)["f.txt"], "expected the uncommitted edit kept")
}

// Merged by the driver the untracked file names, doc.txt would stay as main has
// it, and so would every file of main.
func TestRun_merges_by_main_s_committed_attributes_not_the_main_checkout_s(t *testing.T) {
	r := newRepository(t)
	runs := filepath.Join(t.TempDir(), "runs")
	r.commit(t, "script/test", fmt.Sprintf("#!/bin/sh\necho run >>'%s'\n", runs), "record the runs")
	r.commit(t, "doc.txt", "one\ntwo\nthree\nfour\nfive\n", "add doc")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "doc.txt", "ONE\ntwo\nthree\nfour\nfive\n", "the branch's line")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "doc.txt", "one\ntwo\nthree\nfour\nFIVE\n", "main's line")
	r.git(t, "config", "merge.ours.driver", "true")
	r.write(t, ".gitattributes", "doc.txt merge=ours\n")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", "main")+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
	require.Equal(t, "ONE\ntwo\nthree\nfour\nFIVE\n", r.files(t)["doc.txt"], "expected the branch's edit on main")
}

func TestRun_lands_again_a_change_that_was_landed_and_then_taken_back(t *testing.T) {
	r, runs := newLandingRepository(t)
	r.git(t, "cherry-pick", "main..fonts")
	r.git(t, "revert", "--no-edit", "HEAD~2..HEAD")
	before := r.git(t, "rev-parse", "main")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", "main")+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
	require.Equal(t, "change f\nadd f", r.git(t, "log", "--format=%s", before+"..main"), "expected two new commits on main")
	require.Equal(t, "serif\nmono\n", r.files(t)["f.txt"], "expected fonts' change on main")
}

// main has the first two commits of fonts as other ones. The third takes the
// line of the first back, which leaves f.txt as it was where fonts began, so
// merging fonts into main would keep main's line.
func TestRun_lands_a_commit_that_takes_back_part_of_what_the_branch_landed(t *testing.T) {
	r := newRepository(t)
	runs := filepath.Join(t.TempDir(), "runs")
	r.commit(t, "script/test", fmt.Sprintf("#!/bin/sh\necho run >>'%s'\n", runs), "record the runs")
	r.commit(t, "f.txt", "serif\n", "add f")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "f.txt", "serif\nsans\n", "add sans")
	r.commit(t, "g.txt", "mono\n", "add g")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "prices.txt", "apple 3\n", "newer")
	r.git(t, "cherry-pick", "main..fonts")
	r.git(t, "switch", "-q", "fonts")
	r.commit(t, "f.txt", "serif\n", "take sans back")
	r.git(t, "switch", "-q", "main")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", "main")+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
	require.Equal(t, 1, runCount(t, runs), "expected script/test run once")
	require.Equal(t, "serif\n", r.files(t)["f.txt"], "expected the line gone from main")
}

// main has the first two commits of fonts as other ones. The third takes the
// line back to where fonts began, so merging fonts into main would keep main's
// line, and neither landed commit's look leaves f.txt as main has it.
func TestLand_says_conflict_for_work_taken_back_on_a_line_a_later_landed_commit_changed(t *testing.T) {
	r := newRepository(t)
	r.commit(t, "f.txt", "roman\n", "add f")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "f.txt", "serif\n", "change f")
	r.commit(t, "f.txt", "sans\n", "change f again")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "prices.txt", "apple 3\n", "newer")
	r.git(t, "cherry-pick", "main..fonts")
	r.git(t, "switch", "-q", "fonts")
	r.commit(t, "f.txt", "roman\n", "take the change back")
	r.git(t, "switch", "-q", "main")
	onto := r.git(t, "rev-parse", "main")
	unwanted := func(string, string) (verdict, error) {
		t.Errorf("expected no check of a branch that conflicts")
		return verdict{}, errors.New("unwanted check")
	}

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), unwanted, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected a conflict to be no error")
	require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: onto, Files: []string{"f.txt"}}, got, "expected the conflict outcome")
}

func TestLand_says_landed_without_a_check_for_a_branch_with_no_commit_of_its_own(t *testing.T) {
	r := newRepository(t)
	r.git(t, "branch", "-f", "fonts", "main~1")
	unwanted := func(string, string) (verdict, error) {
		t.Errorf("expected no check of a branch with no commit of its own")
		return verdict{}, errors.New("unwanted check")
	}

	got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), unwanted, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

	require.NoError(t, err, "expected the branch to have landed")
	require.Equal(t, outcome{Outcome: "landed", Branch: "fonts", Commit: r.git(t, "rev-parse", "main")}, got, "expected the landed outcome")
}

// At each of these git merge-tree writes main's own tree, and ends with status
// 1.
func TestLand_says_conflict_where_merging_would_change_no_file_of_main(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fonts func(*testing.T, repository) // makes the branch's change
	}{
		{name: "a binary file both changed", fonts: func(t *testing.T, r repository) {
			t.Helper()
			r.write(t, "logo.bin", "\x00 red\n")
		}},
		{name: "a file the branch deletes and main has edited", fonts: func(t *testing.T, r repository) {
			t.Helper()
			r.git(t, "rm", "-q", "logo.bin")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepository(t)
			r.commit(t, "logo.bin", "\x00\n", "logo")
			r.git(t, "switch", "-q", "-C", "fonts")
			tc.fonts(t, r)
			r.git(t, "commit", "-q", "-a", "-m", "the branch's logo")
			r.git(t, "switch", "-q", "main")
			r.commit(t, "logo.bin", "\x00 blue\n", "main's logo")
			onto := r.git(t, "rev-parse", "main")
			unwanted := func(string, string) (verdict, error) {
				t.Errorf("expected no check of a branch that conflicts")
				return verdict{}, errors.New("unwanted check")
			}

			got, err := land(t.Context(), gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup), unwanted, withSignals(realLook()), &workLock{}, t.TempDir(), r.dir, "fonts", io.Discard)

			require.NoError(t, err, "expected a conflict to be no error")
			require.Equal(t, outcome{Outcome: "conflict", Branch: "fonts", Onto: onto, Files: []string{"logo.bin"}}, got, "expected the conflict outcome")
		})
	}
}

// A stop outweighs whatever else the run would end with, unless the branch has
// landed.
func TestRun_says_only_that_it_was_stopped_when_it_was_stopped_and_nothing_landed(t *testing.T) {
	asIs := func(*testing.T, repository) {}
	for _, tc := range []struct {
		name    string
		arrange func(*testing.T, repository)
		branch  string
		cache   func(*testing.T) func() (string, error)
	}{
		{name: "before the checks of a branch that would land", arrange: asIs, branch: "fonts", cache: newCache},
		{name: "where the branch conflicts with main", arrange: func(t *testing.T, r repository) {
			t.Helper()
			r.commit(t, "a.txt", "3\n", "main's a")
		}, branch: "fonts", cache: newCache},
		{name: "where the branch would be refused", arrange: asIs, branch: "nope", cache: newCache},
		{name: "where it fails with another error", arrange: asIs, branch: "fonts", cache: noCacheFolder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, runs := newWorkRepository(t, "")
			tc.arrange(t, r)
			refs, worktrees := r.refs(t), r.git(t, "worktree", "list", "--porcelain")
			ctx, stop := context.WithCancel(t.Context())
			stop()
			var stdout, stderr bytes.Buffer

			status := run(ctx, []string{"--repo", r.dir, tc.branch}, r.env, tc.cache(t), ample, &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
			require.Equal(t, "stopped", lastLine(stderr.String()), "expected the reason last")
			require.Equal(t, []string{"stopped"}, saidStopped(stderr.String()), "expected stopped said once, got %q", stderr.String())
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, 0, runCount(t, runs), "expected script/test not started")
			require.Equal(t, refs, r.refs(t), "expected every branch and HEAD where it was")
			require.Equal(t, worktrees, r.git(t, "worktree", "list", "--porcelain"), "expected no worktree left")
		})
	}
}

func newCache(t *testing.T) func() (string, error) {
	t.Helper()
	return cacheIn(t.TempDir())
}

func noCacheFolder(*testing.T) func() (string, error) {
	return func() (string, error) { return "", errors.New("$HOME is not defined") }
}

func TestRun_says_landed_for_a_stopped_run_whose_branch_main_already_has(t *testing.T) {
	r := newRepository(t)
	r.git(t, "branch", "-f", "fonts", "main~1")
	main := r.git(t, "rev-parse", "main")
	ctx, stop := context.WithCancel(t.Context())
	stop()
	var stdout, stderr bytes.Buffer

	status := run(ctx, []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+main+`","tests":0}`+"\n", stdout.String(), "expected the landed line")
}

// stopOnceMoved runs land-branches fonts on r and stops it once git's merge,
// which has moved main, runs its hook. The hook does then before it ends.
func stopOnceMoved(t *testing.T, r repository, then string) (status int, stdout, stderr string) {
	t.Helper()
	return stopInHook(t, r, "post-merge", "", then)
}

// stopInHook runs land-branches fonts on r and stops it once git runs the hook
// name, past the shell only, which ends the hook where it is not to hold. The
// hook does then before it ends.
func stopInHook(t *testing.T, r repository, name, only, then string) (status int, stdout, stderr string) {
	t.Helper()
	dir := t.TempDir()
	held, goOn := filepath.Join(dir, "held"), filepath.Join(dir, "go-on")
	hook := fmt.Sprintf(`#!/bin/sh
%[4]s
: >'%[1]s'
i=0
while [ ! -e '%[2]s' ] && [ $i -lt 400 ]; do sleep 0.05; i=$((i+1)); done
sleep 0.2
%[3]s
`, held, goOn, then, only)
	writeProgram(t, filepath.Join(r.dir, ".git", "hooks", name), hook)
	var running sync.WaitGroup
	t.Cleanup(func() { running.Wait() })
	t.Cleanup(func() { writeTo(t, goOn, "") })
	cache := t.TempDir()
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	var out, errs bytes.Buffer
	ended := make(chan int, 1)

	running.Go(func() {
		ended <- run(ctx, []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), ample, &out, &errs)
	})
	require.Eventually(t, func() bool { _, err := os.Stat(held); return err == nil }, 30*time.Second, 10*time.Millisecond, "expected git to run the hook %s", name)
	stop()
	writeTo(t, goOn, "")
	status = await(t, ended, 30*time.Second)
	return status, out.String(), errs.String()
}

// The hook holds git's merge before it writes the main checkout, and once the
// stop has come takes the index's lock, so that the merge fails there.
func TestRun_says_it_was_stopped_when_the_merge_it_was_stopped_in_fails_with_the_checkout_clean(t *testing.T) {
	r := newRepository(t)
	onto := r.git(t, "rev-parse", "main")
	const onlyBeforeTheCheckout = "[ \"$1\" = prepared ] && [ -d .git ] || exit 0\ngrep -q ORIG_HEAD || exit 0"

	status, stdout, stderr := stopInHook(t, r, "reference-transaction", onlyBeforeTheCheckout, ": >.git/index.lock")

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr)
	require.Regexp(t, `\n[^\n]*index\.lock[^\n]*\nstopped\n\z`, stderr, "expected git's reason, then stopped last")
	require.Empty(t, stdout, "expected nothing on stdout")
	require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
	require.Empty(t, r.git(t, "status", "--porcelain"), "expected the main checkout clean")
}

// The hook refuses the move of main once the stop has come, when git's merge has
// written the main checkout.
func TestRun_says_what_the_merge_it_was_stopped_in_left_in_the_main_checkout(t *testing.T) {
	r := newRepository(t)
	onto := r.git(t, "rev-parse", "main")
	const onlyMovingMain = "[ \"$1\" = prepared ] || exit 0\ngrep -q refs/heads/main || exit 0"

	status, stdout, stderr := stopInHook(t, r, "reference-transaction", onlyMovingMain, "exit 1")

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr)
	require.Equal(t, "the merge did not move main, but may have left the branch's changes to fonts.txt in "+r.path(t), lastLine(stderr), "expected what the merge left, last")
	require.Empty(t, stdout, "expected nothing on stdout")
	require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
	require.Equal(t, "A  fonts.txt", r.git(t, "status", "--porcelain"), "expected the file still staged")
	require.Equal(t, "serif\n", r.files(t)["fonts.txt"], "expected the file as the merge left it")
}

// The stop comes while git's merge, which has moved main, still runs its hook.
func TestRun_says_landed_when_it_is_stopped_once_main_has_moved(t *testing.T) {
	for _, tc := range []struct {
		name   string
		then   string // what the hook does once the stop has come
		tested string // where the tested commit is afterwards
	}{
		{name: "with main where the merge moved it", then: "", tested: "main"},
		{name: "with another commit on top", then: "git commit -q --allow-empty -m other", tested: "main~1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newWorkRepository(t, "")

			status, stdout, stderr := stopOnceMoved(t, r, tc.then)

			require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr)
			require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", tc.tested)+`","tests":1}`+"\n", stdout, "expected the landed line")
			require.Equal(t, "fonts", r.git(t, "log", "-1", "--format=%s", tc.tested), "expected main to hold fonts")
			require.Empty(t, stderr, "expected no warning and no reason")
		})
	}
}

// Somebody takes the commit off main again before the merge has ended.
func TestRun_keeps_its_own_reason_when_it_is_stopped_once_the_merge_has_run(t *testing.T) {
	r, _ := newWorkRepository(t, "")
	onto, kept := r.git(t, "rev-parse", "main"), filepath.Join(t.TempDir(), "tested")

	status, stdout, stderr := stopOnceMoved(t, r, "git rev-parse HEAD >'"+kept+"'\ngit reset -q --hard HEAD~1")

	require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr)
	tested, err := os.ReadFile(kept)
	require.NoError(t, err, "expected the commit the merge moved main to")
	require.Equal(t, "main is at "+onto+" after the merge, not at the tested commit "+strings.TrimSpace(string(tested)), lastLine(stderr), "expected the reason last")
	require.Empty(t, stdout, "expected nothing on stdout")
}

// The owner's settings would have git start programs that stay, and with them
// the lock.
func TestGitWith_keeps_git_from_leaving_anything_running(t *testing.T) {
	for _, tc := range []struct {
		key    string
		owners string
		want   string
	}{
		{key: "gc.auto", owners: "1", want: "0\n"},
		{key: "maintenance.auto", owners: "true", want: "false\n"},
		{key: "core.fsmonitor", owners: "true", want: "false\n"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			r := newRepository(t)
			r.git(t, "config", tc.key, tc.owners)

			got, err := gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup)(r.dir, "config", "--get", tc.key)

			require.NoError(t, err, "expected the setting read")
			require.Equal(t, tc.want, string(got), "expected %s as the command sets it", tc.key)
		})
	}
}

// In a session of its own a git, and a hook or signing program it starts, has
// no terminal to stop at.
func TestGitWith_runs_git_in_a_session_of_its_own(t *testing.T) {
	dir := t.TempDir()
	var running sync.WaitGroup
	t.Cleanup(func() { running.Wait() })
	t.Cleanup(func() { writeTo(t, filepath.Join(dir, "go-on"), "") })
	ended := make(chan error, 1)
	running.Go(func() {
		_, err := gitWith(t.Context(), []string{"PATH=" + os.Getenv("PATH")}, &gitLock{}, ample.git, signalGroup)(dir, "-c",
			"alias.hold=!echo $$ >pid.tmp; mv pid.tmp pid; i=0; while [ ! -e go-on ] && [ $i -lt 900 ]; do sleep 0.02; i=$((i+1)); done", "hold")
		ended <- err
	})
	pids := readyProcesses(t, filepath.Join(dir, "pid"))

	session := sessionOf(t, pids[0])

	require.NotEqual(t, sessionOf(t, os.Getpid()), session, "expected another session than the test's")
	writeTo(t, filepath.Join(dir, "go-on"), "")
	require.NoError(t, await(t, ended, 30*time.Second), "expected git to succeed")
}

// Each of these has git merge in another way than the command asks for.
func TestRun_lands_by_fast_forward_whatever_the_owner_s_settings_say_of_merging(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value string
	}{
		{key: "branch.main.mergeOptions", value: "--squash"},
		{key: "branch.main.mergeOptions", value: "-s ours"},
		{key: "pull.twohead", value: "ours"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			r := newRepository(t)
			r.git(t, "config", tc.key, tc.value)
			onto := r.git(t, "rev-parse", "main")
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), ample, &stdout, &stderr)

			require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
			require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", "main")+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
			require.Equal(t, "serif", r.git(t, "show", "main:fonts.txt"), "expected main to hold the branch's work")
			require.Equal(t, onto, r.git(t, "log", "-1", "--format=%P", "main"), "expected one parent, main's commit before")
			require.Empty(t, r.git(t, "status", "--porcelain"), "expected the main checkout clean")
		})
	}
}

// hookThatHangs gives r the hook name, which ends where the shell only says so
// and else starts a child, writes to the file ready which processes the two are
// and waits for 60 seconds.
func hookThatHangs(t *testing.T, r repository, name, only string) (ready string) {
	t.Helper()
	ready = filepath.Join(t.TempDir(), "ready")
	writeProgram(t, filepath.Join(r.dir, ".git", "hooks", name), fmt.Sprintf(`#!/bin/sh
%[1]s
sleep 60 &
echo "$$ $!" >'%[2]s.tmp'
mv '%[2]s.tmp' '%[2]s'
wait
`, only, ready))
	return ready
}

func TestRun_lands_a_branch_whose_script_test_ends_within_its_limit(t *testing.T) {
	t.Parallel()
	r, _ := newWorkRepository(t, "sleep 1")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(t.TempDir()), limits{script: 5 * time.Second, git: ample.git}, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	require.Equal(t, `{"outcome":"landed","branch":"fonts","commit":"`+r.git(t, "rev-parse", "main")+`","tests":1}`+"\n", stdout.String(), "expected the landed line")
}

// The path is relative to the current folder, which is left as it is: a parallel
// test cannot change it.
func TestRun_gives_script_test_an_absolute_folder_of_logs_for_a_relative_cache_folder(t *testing.T) {
	t.Parallel()
	seen := filepath.Join(t.TempDir(), "seen")
	r, _ := newWorkRepository(t, `echo "$SCRIPT_TEST_LOG_DIR" >'`+seen+`'`)
	cache := t.TempDir()
	here, err := os.Getwd()
	require.NoError(t, err, "expected the current folder")
	relative, err := filepath.Rel(here, cache)
	require.NoError(t, err, "expected a relative path to the cache folder")
	var stdout, stderr bytes.Buffer

	status := run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(relative), ample, &stdout, &stderr)

	require.Equal(t, 0, status, "expected exit status 0, stderr %q", stderr.String())
	logs, err := filepath.Glob(filepath.Join(cache, "land-branches", "*", "logs"))
	require.NoError(t, err, "expected the folder of logs to be listed")
	require.Len(t, logs, 1, "expected one folder of logs")
	given, err := os.ReadFile(seen)
	require.NoError(t, err, "expected to read what script/test got")
	require.Equal(t, logs[0]+"\n", string(given), "expected the absolute folder of logs in SCRIPT_TEST_LOG_DIR")
}

func TestRun_says_failed_for_a_script_test_that_goes_past_its_limit(t *testing.T) {
	t.Parallel()
	r, _ := newWorkRepository(t, `echo 'waiting for the port'
sleep 60 &
echo "$$ $!" >"$shop/../ready.tmp"
mv "$shop/../ready.tmp" "$shop/../ready"
wait`)
	onto, cache := r.git(t, "rev-parse", "main"), t.TempDir()
	ready := filepath.Join(filepath.Dir(r.path(t)), "ready")
	var stdout, stderr bytes.Buffer

	ended := runBeside(t, func() int {
		return run(t.Context(), []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), limits{script: 2 * time.Second, git: ample.git}, &stdout, &stderr)
	})
	killListed(t, ready)

	status := await(t, ended, 20*time.Second)

	require.Equal(t, 1, status, "expected exit status 1, stderr %q", stderr.String())
	logs, err := filepath.Glob(filepath.Join(cache, "land-branches", "*", "logs", "*"))
	require.NoError(t, err, "expected the logs to be listed")
	require.Len(t, logs, 1, "expected one log")
	require.Equal(t, `{"outcome":"failed","branch":"fonts","onto":"`+onto+`","log":"`+logs[0]+`","tests":1}`+"\n", stdout.String(), "expected the failed line")
	content, err := os.ReadFile(logs[0])
	require.NoError(t, err, "expected the log to be read")
	require.Contains(t, string(content), "waiting for the port\n", "expected what script/test printed")
	require.Equal(t, "land-branches: ended script/test after 2s", lastLine(string(content)), "expected the limit said last")
	requireEnded(t, readyProcesses(t, ready))
	require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
}

func TestRun_gives_up_a_git_command_that_goes_past_its_limit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		limit time.Duration
		begin func(stop context.CancelFunc)
		last  string
		said  []string // each time the word stopped is written
	}{
		{name: "with no stop", limit: 2 * time.Second, begin: func(context.CancelFunc) {}, last: "git worktree add did not end within 2s", said: nil},
		{name: "stopped while git hangs", limit: 3 * time.Second, begin: func(stop context.CancelFunc) { stop() }, last: "stopped", said: []string{"stopped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRepository(t)
			onto, cache := r.git(t, "rev-parse", "main"), t.TempDir()
			ready := hookThatHangs(t, r, "post-checkout", "")
			ctx, stop := context.WithCancel(t.Context())
			t.Cleanup(stop)
			var stdout, stderr bytes.Buffer
			ended := runBeside(t, func() int {
				return run(ctx, []string{"--repo", r.dir, "fonts"}, r.env, cacheIn(cache), limits{script: ample.script, git: tc.limit}, &stdout, &stderr)
			})
			killListed(t, ready)
			pids := readyProcesses(t, ready)

			tc.begin(stop)
			status := await(t, ended, 20*time.Second)

			require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
			require.Equal(t, tc.last, lastLine(stderr.String()), "expected the reason last")
			require.Equal(t, tc.said, saidStopped(stderr.String()), "expected how often stopped is said, got %q", stderr.String())
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
			requireEnded(t, pids)
		})
	}
}

// limitedGit is git on r with limit for the git command named command, and
// ample.git for every other.
func limitedGit(t *testing.T, r repository, command string, limit time.Duration) gitFunc {
	t.Helper()
	limited := gitWith(t.Context(), r.env, &gitLock{}, limit, signalGroup)
	others := gitWith(t.Context(), r.env, &gitLock{}, ample.git, signalGroup)
	return func(dir string, args ...string) ([]byte, error) {
		if gitCommand(args) == command {
			return limited(dir, args...)
		}
		return others(dir, args...)
	}
}

// landing is what land returned.
type landing struct {
	got outcome
	err error
}

// landBeside lands fonts of r with git, with checks that pass, and returns what
// land gave within 30 seconds. What the file ready names is killed after the
// test.
func landBeside(t *testing.T, r repository, git gitFunc, ready string) landing {
	t.Helper()
	cache := t.TempDir()
	passes := func(string, string) (verdict, error) { return verdict{passed: true, runs: 1}, nil }
	ended := runBeside(t, func() landing {
		got, err := land(t.Context(), git, passes, withSignals(realLook()), &workLock{}, cache, r.dir, "fonts", io.Discard)
		return landing{got: got, err: err}
	})
	killListed(t, ready)
	return await(t, ended, 30*time.Second)
}

// The hook holds git's merge once it has written the main checkout, before it
// moves main.
func TestLand_names_the_files_a_merge_ended_at_its_limit_left_in_the_main_checkout(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	onto := r.git(t, "rev-parse", "main")
	ready := hookThatHangs(t, r, "reference-transaction", "[ \"$1\" = prepared ] || exit 0\ngrep -q refs/heads/main || exit 0")

	landed := landBeside(t, r, limitedGit(t, r, "merge", 2*time.Second), ready)

	require.ErrorIs(t, landed.err, errOverdue, "expected the merge ended at its limit")
	require.ErrorIs(t, landed.err, errUncommitted, "expected the changes found")
	require.Equal(t, statusStopped, errorStatus(landed.err), "expected status 4")
	require.Equal(t, "the merge did not move main, but may have left the branch's changes to fonts.txt in "+r.path(t), lastLine(landed.err.Error()), "expected what the merge left, last")
	require.Equal(t, outcome{}, landed.got, "expected no outcome")
	require.Equal(t, onto, r.git(t, "rev-parse", "main"), "expected main where it was")
	require.Equal(t, "A  fonts.txt", r.git(t, "status", "--porcelain"), "expected the file still staged")
	requireEnded(t, readyProcesses(t, ready))
}

// The merge driver never returns, and git puts the files it merges in the folder
// git merge-tree runs in.
func TestLand_leaves_the_main_checkout_clean_after_a_merge_tree_ended_at_its_limit(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	r.commit(t, ".gitattributes", "doc.txt merge=slow\n", "merge doc.txt slowly")
	r.commit(t, "doc.txt", "one\n", "doc")
	r.git(t, "switch", "-q", "-C", "fonts")
	r.commit(t, "doc.txt", "fonts\n", "fonts")
	r.git(t, "switch", "-q", "main")
	r.commit(t, "doc.txt", "main\n", "main's doc")
	dir := t.TempDir()
	driver, ready := filepath.Join(dir, "driver"), filepath.Join(dir, "ready")
	writeProgram(t, driver, fmt.Sprintf("#!/bin/sh\nsleep 60 &\necho \"$$ $!\" >'%[1]s.tmp'\nmv '%[1]s.tmp' '%[1]s'\nwait\n", ready))
	r.git(t, "config", "merge.slow.driver", driver)

	landed := landBeside(t, r, limitedGit(t, r, "merge-tree", 2*time.Second), ready)

	require.ErrorIs(t, landed.err, errOverdue, "expected merge-tree ended at its limit")
	require.Empty(t, r.git(t, "status", "--porcelain", "--untracked-files=all", "--ignored"), "expected the main checkout clean")
	requireEnded(t, readyProcesses(t, ready))
}
