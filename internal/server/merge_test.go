// What only a running server shows of POST /api/sessions/{session}/merge, and
// its worst failure: a hand-in that cannot be landed. The rules of the queue
// are in internal/merge, the reasons for a refusal and their order in
// internal/server/internal/handin and what git is asked in internal/git.

package server_test

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/landbranches"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
	"docket/internal/testsetup"
)

// handedRepository is a main checkout with the branch fonts, one commit ahead of
// main and checked out in a worktree. main has a script/test.
type handedRepository struct{ main, worktree, commit string }

func newHandedRepository(t *testing.T) handedRepository {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: the temporary folder's real path")
	r := handedRepository{main: filepath.Join(root, "shop"), worktree: filepath.Join(root, "shop-fonts")}
	gitIn(t, root, "init", "-q", "-b", "main", r.main)
	require.NoError(t, os.MkdirAll(filepath.Join(r.main, "script"), 0o700), "setup: the folder of the checks")
	require.NoError(t, os.WriteFile(filepath.Join(r.main, "script", "test"), []byte("#!/bin/sh\n"), 0o600), "setup: the checks")
	gitIn(t, r.main, "add", "script/test")
	gitIn(t, r.main, "commit", "-q", "-m", "initial")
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
	require.Equal(t, map[string]any{"change": "s1:1", "project": repo.main, "branch": "fonts", "commit": repo.commit},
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

// fontsWaits is a server on which fonts of repo waits, handed in by s1, which is
// named "Fonts".
func fontsWaits(t *testing.T, repo handedRepository) *env {
	t.Helper()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.rename("p1:1", "s1", "Fonts")
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	return e
}

func TestServer_a_hand_in_of_a_branch_that_waits_logs_nothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, session, want string
		status              int
	}{
		{name: "by its own session is taken", session: "s1", want: `{}`, status: 200},
		{name: "by another session is refused", session: "s2", want: `{"error":"fonts was handed in by Fonts"}`, status: 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := newHandedRepository(t)
			e := fontsWaits(t, repo)
			logged := e.logged()

			got := e.exec(handIn(tc.session+":2", tc.session, repo.main, "fonts"))

			e.requireJSON(tc.want, got, tc.status)
			require.Equal(t, logged, e.logged(), "expected nothing more logged")
		})
	}
}

func TestServer_a_branch_that_waits_as_another_s_is_refused_first_for_what_keeps_it_from_landing(t *testing.T) {
	t.Parallel()
	repo := newHandedRepository(t)
	e := fontsWaits(t, repo)
	gitIn(t, repo.main, "rm", "-q", "script/test")
	gitIn(t, repo.main, "commit", "-q", "-m", "no checks")

	got := e.exec(handIn("s2:1", "s2", repo.main, "fonts"))

	require.Equal(t, "main has no script/test", e.errorText(got, 400), "expected why it cannot land")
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

func TestServer_a_hand_in_of_a_branch_that_is_not_there_is_refused_and_nothing_is_run(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	e := startRex(t, lands(standIn))
	e.docket.Watch(t.Context())

	got := e.exec(handIn("s1:1", "s1", repo.main, "nope"))

	require.Equal(t, "there is no branch nope", e.errorText(got, 400), "expected why it is not taken")
	require.Empty(t, e.logged(), "expected nothing logged")
	require.Empty(t, standIn.Calls(t), "expected land-branches not run")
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

// execWithin is exec, and fails the test when no answer comes within d. It has a
// client of its own, as one request's timeout must not end another.
func (e *env) execWithin(d time.Duration, r request) reply {
	e.t.Helper()
	client := &http.Client{Timeout: d, Transport: e.srv.Client().Transport}
	req, err := http.NewRequestWithContext(e.t.Context(), r.method, e.srv.URL+r.path, strings.NewReader(r.body))
	require.NoError(e.t, err, "expected the request to be made")
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	res, err := client.Do(req)
	require.NoError(e.t, err, "expected %s %s to be answered within %s", r.method, r.path, d)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(e.t, err, "expected the answer of %s %s to be read", r.method, r.path)
	return reply{status: res.StatusCode, body: string(body)}
}

func TestServer_answers_a_request_while_git_runs_for_a_hand_in(t *testing.T) {
	t.Parallel()
	git, running := hangingGit(t, time.Minute)
	e, dir := startRex(t, func(s *rexSetup) { s.git = git }), t.TempDir()
	var err error
	var sending sync.WaitGroup
	sending.Go(func() {
		_, err = e.tryExec(handIn("s1:1", "s1", dir, "fonts"))
	})
	require.Eventually(t, func() bool { _, err := os.Stat(running); return err == nil }, 10*time.Second, 10*time.Millisecond,
		"expected git to be run")

	// A hand-in looks for its change under the server's lock before all else.
	got := e.execWithin(10*time.Second, handIn("s2:1", "s2", "", "fonts"))

	require.Equal(t, "dir must be an absolute path", e.errorText(got, 400), "expected the second hand-in answered")
	e.stop()
	sending.Wait()
	require.Error(t, err, "expected the first hand-in unanswered all along, and cut off")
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

func TestServer_a_branch_being_landed_is_refused_also_in_a_new_log_file_and_run_again_once_its_outcome_came(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	release := standIn.Holds(t, "fonts")
	e := startRex(t, lands(standIn), dailyLog)
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"), handIn("s2:1", "s2", repo.main, "cart"))
	awaitCalls(t, standIn, 1)
	// Handed in again by its own session while it is being landed.
	const wait = toldToWait
	logged := e.logged()
	require.Equal(t, wait, e.errorText(e.exec(handIn("s1:2", "s1", repo.main, "fonts")), 409), "expected to be told to wait")
	gitIn(t, repo.worktree, "commit", "-q", "--allow-empty", "-m", "more fonts")
	require.Equal(t, wait, e.errorText(e.exec(handIn("s1:3", "s1", repo.main, "fonts")), 409), "expected to be told to wait with a new commit too")
	e.requireJSON(`{}`, e.exec(handIn("s1:1", "s1", repo.worktree, "fonts")), 200)
	require.Equal(t, logged, e.logged(), "expected nothing logged for a branch being landed")

	e.startNewFile()
	logged = e.logged()
	require.Equal(t, wait, e.errorText(e.exec(handIn("s1:4", "s1", repo.main, "fonts")), 409), "expected to be told to wait also in a new log file")
	require.Equal(t, logged, e.logged(), "expected nothing logged in the new log file")
	release()
	e.awaitLines("merge.finished", 2)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "cart"}}, standIn.Calls(t), "expected one run each")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
	require.Equal(t, "unknown session s1", e.errorText(e.claim("s1"), 404), "expected s1 told once, with nothing more in line")

	e.given(handIn("s1:5", "s1", repo.main, "fonts"))
	e.awaitLines("merge.finished", 3)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "cart"}, {Repo: repo.main, Branch: "fonts"}},
		standIn.Calls(t), "expected fonts run once more when handed in after the outcome")
}

func TestServer_a_branch_whose_landing_broke_is_run_again_by_a_hand_in_in_its_project_alone(t *testing.T) {
	t.Parallel()
	shop, till, standIn := newHandedRepository(t), newHandedRepository(t), standInLandBranches(t)
	gitIn(t, shop.main, "branch", "cart")
	gitIn(t, till.main, "branch", "menu")
	gitIn(t, till.main, "branch", "tray")
	standIn.Fails(t, "fonts", "main has no script/test")
	standIn.Fails(t, "cart", "")
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), dailyLog, func(s *rexSetup) { s.stderr = stderr })
	// Handed in before docket looks, so that no hand-in comes after a run broke.
	e.given(handIn("s1:1", "s1", shop.worktree, "fonts"), handIn("s3:1", "s3", shop.main, "cart"))
	e.docket.Watch(t.Context())
	awaitCalls(t, standIn, 2)

	// Neither another project's hand-in frees them, also in a new log file, nor
	// one that is refused or was taken before.
	e.startNewFile()
	e.given(handIn("s2:1", "s2", till.main, "menu"))
	e.awaitLines("merge.finished", 1)
	require.Equal(t, 409, e.exec(handIn("s2:2", "s2", shop.main, "fonts")).status, "expected s1's fonts refused to s2")
	require.Equal(t, 400, e.exec(handIn("s2:3", "s2", shop.main, "nope")).status, "expected a branch that is not there refused")
	e.given(handIn("s1:1", "s1", shop.worktree, "fonts"), handIn("s2:4", "s2", till.main, "tray"))
	e.awaitLines("merge.finished", 2)
	require.Equal(t, []testsetup.LandCall{{Repo: shop.main, Branch: "fonts"}, {Repo: shop.main, Branch: "cart"}, {Repo: till.main, Branch: "menu"}, {Repo: till.main, Branch: "tray"}},
		standIn.Calls(t), "expected fonts and cart of shop run once")

	standIn.Works(t, "fonts")
	logged := e.logged()
	e.requireJSON(`{}`, e.exec(handIn("s1:2", "s1", shop.main, "fonts")), 200)
	require.Equal(t, logged, e.logged(), "expected fonts, which waits, taken with nothing logged")
	e.awaitLines("merge.finished", 3)
	awaitCalls(t, standIn, 6)

	require.Equal(t, []testsetup.LandCall{{Repo: shop.main, Branch: "fonts"}, {Repo: shop.main, Branch: "cart"}}, standIn.Calls(t)[4:],
		"expected both of shop run again")
	require.Equal(t, 1, strings.Count(stderr.String(), "cannot land fonts of "+shop.main+": main has no script/test\n"),
		"expected fonts said once, got %q", stderr.String())
	require.Eventually(t, func() bool {
		return strings.Count(stderr.String(), "cannot land cart of "+shop.main+": exit status 4\n") == 2
	},
		10*time.Second, 10*time.Millisecond, "expected a run with no stderr said by its status, for each run, got %q", stderr)
}

func TestServer_Close_ends_the_run_under_way_and_a_restart_runs_what_waits_again_in_order(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	release := standIn.Holds(t, "fonts")
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), dailyLog, func(s *rexSetup) { s.stderr = stderr })
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"), handIn("s2:1", "s2", repo.main, "cart"))
	awaitCalls(t, standIn, 1)
	pid := standIn.PID(t)

	e.stop()

	require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected land-branches to have ended")
	require.NotContains(t, stderr.String(), "cannot land", "expected nothing said of a run docket ended")
	require.NotContains(t, readText(t, e.path), "merge.landed", "expected fonts not landed")

	release()
	e.restarted()
	e.docket.Watch(t.Context())
	e.awaitLines("merge.finished", 2)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "cart"}},
		standIn.Calls(t), "expected fonts run again, and after that cart")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
	require.Equal(t, "unknown session s1", e.errorText(e.claim("s1"), 404), "expected s1 told once")
}

func TestServer_an_outcome_written_after_SIGTERM_is_logged_and_told_once_after_restarts(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	// Says it landed only once it gets SIGTERM; the limit ends a test gone wrong.
	standIn.Behaves(t, `trap 'printf "{\"outcome\":\"landed\",\"branch\":\"fonts\",\"commit\":\"c0ffee00c0ffee\",\"tests\":1}\n"; exit 0' TERM
: > "$d/ready"
i=0
while [ "$i" -lt 600 ]; do sleep 0.05; i=$((i+1)); done`)
	e := startRex(t, lands(standIn), dailyLog)
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(standIn.Dir, "ready")); return err == nil },
		10*time.Second, 10*time.Millisecond, "expected land-branches to be under way")

	e.stop()

	require.Contains(t, readText(t, e.path), "merge.landed", "expected fonts logged as landed before docket ended")

	// The queue is built again from the log.
	require.NoError(t, os.Remove(filepath.Join(filepath.Dir(e.path), "projection", "merge.json")), "setup: delete merge.json")
	e.restarted()
	e.docket.Watch(t.Context())
	e.awaitLines("merge.finished", 1)
	e.restarted()

	require.Len(t, standIn.Calls(t), 1, "expected fonts not run again")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at c0ffee00. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
	require.Equal(t, "unknown session s1", e.errorText(e.claim("s1"), 404), "expected s1 told once")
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
	gitIn(t, repo.main, "branch", "cart")
	release := standIn.Holds(t, "fonts")
	e := startRex(t, lands(standIn))
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	awaitCalls(t, standIn, 1)
	// cart waits its turn, and is handed in again.
	e.given(handIn("s1:2", "s1", repo.main, "cart"), handIn("s1:3", "s1", repo.main, "cart"))
	release()
	e.awaitLines("merge.finished", 2)
	logged := e.logged()

	got := e.exec(handIn("s1:3", "s1", repo.main, "cart"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, logged, e.logged(), "expected nothing more logged")
}

func TestServer_after_a_restart_a_branch_whose_landing_broke_is_tried_again(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	standIn.Fails(t, "fonts", "main has no script/test")
	e := startRex(t, lands(standIn))
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	awaitCalls(t, standIn, 1)
	e.stop()
	standIn.Works(t, "fonts")
	e.restarted()

	e.docket.Watch(t.Context())
	e.awaitLines("merge.finished", 1)

	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "fonts"}, {Repo: repo.main, Branch: "fonts"}},
		standIn.Calls(t), "expected fonts run again at the start")
}

// ownGit has the server of a rexEnv run the real git with no configuration but
// the repository's own, as a push is changed by the owner's.
func ownGit(t *testing.T) func(*rexSetup) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "git")
	testsetup.WriteScript(t, path, "#!/bin/sh\nGIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 exec git \"$@\"\n")
	return func(s *rexSetup) {
		s.git = server.Git{Path: path, Limit: 8 * time.Second, PushLimit: time.Minute}
	}
}

// remoteOf gives main of repo the same branch of a new bare repository as its
// upstream, and returns that repository.
func remoteOf(t *testing.T, repo handedRepository) string {
	t.Helper()
	remote := filepath.Join(filepath.Dir(repo.main), "shop.git")
	gitIn(t, repo.main, "init", "-q", "--bare", "-b", "main", remote)
	gitIn(t, repo.main, "remote", "add", "origin", remote)
	gitIn(t, repo.main, "push", "-q", "-u", "origin", "main")
	return remote
}

// mainOf is the commit of main in the repository at dir.
func mainOf(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "refs/heads/main").Output()
	require.NoError(t, err, "expected the commit of main in %s", dir)
	return strings.TrimSpace(string(out))
}

// movesMain is a run that does move main to the branch, and says so.
const movesMain = `
GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$repo" merge -q --ff-only "$branch" >&2 || exit 4
printf '{"outcome":"landed","branch":"%s","commit":"%s","tests":1}\n' "$branch" "$(git -C "$repo" rev-parse refs/heads/main)"`

// pushOf is what the merge.finished line says of the push.
func (e *env) pushOf() any {
	e.t.Helper()
	for _, line := range e.logged() {
		if line.Action == "merge.finished" {
			return decodeMap(e.t, string(line.Data))["push"]
		}
	}
	return nil
}

// Black box, with the refused push below.
func TestServer_a_branch_that_landed_is_pushed_before_its_session_is_told(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	remote := remoteOf(t, repo)
	standIn.Behaves(t, movesMain)
	e := startRex(t, lands(standIn), ownGit(t))
	e.docket.Watch(t.Context())

	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	e.awaitLines("merge.finished", 1)

	require.Equal(t, repo.commit, mainOf(t, remote), "expected the remote's main at what landed")
	require.Equal(t, "done", e.pushOf(), "expected the push logged")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at `+repo.commit[:8]+` and is pushed. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
}

func TestServer_a_push_the_remote_refuses_is_told_with_git_s_reason(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	remote := remoteOf(t, repo)
	// The remote's main gets a commit that the repository does not have.
	elsewhere := filepath.Join(filepath.Dir(repo.main), "elsewhere")
	gitIn(t, repo.main, "clone", "-q", remote, elsewhere)
	gitIn(t, elsewhere, "commit", "-q", "--allow-empty", "-m", "theirs")
	gitIn(t, elsewhere, "push", "-q", "origin", "main")
	theirs := mainOf(t, remote)
	standIn.Behaves(t, movesMain)
	e := startRex(t, lands(standIn), ownGit(t))
	e.docket.Watch(t.Context())

	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	e.awaitLines("merge.finished", 1)

	require.Equal(t, theirs, mainOf(t, remote), "expected the remote's main kept")
	require.Equal(t, "! [rejected]        main -> main (fetch first)", e.pushOf(), "expected git's reason logged")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at `+repo.commit[:8]+` but could not be pushed: ! [rejected]        main -> main (fetch first). Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
}

func TestServer_Close_ends_the_push_under_way_and_a_restart_pushes_and_tells_without_a_run(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	remote := remoteOf(t, repo)
	standIn.Behaves(t, movesMain)
	// The hook's child is what the push started. Its id is moved into place.
	testsetup.WriteScript(t, filepath.Join(repo.main, ".git", "hooks", "pre-push"),
		"#!/bin/sh\nsleep 30 &\necho $! >child.tmp\nmv child.tmp child\nwait\n")
	stderr := &syncBuffer{}
	e := startRex(t, lands(standIn), ownGit(t), func(s *rexSetup) { s.stderr = stderr })
	e.docket.Watch(t.Context())
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	child := filepath.Join(repo.main, "child")
	require.Eventually(t, func() bool { _, err := os.Stat(child); return err == nil }, 10*time.Second, 10*time.Millisecond,
		"expected main to be pushed")
	pid, err := strconv.Atoi(strings.TrimSpace(readText(t, child)))
	require.NoError(t, err, "setup: the child's process id")

	e.stop()

	require.Eventually(t, func() bool { return syscall.Kill(pid, 0) == syscall.ESRCH }, 5*time.Second, 10*time.Millisecond,
		"expected what the push started to have ended")
	require.Contains(t, readText(t, e.path), "merge.landed", "expected fonts logged as landed")
	require.NotContains(t, readText(t, e.path), "merge.finished", "expected fonts not told of")
	require.NotContains(t, stderr.String(), "fonts", "expected nothing said of a push docket ended")

	require.NoError(t, os.Remove(filepath.Join(repo.main, ".git", "hooks", "pre-push")), "setup: remove the hook")
	e.restarted()
	e.docket.Watch(t.Context())
	e.awaitLines("merge.finished", 1)

	main := mainOf(t, repo.main)
	require.Equal(t, main, mainOf(t, remote), "expected the remote's main to have fonts")
	require.Len(t, standIn.Calls(t), 1, "expected fonts not run again")
	e.requireJSON(`{"batch":"b1","text":"fonts landed on main at `+main[:8]+` and is pushed. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`,
		e.claim("s1"), 200)
	require.Equal(t, "unknown session s1", e.errorText(e.claim("s1"), 404), "expected s1 told once")
}

// Which landings a hand-in calls off is in internal/session/landing.
func TestServer_a_hand_in_calls_a_landing_off_and_the_session_lands_again_once_it_has_heard(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	e, logDir := landedEnv(t, lands(standIn))
	e.requireJSON(`{"error":"there is no branch nope"}`, e.exec(handIn("claude-1:1", "claude-1", repo.main, "nope")), 400)

	got := e.exec(handIn("claude-1:2", "claude-1", repo.main, "fonts"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, marks{"landNote": "landing called off: fonts is to land first"}, e.marks("claude-1"), "expected the landing called off")
	lines := e.logged()
	require.Equal(t, []string{"land.typed", "merge.requested", "land.called-off"}, e.actions()[len(lines)-3:],
		"expected one call-off, after the hand-in and none for the refused one")
	require.Equal(t, map[string]any{"branch": "fonts"}, e.lastData(), "expected the line to name the branch")

	e.docket.Watch(t.Context())
	e.awaitLines("merge.finished", 1)
	require.Equal(t, 200, e.claim("claude-1").status, "setup: claim what came of fonts")
	calls := len(e.rexCalls())

	e.landed("claude-1")

	require.Contains(t, e.rexCallsAfter(calls), typingCalls("block:b1", landMessage(logDir, "claude-1"))[1], `expected "land the plane" typed`)
}

// -no-merge is docket given no land-branches.
func TestServer_without_land_branches_lands_and_pushes_nothing_of_what_waits_at_its_start(t *testing.T) {
	t.Parallel()
	repo := newHandedRepository(t)
	gitIn(t, repo.main, "branch", "cart")
	remote := remoteOf(t, repo)
	pushed := mainOf(t, remote)
	// main is ahead of the remote, as after a landing that is not finished.
	gitIn(t, repo.main, "commit", "-q", "--allow-empty", "-m", "cart landed")
	e := startRex(t, ownGit(t))
	e.given(handIn("s1:1", "s1", repo.main, "cart"), handIn("s2:1", "s2", repo.worktree, "fonts"))
	e.stop()
	l, err := log.Open(e.path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("s1", logline.ActionMergeLanded, logline.MergeLanded{Project: repo.main, Branch: "cart", Commit: mainOf(t, repo.main), Tests: 1})
	require.NoError(t, err, "setup: log that cart landed")
	e.restarted()

	e.docket.Watch(t.Context())

	e.neverMoreLines("merge.finished", 0)
	e.neverMoreLines("merge.returned", 0)
	require.Equal(t, pushed, mainOf(t, remote), "expected nothing pushed")
}

// The log is that of a docket that ended between the hand-in's line and the
// call-off's. The landing is left to the next look, which no Watch makes here.
func TestServer_a_hand_in_that_finds_its_branch_waiting_calls_no_landing_off_by_itself(t *testing.T) {
	t.Parallel()
	repo := newHandedRepository(t)
	e, _ := landedEnv(t)
	e.stop()
	l, err := log.Open(e.path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("claude-1", logline.ActionMergeRequested, logline.MergeRequested{Project: repo.main, Branch: "fonts", Commit: repo.commit})
	require.NoError(t, err, "setup: log that fonts waits")
	e.restarted()
	logged := e.logged()

	got := e.exec(handIn("claude-1:1", "claude-1", repo.main, "fonts"))

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, logged, e.logged(), "expected nothing logged, so nothing called off")
}

// toldToWait is what the session is told when it hands in fonts while it is
// being landed, or once it has landed and before it is told.
const toldToWait = `fonts is being landed. Wait for the message about it, then rebase on main and call the merge tool again. Also write down why you handed it in again: bd -C /home/ba/workspace/docket comments add dk-p096 "<what you changed, and why after the first hand-in>"`

// landedFontsText is what s1 claims of fonts when nothing is pushed.
const landedFontsText = `{"batch":"b1","text":"fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."}`

func TestServer_a_hand_in_of_a_branch_that_has_landed_is_refused_after_a_restart_while_an_earlier_branch_runs(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	release := standIn.Holds(t, "cart")
	e := startRex(t, lands(standIn))
	e.given(handIn("s2:1", "s2", repo.main, "cart"), handIn("s1:1", "s1", repo.worktree, "fonts"))
	e.stop()
	l, err := log.Open(e.path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("s1", logline.ActionMergeLanded, logline.MergeLanded{Project: repo.main, Branch: "fonts", Commit: "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b", Tests: 1})
	require.NoError(t, err, "setup: log that fonts landed")
	e.restarted()
	e.docket.Watch(t.Context())
	awaitCalls(t, standIn, 1)
	logged := e.logged()

	own := e.exec(handIn("s1:2", "s1", repo.main, "fonts"))
	others := e.exec(handIn("s2:2", "s2", repo.main, "fonts"))

	require.Equal(t, toldToWait, e.errorText(own, 409), "expected s1 to be told to wait")
	require.Equal(t, "fonts was handed in by s1", e.errorText(others, 409), "expected s2 to be told whose it is")
	require.Equal(t, logged, e.logged(), "expected nothing logged")
	release()
	e.awaitLines("merge.finished", 2)
	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "cart"}}, standIn.Calls(t), "expected fonts not run again")
	// cart was told first.
	e.requireJSON(strings.Replace(landedFontsText, "b1", "b2", 1), e.claim("s1"), 200)
}

func TestServer_a_hand_in_refused_for_a_landed_branch_has_that_branch_alone_finished(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	standIn.Fails(t, "cart", "no space left on device")
	e := startRex(t, lands(standIn))
	e.given(handIn("s2:1", "s2", repo.main, "cart"), handIn("s1:1", "s1", repo.worktree, "fonts"))
	// cart breaks, which logs nothing. Then fonts lands, and the write after the
	// one that logs that fails.
	failed := make(chan struct{})
	e.log.onAppend = func() { e.log.fail = true }
	e.log.onFail = sync.OnceFunc(func() { close(failed) })
	e.docket.Watch(t.Context())
	<-failed
	e.log.fail, e.log.onAppend = false, nil

	// Another session's hand-in of it has nothing run.
	require.Equal(t, "fonts was handed in by s1", e.errorText(e.exec(handIn("s2:2", "s2", repo.main, "fonts")), 409), "expected s2 to be told whose it is")
	e.neverMoreLines("merge.finished", 0)

	got := e.exec(handIn("s1:2", "s1", repo.main, "fonts"))

	require.Equal(t, toldToWait, e.errorText(got, 409), "expected s1 to be told to wait")
	e.awaitLines("merge.finished", 1)
	require.Equal(t, []testsetup.LandCall{{Repo: repo.main, Branch: "cart"}, {Repo: repo.main, Branch: "fonts"}}, standIn.Calls(t),
		"expected neither branch run again")
	e.requireJSON(landedFontsText, e.claim("s1"), 200)
}

func TestServer_a_hand_in_refused_while_its_branch_is_pushed_tries_nothing_again(t *testing.T) {
	t.Parallel()
	repo, standIn := newHandedRepository(t), standInLandBranches(t)
	gitIn(t, repo.main, "branch", "cart")
	remoteOf(t, repo)
	gitIn(t, repo.main, "commit", "-q", "--allow-empty", "-m", "to be pushed")
	standIn.Fails(t, "cart", "no space left on device")
	// The push waits for the file "go", for 30 s at most.
	testsetup.WriteScript(t, filepath.Join(repo.main, ".git", "hooks", "pre-push"),
		"#!/bin/sh\n: >pushing\ni=0\nwhile [ ! -e go ] && [ $i -lt 600 ]; do sleep 0.05; i=$((i+1)); done\n")
	e := startRex(t, lands(standIn), ownGit(t))
	e.given(handIn("s2:1", "s2", repo.main, "cart"), handIn("s1:1", "s1", repo.worktree, "fonts"))
	e.docket.Watch(t.Context())
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(repo.main, "pushing")); return err == nil },
		10*time.Second, 10*time.Millisecond, "expected main to be pushed")

	got := e.exec(handIn("s1:2", "s1", repo.main, "fonts"))

	require.Equal(t, toldToWait, e.errorText(got, 409), "expected s1 to be told to wait")
	writeFile(t, filepath.Join(repo.main, "go"), "")
	e.awaitLines("merge.finished", 1)
	require.Never(t, func() bool { return len(standIn.Calls(t)) > 2 }, 300*time.Millisecond, 20*time.Millisecond,
		"expected cart not run again")
}

func TestServer_without_land_branches_refuses_a_hand_in_of_a_branch_that_has_landed(t *testing.T) {
	t.Parallel()
	repo := newHandedRepository(t)
	e := startRex(t)
	e.given(handIn("s1:1", "s1", repo.worktree, "fonts"))
	e.stop()
	l, err := log.Open(e.path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("s1", logline.ActionMergeLanded, logline.MergeLanded{Project: repo.main, Branch: "fonts", Commit: repo.commit, Tests: 1})
	require.NoError(t, err, "setup: log that fonts landed")
	e.restarted()

	got := e.exec(handIn("s1:2", "s1", repo.main, "fonts"))

	require.Equal(t, toldToWait, e.errorText(got, 409), "expected s1 to be told to wait")
}
