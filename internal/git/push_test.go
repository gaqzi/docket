// What a push of main sends and where, how it ends and what it says of a
// failure. Every remote is a bare repository in the test's own folder, but for
// a server on localhost and an ssh that is a script.

package git_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/git"
	"docket/internal/testsetup"
)

// ownGit is the real git with no configuration but the repository's own, after
// body.
func ownGit(t *testing.T, body string) git.Program {
	t.Helper()
	program := standIn(t, body+"\nGIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 exec git \"$@\"")
	program.PushLimit = 10 * time.Second
	return program
}

// pushable is a main checkout whose main tracks that of the bare repository
// origin, and is one commit, landed, ahead of old, which origin and the bare
// repository other have as main and as side. The local side and an annotated tag
// are ahead too.
type pushable struct{ main, origin, other, old, landed string }

func newPushable(t *testing.T) pushable {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: the temporary folder's real path")
	p := pushable{main: filepath.Join(root, "shop"), origin: filepath.Join(root, "origin.git"), other: filepath.Join(root, "other.git")}
	runGit(t, root, "init", "-q", "--bare", "-b", "main", p.origin)
	runGit(t, root, "init", "-q", "--bare", "-b", "main", p.other)
	runGit(t, root, "init", "-q", "-b", "main", p.main)
	runGit(t, p.main, "commit", "-q", "--allow-empty", "-m", "initial")
	p.old = runGit(t, p.main, "rev-parse", "HEAD")
	runGit(t, p.main, "branch", "side")
	runGit(t, p.main, "remote", "add", "origin", p.origin)
	runGit(t, p.main, "remote", "add", "other", p.other)
	runGit(t, p.main, "push", "-q", "other", "main", "side")
	runGit(t, p.main, "push", "-q", "-u", "origin", "main", "side")
	runGit(t, p.main, "commit", "-q", "--allow-empty", "-m", "landed")
	p.landed = runGit(t, p.main, "rev-parse", "HEAD")
	runGit(t, p.main, "branch", "-f", "side", "main")
	runGit(t, p.main, "tag", "-a", "-m", "v2", "v2")
	return p
}

// refs are the refs of the repository at dir with their commits, a line each.
func refs(t *testing.T, dir string) string {
	t.Helper()
	return runGit(t, dir, "for-each-ref", "--format=%(refname) %(objectname)")
}

// mainAndSide is what refs gives for a remote with those two branches alone.
func mainAndSide(main, side string) string {
	return "refs/heads/main " + main + "\nrefs/heads/side " + side
}

// config sets the setting in the repository at dir.
func config(t *testing.T, dir, name, value string) {
	t.Helper()
	runGit(t, dir, "config", name, value)
}

// prePush gives the repository the pre-push hook body, which runs in its main
// checkout.
func prePush(t *testing.T, main, body string) {
	t.Helper()
	testsetup.WriteScript(t, filepath.Join(main, ".git", "hooks", "pre-push"), "#!/bin/sh\n"+body+"\n")
}

// hangs is a hook that starts a child, names it in the file child, and waits for
// it. The id is moved into place, so the file is never half written.
const hangs = "sleep 30 &\necho $! >child.tmp\nmv child.tmp child\nwait"

// startedChild waits for the file child in dir, and returns the process it
// names, which is ended with the test if it still runs.
func startedChild(t *testing.T, dir string) int {
	t.Helper()
	child := filepath.Join(dir, "child")
	require.Eventually(t, func() bool { _, err := os.Stat(child); return err == nil },
		10*time.Second, 10*time.Millisecond, "expected the hook's child to say that it runs")
	said, err := os.ReadFile(child)
	require.NoError(t, err, "setup: the child's process id")
	pid, err := strconv.Atoi(strings.TrimSpace(string(said)))
	require.NoError(t, err, "setup: the child's process id")
	return pid
}

func requireEnded(t *testing.T, pid int) {
	t.Helper()
	require.Eventually(t, func() bool { return syscall.Kill(pid, 0) == syscall.ESRCH },
		5*time.Second, 10*time.Millisecond, "expected what the push started, process %d, to have ended", pid)
}

func TestProgram_PushMain_pushes_main_alone_to_its_upstream(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// arrange changes the repository and returns the folder asked from.
		arrange func(t *testing.T, p pushable) string
	}{
		{name: "with no setting", arrange: func(_ *testing.T, p pushable) string { return p.main }},
		{name: "asked from a worktree on another branch", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			worktree := filepath.Join(filepath.Dir(p.main), "fonts")
			runGit(t, p.main, "worktree", "add", "-q", "-b", "fonts", worktree, p.old)
			runGit(t, p.main, "branch", "--set-upstream-to=origin/side", "fonts")
			return worktree
		}},
		{name: "with an upstream never fetched", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			runGit(t, p.main, "update-ref", "-d", "refs/remotes/origin/main")
			return p.main
		}},
		{name: "with an address as the upstream's remote", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "branch.main.remote", p.origin)
			return p.main
		}},
		{name: "with an upstream that no fetch keeps a copy of", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "remote.origin.fetch", "+refs/heads/side:refs/remotes/origin/side")
			return p.main
		}},
		{name: "with a remote set before the upstream's own", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "branch.main.remote", "gone")
			runGit(t, p.main, "config", "--add", "branch.main.remote", "origin")
			return p.main
		}},
		{name: "with a second branch to merge", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			runGit(t, p.main, "config", "--add", "branch.main.merge", "refs/heads/side")
			return p.main
		}},
		{name: "with push.default matching", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "push.default", "matching")
			return p.main
		}},
		{name: "with push.default nothing", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "push.default", "nothing")
			return p.main
		}},
		{name: "with push.followTags", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "push.followTags", "true")
			return p.main
		}},
		{name: "with every branch in remote.origin.push", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "remote.origin.push", "refs/heads/*:refs/heads/*")
			return p.main
		}},
		{name: "with another remote.pushDefault", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "remote.pushDefault", "other")
			return p.main
		}},
		{name: "with another branch.main.pushRemote", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "branch.main.pushRemote", "other")
			return p.main
		}},
		{name: "with remote.origin.mirror", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			config(t, p.main, "remote.origin.mirror", "true")
			return p.main
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPushable(t)
			dir := tc.arrange(t, p)

			pushed, err := ownGit(t, "").PushMain(t.Context(), dir)

			require.NoError(t, err, "expected the push to succeed")
			require.True(t, pushed, "expected main told as pushed")
			require.Equal(t, mainAndSide(p.landed, p.old), refs(t, p.origin), "expected main alone moved on origin")
			require.Equal(t, mainAndSide(p.old, p.old), refs(t, p.other), "expected nothing sent to the other remote")
		})
	}
}

func TestProgram_PushMain_pushes_to_an_upstream_branch_of_another_name(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	runGit(t, p.main, "push", "-q", "origin", p.old+":refs/heads/trunk")
	runGit(t, p.main, "branch", "-q", "--set-upstream-to=origin/trunk", "main")

	pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

	require.NoError(t, err, "expected the push to succeed")
	require.True(t, pushed, "expected main told as pushed")
	require.Equal(t, mainAndSide(p.old, p.old)+"\nrefs/heads/trunk "+p.landed, refs(t, p.origin), "expected trunk alone moved")
}

func TestProgram_PushMain_goes_where_pushInsteadOf_sends_a_push_to_the_upstream(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	config(t, p.main, "url."+p.other+".pushInsteadOf", p.origin)

	pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

	require.NoError(t, err, "expected the push to succeed")
	require.True(t, pushed, "expected main told as pushed")
	require.Equal(t, mainAndSide(p.landed, p.old), refs(t, p.other), "expected main alone moved where pushes go")
	require.Equal(t, mainAndSide(p.old, p.old), refs(t, p.origin), "expected nothing sent to the address fetched from")
}

func TestProgram_PushMain_pushes_nothing_when_main_has_no_upstream(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		arrange []string
	}{
		{name: "none is set", arrange: []string{"branch", "-q", "--unset-upstream", "main"}},
		{name: "one in this repository", arrange: []string{"branch", "-q", "--set-upstream-to=side", "main"}},
		{name: "a remote and no branch there", arrange: []string{"config", "--unset", "branch.main.merge"}},
		{name: "a branch there and no remote", arrange: []string{"config", "--unset", "branch.main.remote"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPushable(t)
			runGit(t, p.main, "branch", "-f", "side", p.old)
			config(t, p.main, "push.default", "matching")
			runGit(t, p.main, tc.arrange...)
			local := refs(t, p.main)

			pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

			require.NoError(t, err, "expected no failure")
			require.False(t, pushed, "expected nothing told as pushed")
			require.Equal(t, mainAndSide(p.old, p.old), refs(t, p.origin), "expected nothing sent to origin")
			require.Equal(t, local, refs(t, p.main), "expected no branch of the repository moved")
		})
	}
}

func TestProgram_PushMain_never_forces_a_push_the_remote_refuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, setting, value string }{
		{name: "with no setting of note", setting: "push.default", value: "simple"},
		{name: "with a forced refspec in remote.origin.push", setting: "remote.origin.push", value: "+refs/heads/main:refs/heads/main"},
		{name: "with remote.origin.mirror", setting: "remote.origin.mirror", value: "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPushable(t)
			theirs := runGit(t, p.origin, "commit-tree", "-p", p.old, "-m", "theirs", p.old+"^{tree}")
			runGit(t, p.origin, "update-ref", "refs/heads/main", theirs)
			config(t, p.main, tc.setting, tc.value)

			pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

			var failed *git.Error
			require.ErrorAs(t, err, &failed, "expected a failed run of git")
			require.False(t, pushed, "expected nothing told as pushed")
			require.Equal(t, "! [rejected]        main -> main (fetch first)", failed.PushReason(), "expected git's reason")
			require.Equal(t, mainAndSide(theirs, p.old), refs(t, p.origin), "expected the remote's main kept")
		})
	}
}

// Each way of failing is colored by a setting of its own.
func TestProgram_PushMain_gives_a_reason_in_plain_text_when_git_is_set_to_color(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// arrange has the push fail and returns the reason.
		arrange func(t *testing.T, p pushable) string
	}{
		{name: "for a ref the remote refuses", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			theirs := runGit(t, p.origin, "commit-tree", "-p", p.old, "-m", "theirs", p.old+"^{tree}")
			runGit(t, p.origin, "update-ref", "refs/heads/main", theirs)
			return "! [rejected]        main -> main (fetch first)"
		}},
		{name: "for a push the pre-push hook refuses", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			prePush(t, p.main, "exit 1")
			return "error: failed to push some refs to '" + p.origin + "'"
		}},
		{name: "for what the remote says", arrange: func(t *testing.T, p pushable) string {
			t.Helper()
			testsetup.WriteScript(t, filepath.Join(p.origin, "hooks", "pre-receive"), "#!/bin/sh\necho 'error: not today' >&2\nexit 1\n")
			return "! [remote rejected] main -> main (pre-receive hook declined)"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPushable(t)
			want := tc.arrange(t, p)
			config(t, p.main, "color.push", "always")
			config(t, p.main, "color.transport", "always")
			config(t, p.main, "color.remote", "always")

			_, err := ownGit(t, "").PushMain(t.Context(), p.main)

			var failed *git.Error
			require.ErrorAs(t, err, &failed, "expected a failed run of git")
			require.Equal(t, want, failed.PushReason(), "expected git's reason with no color in it")
		})
	}
}

func TestProgram_PushMain_pushes_no_submodule_with_push_recurseSubmodules(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	root := filepath.Dir(p.main)
	remote, seed := filepath.Join(root, "lib.git"), filepath.Join(root, "seed")
	runGit(t, root, "init", "-q", "--bare", "-b", "main", remote)
	runGit(t, root, "clone", "-q", remote, seed)
	runGit(t, seed, "commit", "-q", "--allow-empty", "-m", "lib")
	runGit(t, seed, "push", "-q", "origin", "HEAD:main")
	runGit(t, p.main, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", remote, "lib")
	pushedToLib := refs(t, remote)
	runGit(t, filepath.Join(p.main, "lib"), "commit", "-q", "--allow-empty", "-m", "not pushed")
	runGit(t, p.main, "add", "lib")
	runGit(t, p.main, "commit", "-q", "-m", "take the library's commit")
	config(t, p.main, "push.recurseSubmodules", "on-demand")

	pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

	require.NoError(t, err, "expected the push to succeed")
	require.True(t, pushed, "expected main told as pushed")
	require.Equal(t, pushedToLib, refs(t, remote), "expected nothing sent to the submodule's remote")
}

func TestProgram_PushMain_pushes_to_a_remote_whose_name_begins_with_a_dash(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	// As an option, -n would be a dry run.
	config(t, p.main, "remote.-n.url", p.origin)
	config(t, p.main, "remote.-n.fetch", "+refs/heads/*:refs/remotes/-n/*")
	config(t, p.main, "branch.main.remote", "-n")

	pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

	require.NoError(t, err, "expected the push to succeed")
	require.True(t, pushed, "expected main told as pushed")
	require.Equal(t, mainAndSide(p.landed, p.old), refs(t, p.origin), "expected main moved on the remote")
}

func TestProgram_PushMain_runs_the_pre_push_hook_which_can_refuse_the_push(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	prePush(t, p.main, "echo 'not today' >&2\nexit 1")

	pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.False(t, pushed, "expected nothing told as pushed")
	require.Equal(t, "error: failed to push some refs to '"+p.origin+"'", failed.PushReason(), "expected git's reason")
	require.Equal(t, mainAndSide(p.old, p.old), refs(t, p.origin), "expected nothing sent")
}

func TestProgram_PushMain_fails_when_git_cannot_look_up_the_upstream(t *testing.T) {
	program := standIn(t, "echo 'fatal: detected dubious ownership' >&2\nexit 128")

	pushed, err := program.PushMain(t.Context(), t.TempDir())

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git, not a main with no upstream")
	require.False(t, pushed, "expected nothing told as pushed")
	require.Equal(t, "fatal: detected dubious ownership", failed.PushReason(), "expected git's reason")
}

func TestProgram_PushMain_ends_a_lookup_of_the_upstream_at_the_limit_of_every_run(t *testing.T) {
	t.Parallel()
	program := standIn(t, "exec sleep 10")
	program.Limit, program.PushLimit = 100*time.Millisecond, time.Minute

	_, err := program.PushMain(t.Context(), t.TempDir())

	require.ErrorIs(t, err, context.DeadlineExceeded, "expected the limit of every run to end the lookup")
}

func TestProgram_PushMain_gives_the_push_its_own_limit(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	program := ownGit(t, `for a; do [ "$a" != push ] || sleep 0.6; done`)
	program.Limit = 400 * time.Millisecond

	pushed, err := program.PushMain(t.Context(), p.main)

	require.NoError(t, err, "expected a push that takes longer than the other runs may to succeed")
	require.True(t, pushed, "expected main told as pushed")
}

func TestProgram_PushMain_ends_a_push_and_what_it_started_at_its_limit(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	prePush(t, p.main, hangs)
	program := ownGit(t, "")
	program.PushLimit = 600 * time.Millisecond

	pushed, err := program.PushMain(t.Context(), p.main)

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.ErrorIs(t, err, context.DeadlineExceeded, "expected the limit to be the cause")
	require.False(t, pushed, "expected nothing told as pushed")
	require.Equal(t, "git did not answer in time", failed.PushReason(), "expected why it failed")
	requireEnded(t, startedChild(t, p.main))
}

func TestProgram_PushMain_ends_a_push_and_what_it_started_when_its_context_ends(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	prePush(t, p.main, hangs)
	program := ownGit(t, "")
	program.PushLimit = time.Minute
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var run sync.WaitGroup
	var err error
	run.Go(func() { _, err = program.PushMain(ctx, p.main) })
	child := startedChild(t, p.main)

	cancel()
	run.Wait()

	require.ErrorIs(t, err, context.Canceled, "expected the cancel to end the push")
	requireEnded(t, child)
}

// sessionOf is the session of the process, 0 for this one.
func sessionOf(t *testing.T, pid int) uintptr {
	t.Helper()
	session, _, errno := syscall.Syscall(syscall.SYS_GETSID, uintptr(pid), 0, 0)
	require.Zero(t, errno, "setup: the session of process %d", pid)
	return session
}

// What is in a session of its own has no terminal to ask for a password at, as
// ssh does however git is set up.
func TestProgram_PushMain_runs_the_push_with_no_terminal_to_ask_at(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	prePush(t, p.main, hangs)
	program := ownGit(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var run sync.WaitGroup
	run.Go(func() { _, _ = program.PushMain(ctx, p.main) }) //nolint:errcheck // ended by the cancel
	child := startedChild(t, p.main)

	got := sessionOf(t, child)

	require.NotEqual(t, sessionOf(t, 0), got, "expected the push in a session apart from docket's")
	cancel()
	run.Wait()
}

func TestProgram_PushMain_succeeds_at_once_when_what_it_started_still_holds_its_output(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	prePush(t, p.main, "sleep 8 &\necho $! >child")
	child := filepath.Join(p.main, "child")
	t.Cleanup(func() { endProcessNamedIn(t, child) })

	start := time.Now()
	pushed, err := ownGit(t, "").PushMain(t.Context(), p.main)
	took := time.Since(start)

	require.NoError(t, err, "expected the push that succeeded to be no failure")
	require.True(t, pushed, "expected main told as pushed")
	require.Less(t, took, 5*time.Second, "expected no wait for what was left running")
	require.Equal(t, mainAndSide(p.landed, p.old), refs(t, p.origin), "expected main pushed")
}

func TestProgram_PushMain_looks_up_the_upstream_also_once_its_context_has_ended(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	runGit(t, p.main, "branch", "-q", "--unset-upstream", "main")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	pushed, err := ownGit(t, "").PushMain(ctx, p.main)

	require.NoError(t, err, "expected a main with no upstream to be found so")
	require.False(t, pushed, "expected nothing told as pushed")
}

func TestProgram_PushMain_pushes_nothing_once_its_context_has_ended(t *testing.T) {
	t.Parallel()
	p := newPushable(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	pushed, err := ownGit(t, "").PushMain(ctx, p.main)

	require.ErrorIs(t, err, context.Canceled, "expected the ended context to be the cause")
	require.False(t, pushed, "expected nothing told as pushed")
	require.Equal(t, mainAndSide(p.old, p.old), refs(t, p.origin), "expected nothing sent")
}

// prompter is a program that would answer a question for a password, and the
// file it makes when it is asked.
func prompter(t *testing.T) (path, asked string) {
	t.Helper()
	dir := t.TempDir()
	path, asked = filepath.Join(dir, "askpass"), filepath.Join(dir, "asked")
	testsetup.WriteScript(t, path, "#!/bin/sh\n: > '"+asked+"'\necho s3cret\n")
	return path, asked
}

// unsetenv takes the variable from the environment for the length of the test.
func unsetenv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	require.NoError(t, os.Unsetenv(name), "setup: unset %s", name)
}

func TestProgram_PushMain_asks_no_program_for_a_password(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="shop"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	for _, tc := range []struct {
		name  string
		offer func(t *testing.T, main, askpass string)
	}{
		{name: "not the one in GIT_ASKPASS", offer: func(t *testing.T, _, askpass string) {
			t.Helper()
			t.Setenv("GIT_ASKPASS", askpass)
		}},
		{name: "not the one in core.askPass", offer: func(t *testing.T, main, askpass string) {
			t.Helper()
			config(t, main, "core.askPass", askpass)
		}},
		{name: "not the one in SSH_ASKPASS", offer: func(t *testing.T, _, askpass string) {
			t.Helper()
			t.Setenv("SSH_ASKPASS", askpass)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unsetenv(t, "GIT_ASKPASS")
			unsetenv(t, "SSH_ASKPASS")
			unsetenv(t, "GIT_TERMINAL_PROMPT")
			p := newPushable(t)
			runGit(t, p.main, "remote", "set-url", "origin", server.URL+"/shop.git")
			askpass, asked := prompter(t)
			tc.offer(t, p.main, askpass)

			_, err := ownGit(t, "").PushMain(t.Context(), p.main)

			var failed *git.Error
			require.ErrorAs(t, err, &failed, "expected a failed run of git")
			require.NoFileExists(t, asked, "expected no program asked for a password")
			require.Equal(t, "fatal: could not read Username for '"+server.URL+"': terminal prompts disabled", failed.PushReason(),
				"expected git's reason")
		})
	}
}

// asksAsSSH is an ssh that asks for a password with an askpass program when
// OpenSSH would with no terminal, and then is refused. $1 is its default one.
const asksAsSSH = `#!/bin/sh
case "${SSH_ASKPASS_REQUIRE-}" in
force|prefer) "${SSH_ASKPASS:-%[1]s}" ;;
never) ;;
*) [ -z "${DISPLAY-}${WAYLAND_DISPLAY-}" ] || "${SSH_ASKPASS:-%[1]s}" ;;
esac
echo 'Permission denied (publickey,password).' >&2
exit 255
`

func TestProgram_PushMain_leaves_ssh_no_program_to_ask_for_a_password(t *testing.T) {
	t.Setenv("DISPLAY", ":0")
	unsetenv(t, "SSH_ASKPASS_REQUIRE")
	unsetenv(t, "GIT_SSH")
	unsetenv(t, "GIT_SSH_COMMAND")
	p := newPushable(t)
	askpass, asked := prompter(t)
	t.Setenv("SSH_ASKPASS", askpass)
	ssh := filepath.Join(t.TempDir(), "ssh")
	testsetup.WriteScript(t, ssh, fmt.Sprintf(asksAsSSH, askpass))
	config(t, p.main, "core.sshCommand", ssh)
	config(t, p.main, "ssh.variant", "simple")
	runGit(t, p.main, "remote", "set-url", "origin", "ssh://example.invalid/shop.git")

	_, err := ownGit(t, "").PushMain(t.Context(), p.main)

	var failed *git.Error
	require.ErrorAs(t, err, &failed, "expected a failed run of git")
	require.NoFileExists(t, asked, "expected ssh to ask no program for a password")
	require.Equal(t, "fatal: Could not read from remote repository.", failed.PushReason(), "expected git's reason")
}

func TestError_PushReason_is_the_line_that_says_why_without_what_an_address_holds_of_a_user(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, stderr, want string }{
		{name: "a refused ref after the address", want: "! [rejected]        main -> main (fetch first)",
			stderr: "To /r/shop.git\n ! [rejected]        main -> main (fetch first)\nerror: failed to push some refs to '/r/shop.git'\nhint: fetch first\n"},
		{name: "a fatal line", want: "fatal: '/r/gone' does not appear to be a git repository",
			stderr: "fatal: '/r/gone' does not appear to be a git repository\nfatal: Could not read from remote repository.\n"},
		{name: "one after a warning", want: "error: src refspec main does not match any",
			stderr: "warning: slow\nerror: src refspec main does not match any\n"},
		{name: "git's own reason after what the remote said", want: "! [remote rejected] main -> main", stderr: "remote: not today\nTo /r/shop.git\n ! [remote rejected] main -> main\n"},
		{name: "what the remote said, git saying no why", want: "remote: not today", stderr: "To /r/shop.git\nremote: \nremote:    \nremote: not today        \n"},
		{name: "a remote line with no words alone", want: "To /r/shop.git", stderr: "To /r/shop.git\nremote: \n"},
		{name: "the first line when none says why", want: "Connection closed", stderr: "\n Connection closed \nby the host\n"},
		{name: "nothing written", want: "git push failed", stderr: ""},
		{name: "blank lines alone", want: "git push failed", stderr: " \n\n"},
		{name: "a password in an address", want: "fatal: unable to access 'https://example.com/shop.git/': 403",
			stderr: "fatal: unable to access 'https://owner:s3cret@example.com/shop.git/': 403\n"},
		{name: "a password with an at sign", want: "fatal: cannot reach https://example.com/shop.git",
			stderr: "fatal: cannot reach https://owner:s3@cret@example.com/shop.git\n"},
		{name: "a user alone, in each of two addresses", want: "error: ssh://example.com/a is not https://example.com/b",
			stderr: "error: ssh://git@example.com/a is not https://token@example.com/b\n"},
		{name: "a password in a first line that says no why", want: "To https://example.com/shop.git",
			stderr: "To https://owner:s3cret@example.com/shop.git\n"},
		{name: "an at sign that names no user", want: "fatal: git@example.com:shop and https://example.com/a@b",
			stderr: "fatal: git@example.com:shop and https://example.com/a@b\n"},
		{name: "an at sign in the path of an address with a port", want: "fatal: cannot reach https://example.com:443/a@b",
			stderr: "fatal: cannot reach https://example.com:443/a@b\n"},
		{name: "a password that begins with digits and has a slash", want: "fatal: unable to access 'https://127.0.0.1:1/x/': 403",
			stderr: "fatal: unable to access 'https://u:12/34@127.0.0.1:1/x/': 403\n"},
		{name: "a password with a slash, which git cannot parse",
			want:   "fatal: unable to access 'https://localhost:1/x.git/': URL rejected: Port number was not a decimal number between 0 and 65535",
			stderr: "fatal: unable to access 'https://user:pa/ss@localhost:1/x.git/': URL rejected: Port number was not a decimal number between 0 and 65535\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			failed := &git.Error{Stderr: tc.stderr}

			got := failed.PushReason()

			require.Equal(t, tc.want, got, "expected the reason of %q", tc.stderr)
		})
	}
}

func FuzzError_PushReason_is_one_line_that_says_something(f *testing.F) {
	f.Add("To /r\n ! [rejected] main -> main\n")
	f.Add("fatal: https://a:b@c/d\n")
	f.Add("")
	f.Fuzz(func(t *testing.T, stderr string) {
		got := (&git.Error{Stderr: stderr}).PushReason()

		require.NotEmpty(t, got, "expected a reason for %q", stderr)
		require.NotContains(t, got, "\n", "expected one line for %q", stderr)
	})
}
