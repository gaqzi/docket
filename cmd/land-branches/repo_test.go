package main

import (
	"bytes"
	"io"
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

// refs is where main, older, fonts and the main checkout's HEAD are, and what
// HEAD names.
func (r repository) refs(t *testing.T) string {
	t.Helper()
	return r.git(t, "for-each-ref", "--format=%(refname) %(objectname)", "refs/heads") + "\n" +
		r.git(t, "rev-parse", "HEAD") + " " + r.git(t, "rev-parse", "--symbolic-full-name", "HEAD")
}

func TestRun_moves_nothing_unless_the_main_checkout_has_main_out(t *testing.T) {
	for _, tc := range []struct {
		name     string
		checkout []string // what the main checkout switches to
		branch   string
		reason   string // what follows the main checkout's folder
	}{
		{name: "the given branch, behind main", checkout: []string{"older"}, branch: "older", reason: " has older checked out, not main"},
		{name: "a detached HEAD", checkout: []string{"--detach", "main"}, branch: "fonts", reason: " has no branch checked out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepository(t)
			checkout, err := filepath.EvalSymlinks(r.dir)
			require.NoError(t, err, "expected the main checkout's real path")
			r.git(t, "branch", "older", "main~1")
			r.git(t, append([]string{"switch", "-q"}, tc.checkout...)...)
			before := r.refs(t)
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", r.dir, tc.branch}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stdout %q, stderr %q", stdout.String(), stderr.String())
			require.Equal(t, "land-branches: "+checkout+tc.reason, lastLine(stderr.String()), "expected the reason last")
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, before, r.refs(t), "expected every branch and HEAD where it was")
		})
	}
}

func TestRun_gives_git_s_reason_last_when_git_fails(t *testing.T) {
	for _, tc := range []struct {
		name    string
		arrange func(*testing.T, repository)
		reason  string
		fonts   string // the main checkout's fonts.txt, as it was before the run
	}{
		{
			name: "the branch conflicts",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				r.commit(t, "fonts.txt", "slab\n", "other fonts")
			},
			reason: `\Aerror: could not apply [0-9a-f]+`,
			fonts:  "slab\n",
		},
		{
			name: "an ignored file of the main checkout is in the way",
			arrange: func(t *testing.T, r repository) {
				t.Helper()
				writeTo(t, filepath.Join(r.dir, ".git", "info", "exclude"), "fonts.txt\n")
				writeTo(t, filepath.Join(r.dir, "fonts.txt"), "the owner's\n")
			},
			reason: `\Aerror: The following untracked working tree files would be overwritten by merge:`,
			fonts:  "the owner's\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepository(t)
			tc.arrange(t, r)
			before := r.git(t, "worktree", "list", "--porcelain")
			var stdout, stderr bytes.Buffer

			status := run(t.Context(), []string{"--repo", filepath.Join(r.dir, "script"), "fonts"}, r.env, cacheIn(t.TempDir()), &stdout, &stderr)

			require.Equal(t, 4, status, "expected exit status 4, stderr %q", stderr.String())
			require.Regexp(t, tc.reason, lastLine(stderr.String()), "expected git's reason last, got %q", stderr.String())
			require.Empty(t, stdout.String(), "expected nothing on stdout")
			require.Equal(t, before, r.git(t, "worktree", "list", "--porcelain"), "expected main where it was and no worktree left")
			content, err := os.ReadFile(filepath.Join(r.dir, "fonts.txt"))
			require.NoError(t, err, "expected fonts.txt to be read")
			require.Equal(t, tc.fonts, string(content), "expected the main checkout's file kept")
		})
	}
}
