// What only a running server shows of POST /api/sessions/{session}/merge, and
// its worst failure: a hand-in git cannot make sense of. The rules of the queue
// are in internal/merge and what git is asked in internal/git.

package server_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/landbranches"
	"docket/internal/server"
	"docket/internal/testsetup"
)

// handedRepository is a main checkout with the branch fonts, one commit ahead of
// main and checked out in a worktree.
type handedRepository struct{ main, worktree, commit string }

func newHandedRepository(t *testing.T) handedRepository {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: the temporary folder's real path")
	r := handedRepository{main: filepath.Join(root, "shop"), worktree: filepath.Join(root, "shop-fonts")}
	gitIn(t, root, "init", "-q", "-b", "main", r.main)
	gitIn(t, r.main, "commit", "-q", "--allow-empty", "-m", "initial")
	gitIn(t, r.main, "worktree", "add", "-q", "-b", "fonts", r.worktree)
	gitIn(t, r.worktree, "commit", "-q", "--allow-empty", "-m", "fonts")
	out, err := exec.Command("git", "-C", r.main, "rev-parse", "fonts").Output()
	require.NoError(t, err, "setup: the commit of fonts")
	r.commit = strings.TrimSpace(string(out))
	return r
}

// handIn is the session handing in the branch from dir with the change id.
func handIn(change, session, dir, branch string) request {
	return changed(change, jsonRequest("POST", "/api/sessions/"+session+"/merge", "", mustJSONString(map[string]string{"dir": dir, "branch": branch})))
}

func TestServer_a_hand_in_from_a_worktree_is_logged_for_the_main_checkout(t *testing.T) {
	t.Parallel()
	repo, e := newHandedRepository(t), fresh(t)

	got := e.exec(handIn("s1:1", "s1", repo.worktree, "fonts"))

	e.requireJSON(`{}`, got, 200)
	lines := e.logged()
	require.Equal(t, "merge.requested", lines[len(lines)-1].Action, "expected the hand-in logged")
	require.Equal(t, "s1", lines[len(lines)-1].Session, "expected the line tagged with the session")
	require.Equal(t, map[string]any{"change": "s1:1", "format": "change", "project": repo.main, "branch": "fonts", "commit": repo.commit},
		e.lastData(), "expected the main checkout, the branch and its commit")
}

func TestServer_a_hand_in_sent_again_is_queued_once_also_when_the_branch_is_gone(t *testing.T) {
	t.Parallel()
	repo, e := newHandedRepository(t), fresh(t)
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	logged := e.logged()
	gitIn(t, repo.main, "worktree", "remove", repo.worktree)
	gitIn(t, repo.main, "branch", "-q", "-D", "fonts")

	got := e.exec(handIn("s1:1", "s1", repo.worktree, "fonts"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, logged, e.logged(), "expected nothing more logged")
}

func TestServer_a_hand_in_of_a_branch_that_waits_logs_nothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, session string
		status        int
	}{
		{name: "by its own session is taken", session: "s1", status: 200},
		{name: "by another session is refused", session: "s2", status: 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, e := newHandedRepository(t), fresh(t)
			e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
			logged := e.logged()

			got := e.exec(handIn(tc.session+":2", tc.session, repo.main, "fonts"))

			require.Equal(t, tc.status, got.status, "expected this status, got %s", got.body)
			require.Equal(t, logged, e.logged(), "expected nothing more logged")
		})
	}
}

func TestServer_a_branch_waits_on_after_a_new_log_file_and_a_restart(t *testing.T) {
	t.Parallel()
	repo, e := newHandedRepository(t), freshDaily(t)
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	e.startNewFile()
	e = e.restartDaily()

	got := e.exec(handIn("s2:1", "s2", repo.main, "fonts"))

	require.Equal(t, 409, got.status, "expected fonts to wait still as s1's, got %s", got.body)
}

func TestServer_a_hand_in_git_cannot_make_sense_of_is_refused_with_its_reason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// inRepository says whether the folder handed in from is in one.
		inRepository bool
		branch, want string
	}{
		{name: "a folder in no repository", inRepository: false, branch: "fonts", want: "not a git repository"},
		{name: "a branch that is not there", inRepository: true, branch: "cart", want: "fatal: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, e := newHandedRepository(t), fresh(t)
			dirs := map[bool]string{true: repo.main, false: t.TempDir()}

			got := e.exec(handIn("s1:1", "s1", dirs[tc.inRepository], tc.branch))

			reason := e.errorText(got, 400)
			require.Contains(t, reason, tc.want, "expected git's reason")
			require.NotContains(t, reason, "\n", "expected its first line alone")
			require.Empty(t, e.logged(), "expected nothing logged")
		})
	}
}

func TestServer_refuses_a_hand_in_before_git_is_run(t *testing.T) {
	t.Parallel()
	// The server runs in a folder of docket's own repository, so "." would find
	// one.
	relative := handIn("s1:1", "s1", ".", "main")
	asText := handIn("s1:1", "s1", "/work/shop", "fonts")
	asText.headers["Content-Type"] = "text/plain"
	for _, tc := range []struct {
		name   string
		sent   request
		status int
		want   string
	}{
		{name: "a blank folder", sent: handIn("s1:1", "s1", "", "main"), status: 400, want: "dir must be an absolute path"},
		{name: "a relative folder", sent: relative, status: 400, want: "dir must be an absolute path"},
		{name: "not posted as JSON", sent: asText, status: 415, want: "Content-Type must be application/json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.exec(tc.sent)

			require.Equal(t, tc.want, e.errorText(got, tc.status), "expected why it is refused")
			require.Empty(t, e.logged(), "expected nothing logged")
		})
	}
}

// hangingGit is a git that makes the file running and then answers nothing,
// under the limit.
func hangingGit(t *testing.T, limit time.Duration) (git server.Git, running string) {
	t.Helper()
	dir := t.TempDir()
	path, running := filepath.Join(dir, "git"), filepath.Join(dir, "running")
	testsetup.WriteScript(t, path, "#!/bin/sh\n: > '"+running+"'\nexec sleep 60\n")
	return server.Git{Path: path, Limit: limit}, running
}

func TestServer_a_hand_in_git_does_not_answer_within_its_limit_is_a_bad_gateway(t *testing.T) {
	t.Parallel()
	git, _ := hangingGit(t, 100*time.Millisecond)
	e := startRex(t, func(s *rexSetup) { s.git = git })

	got := e.exec(handIn("s1:1", "s1", t.TempDir(), "fonts"))

	require.Equal(t, "git did not answer in time", e.errorText(got, 502), "expected why it is not taken")
	require.Empty(t, e.logged(), "expected nothing logged")
}

func TestServer_Close_while_git_runs_for_a_hand_in_cuts_it_off_unanswered(t *testing.T) {
	t.Parallel()
	git, running := hangingGit(t, time.Minute)
	e, dir := startRex(t, func(s *rexSetup) { s.git = git }), t.TempDir()
	var got reply
	var err error
	var sending sync.WaitGroup
	sending.Go(func() {
		got, err = e.tryExec(handIn("s1:1", "s1", dir, "fonts"))
	})
	require.Eventually(t, func() bool { _, err := os.Stat(running); return err == nil }, 10*time.Second, 10*time.Millisecond,
		"expected git to be run")

	e.stop()
	sending.Wait()

	require.Error(t, err, "expected the connection cut, got %d %s", got.status, got.body)
	require.Empty(t, e.logged(), "expected nothing logged")
}

func TestServer_a_hand_in_git_fails_with_two_lines_is_refused_with_the_first(t *testing.T) {
	t.Parallel()
	repo, e := newHandedRepository(t), fresh(t)
	// The extension first: git sets nothing in a repository it cannot read.
	gitIn(t, repo.main, "config", "extensions.foo", "true")
	gitIn(t, repo.main, "config", "core.repositoryformatversion", "1")

	got := e.exec(handIn("s1:1", "s1", repo.main, "fonts"))

	require.Equal(t, "fatal: unknown repository extension found:", e.errorText(got, 400), "expected the first line of git's reason")
	require.Empty(t, e.logged(), "expected nothing logged")
}

// landsWith has a server land with the stand-in.
func landsWith(standIn testsetup.LandStandIn) server.Option {
	return server.WithLandBranches(landbranches.Program{Beside: standIn.Dir, Grace: 10 * time.Second})
}

// lands has the server of a rexEnv land with the stand-in.
func lands(standIn testsetup.LandStandIn) func(*rexSetup) {
	return func(s *rexSetup) { s.opts = append(s.opts, landsWith(standIn)) }
}

func standInLandBranches(t *testing.T) testsetup.LandStandIn {
	t.Helper()
	return testsetup.LinkStandInLandBranches(t, t.TempDir())
}

// awaitCalls waits until land-branches has been run n times.
func awaitCalls(t *testing.T, standIn testsetup.LandStandIn, n int) {
	t.Helper()
	require.Eventually(t, func() bool { return len(standIn.Calls(t)) >= n }, 10*time.Second, 10*time.Millisecond,
		"expected land-branches to be run %d times", n)
}

func TestServer_runs_a_handed_in_branch_and_gives_its_session_the_outcome(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	e := startRex(t, lands(standIn))
	e.docket.Watch(t.Context())
	e.linked("claude-1")

	// s2 is on the board, and has no land tool all the same.
	e.post("s2", "story-1", "Which port?")

	e.given(handIn("s1:1", "claude-1", repo.worktree, "fonts"), handIn("s2:1", "s2", repo.main, "cart"))
	e.awaitLines("merge.finished", 2)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "cart"}}, standIn.Calls(t),
		"expected one run each, for the main checkout")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads, then call the land tool."}`,
		e.claim("claude-1"), 200)
	e.requireJSON(`{"batch":"b2","text":"cart landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s2"), 200)
	require.Equal(t, 204, e.claim("claude-1").status, "expected nothing more for claude-1")
}

// overlapping is a run that notes in the file overlap that it began while
// another went on. That of fonts goes on while it is held.
const overlapping = `
mkdir "$d/busy" 2>/dev/null || echo "$branch" >> "$d/overlap"
i=0
while [ -f "$d/hold/$branch" ] && [ "$i" -lt 600 ]; do sleep 0.05; i=$((i+1)); done
rmdir "$d/busy" 2>/dev/null
printf '{"outcome":"landed","branch":"%s","commit":"c0ffee00c0ffee","tests":1}\n' "$branch"`

func TestServer_lands_one_branch_at_a_time_over_all_projects(t *testing.T) {
	t.Parallel()
	shop, till, standIn := newHandedRepository(t), newHandedRepository(t), standInLandBranches(t)
	gitIn(t, shop.main, "branch", "cart")
	gitIn(t, till.main, "branch", "menu")
	standIn.Behaves(t, overlapping)
	release := standIn.Holds(t, "fonts")
	e := startRex(t, lands(standIn), dailyLog)
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", shop.worktree, "fonts"))
	awaitCalls(t, standIn, 1)

	e.given(handIn("s2:1", "s2", shop.main, "cart"), handIn("s2:2", "s2", till.main, "menu"))
	release()
	e.awaitLines("merge.finished", 3)

	require.Equal(t, []testsetup.LandCall{{Repo: shop.main, Branch: "fonts"}, {Repo: shop.main, Branch: "cart"}, {Repo: till.main, Branch: "menu"}},
		standIn.Calls(t), "expected the branches in the order they came")
	require.NoFileExists(t, filepath.Join(standIn.Dir, "overlap"), "expected no run while another went on")
}

func TestServer_a_new_log_file_while_branches_are_landing_and_waiting_changes_nothing(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	release := standIn.Holds(t, "fonts")
	e := startRex(t, lands(standIn), dailyLog)
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"), handIn("s2:1", "s2", repo.main, "cart"))
	awaitCalls(t, standIn, 1)
	// Handed in again by its own session while it is being landed.
	logged := e.logged()
	e.given(handIn("s1:2", "s1", repo.main, "fonts"))
	require.Equal(t, logged, e.logged(), "expected nothing logged for a branch being landed")

	e.startNewFile()
	release()
	e.awaitLines("merge.finished", 2)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "cart"}}, standIn.Calls(t), "expected one run each")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
}

func TestServer_a_branch_that_did_not_land_is_said_once_and_stays_aside(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	gitIn(t, repo.main, "branch", "menu")
	gitIn(t, repo.main, "branch", "till")
	standIn.Fails(t, "fonts", "main has no script/test")
	standIn.Fails(t, "till", "")
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), dailyLog, func(s *rexSetup) { s.stderr = stderr })
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"), handIn("s3:1", "s3", repo.main, "till"), handIn("s2:1", "s2", repo.main, "cart"))
	e.awaitLines("merge.finished", 1)

	e.startNewFile()
	e.given(handIn("s2:2", "s2", repo.main, "menu"))
	e.awaitLines("merge.finished", 1)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "till"}, {Repo: repo.main, Branch: "cart"}, {Repo: repo.main, Branch: "menu"}},
		standIn.Calls(t), "expected fonts and till run once, also with a new log file")
	require.Equal(t, 1, strings.Count(stderr.String(), "cannot land fonts of "+repo.main+": main has no script/test\n"),
		"expected it said once, got %q", stderr.String())
	require.Equal(t, 1, strings.Count(stderr.String(), "cannot land till of "+repo.main+": exit status 4\n"),
		"expected a run with no stderr said once by its status, got %q", stderr.String())
}

func TestServer_Close_ends_the_run_under_way_and_waits_for_it(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	standIn.Holds(t, "fonts")
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), dailyLog, func(s *rexSetup) { s.stderr = stderr })
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	awaitCalls(t, standIn, 1)
	pid := standIn.PID(t)

	e.stop()

	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected land-branches to have ended")
	require.NotContains(t, stderr.String(), "cannot land", "expected nothing said of a run docket ended")
	require.NotContains(t, readText(t, e.path), "merge.landed", "expected fonts not landed")
}

func TestServer_once_stopping_logs_the_run_that_lands_and_begins_no_other(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	release := standIn.Holds(t, "fonts")
	e := startRex(t, lands(standIn), dailyLog)
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"), handIn("s2:1", "s2", repo.main, "cart"))
	awaitCalls(t, standIn, 1)

	e.stopping()
	release()
	e.awaitLines("merge.finished", 1)
	e.stop()

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}}, standIn.Calls(t), "expected no run for cart")
}

func TestServer_a_hand_in_answered_with_nothing_logged_is_remembered_once_the_branch_has_landed(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	release := standIn.Holds(t, "fonts")
	e := startRex(t, lands(standIn))
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	awaitCalls(t, standIn, 1)
	e.given(handIn("s1:2", "s1", repo.main, "fonts"))
	release()
	e.awaitLines("merge.finished", 1)
	logged := e.logged()

	got := e.exec(handIn("s1:2", "s1", repo.main, "fonts"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, logged, e.logged(), "expected nothing more logged")
}

func TestServer_after_a_restart_a_branch_that_waited_is_not_run_by_a_later_hand_in(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	standIn.Fails(t, "fonts", "main has no script/test")
	e := startRex(t, lands(standIn))
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	awaitCalls(t, standIn, 1)
	e.stop()
	e.restarted()
	e.docket.Watch(t.Context())

	refused := e.exec(handIn("s2:1", "s2", repo.main, "fonts"))
	e.given(handIn("s2:2", "s2", repo.main, "cart"))
	e.awaitLines("merge.finished", 1)

	require.Equal(t, 409, refused.status, "expected fonts to wait still as s1's, got %s", refused.body)
	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "cart"}}, standIn.Calls(t),
		"expected fonts run before the restart alone, and cart past it")
}
