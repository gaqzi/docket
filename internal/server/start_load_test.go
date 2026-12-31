// Black-box budget: none; each test is one server rule of a start that waits for
// its project's environment to load. The limit, one load per key and a stop of
// a load are in internal/server/internal/envload, and the page's own tries in
// e2e/sessions/start.spec.ts.

package server_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
	"docket/internal/testsetup"
)

// loadingEnvrc is an .envrc that adds a line to the file "loads" beside it and
// does not end until release, after which it runs then.
func loadingEnvrc(then string) string {
	return "echo load >>loads\nwhile [ ! -f go ]; do sleep 0.02; done\n" + then
}

// releaseLoads lets the loads of loadingEnvrc in dir end.
func releaseLoads(t *testing.T, dir string) {
	t.Helper()
	testsetup.WriteFile(t, filepath.Join(dir, "go"), "")
}

// loadsBegun is what the file "loads" in dir holds.
func loadsBegun(dir string) string {
	text, err := os.ReadFile(filepath.Join(dir, "loads"))
	if err != nil {
		return ""
	}
	return string(text)
}

// startLoading is startWithDirenv with text as the project's allowed .envrc. The
// loads are let go when the test ends.
func startLoading(t *testing.T, text string, change ...func(*rexSetup)) (*rexEnv, string) {
	t.Helper()
	e, dir, _ := startWithDirenv(t, change...)
	allow(t, dir, text)
	t.Cleanup(func() { releaseLoads(t, dir) })
	return e, dir
}

func (e *rexEnv) awaitLoad(dir string) {
	e.t.Helper()
	require.Eventually(e.t, func() bool { return loadsBegun(dir) != "" }, 10*time.Second, 10*time.Millisecond, "expected a load begun")
}

// claudeTabs is how many tabs rex was asked to open.
func (e *rexEnv) claudeTabs() (n int) {
	e.t.Helper()
	for _, c := range e.rexCalls() {
		if slices.Contains(c, "claude") {
			n++
		}
	}
	return n
}

func TestServer_tries_of_a_start_during_its_load_are_answered_by_it_and_hold_up_no_other_start(t *testing.T) {
	t.Parallel()
	e, dir := startLoading(t, loadingEnvrc(""))
	e.mkdir(filepath.Join(e.workspace, "plain"))
	first := e.inBackground(t.Context(), okStart())
	e.awaitLoad(dir)
	again := e.inBackground(t.Context(), okStart())

	other := e.exec(startRequest("p1:2", "plain", "auto", "meanwhile"))
	meanwhile := e.claudeTabs()
	releaseLoads(t, dir)
	got, gotAgain := e.received(first), e.received(again)

	require.Equal(t, 200, other.status, "expected the other start taken: %s", other.body)
	require.Equal(t, 1, meanwhile, "expected the other start's tab alone while the load ran")
	require.Equal(t, 200, got.status, "expected the start taken after the load: %s", got.body)
	require.Equal(t, 200, gotAgain.status, "expected the second try taken: %s", gotAgain.body)
	require.JSONEq(t, got.body, gotAgain.body, "expected both tries answered alike")
	require.Equal(t, 2, e.claudeTabs(), "expected one tab more")
	require.Equal(t, "load\n", loadsBegun(dir), "expected one load")
}

func TestServer_keeps_the_refusal_of_a_start_whose_load_failed_for_its_later_tries(t *testing.T) {
	t.Parallel()
	e, dir := startLoading(t, loadingEnvrc("exit 1\n"))
	first := e.inBackground(t.Context(), okStart())
	e.awaitLoad(dir)
	during := e.inBackground(t.Context(), okStart())
	releaseLoads(t, dir)
	got, gotDuring := e.received(first), e.received(during)
	allow(t, dir, "true\n")

	later := e.exec(okStart())

	require.Contains(t, e.errorText(got, 400), "the .envrc in "+dir+" did not load:", "expected the start refused")
	require.Equal(t, got, gotDuring, "expected the try during the load answered by it")
	require.Equal(t, got, later, "expected the later try to get the same")
	require.Equal(t, "load\n", loadsBegun(dir), "expected one load")
	require.Equal(t, 0, e.claudeTabs(), "expected no tab")
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
}

func TestServer_opens_the_tab_of_a_start_whose_sender_is_gone_once_it_has_loaded(t *testing.T) {
	t.Parallel()
	e, dir := startLoading(t, loadingEnvrc(""))
	ctx, gone := context.WithCancel(t.Context())
	sent := e.inBackground(ctx, okStart())
	e.awaitLoad(dir)

	gone()
	<-sent
	releaseLoads(t, dir)

	e.awaitLine("p1", "session.started")
	require.Equal(t, 1, e.claudeTabs(), "expected one tab")
}

func TestServer_refuses_a_start_whose_envrc_is_no_longer_allowed_once_it_has_loaded(t *testing.T) {
	t.Parallel()
	e, dir := startLoading(t, "rm .envrc.allowed\n")

	got := e.exec(okStart())

	require.Equal(t, "direnv has not allowed the .envrc in "+dir+": run 'direnv allow' in "+dir, e.errorText(got, 400), "expected it checked again")
	require.Equal(t, 0, e.claudeTabs(), "expected no tab")
}

func TestServer_a_start_whose_tab_rex_has_takes_it_with_no_load(t *testing.T) {
	t.Parallel()
	e, dir := startLoading(t, "echo load >>loads\n")
	e.log.fail = true
	e.exec(okStart())
	e.restarted()

	got := e.exec(okStart())

	require.Equal(t, 200, got.status, "expected the tab taken: %s", got.body)
	require.Equal(t, "load\n", loadsBegun(dir), "expected only the first try's load")
	require.Equal(t, 1, e.claudeTabs(), "expected one tab")
}

func TestServer_a_stop_ends_a_load_and_leaves_its_start_unanswered(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, dir := startLoading(t, loadingEnvrc(""), func(s *rexSetup) { s.stderr = stderr })
	sent := e.inBackground(t.Context(), okStart())
	e.awaitLoad(dir)

	e.stopping()
	got := <-sent
	e.stop()

	require.Error(t, got.err, "expected no answer, got %d %s", got.reply.status, got.reply.body)
	require.Equal(t, []logged(nil), e.logged(), "expected nothing logged")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func TestServer_does_not_count_a_load_in_the_time_limit_on_rex(t *testing.T) {
	t.Parallel()
	e, _ := startLoading(t, "sleep 2.5\n", func(s *rexSetup) { s.rex.Limit = 2 * time.Second })

	got := e.exec(okStart())

	require.Equal(t, 200, got.status, "expected the start taken: %s", got.body)
}

// Two starts that each found no Rex session would each create one, and Rex then
// takes no start for the name they share.
func TestServer_looks_for_an_earlier_tab_one_start_at_a_time(t *testing.T) {
	t.Parallel()
	e, _ := startLoading(t, "true\n")
	e.standIn("no-session", "")
	e.standIn("hold-ls", "")
	listed := func() int { return count(e.commands(), "ls --json") }
	first := e.inBackground(t.Context(), okStart())
	require.Eventually(t, func() bool { return listed() == 1 }, 10*time.Second, 10*time.Millisecond, "expected the first start to list the sessions")
	second := e.inBackground(t.Context(), startRequest("p1:2", "docket", "auto", firstPrompt))

	require.Never(t, func() bool { return listed() > 1 }, 500*time.Millisecond, 20*time.Millisecond, "expected the second start to wait")
	e.removeStandIn("hold-ls")
	got, gotSecond := e.received(first), e.received(second)

	require.Equal(t, 200, got.status, "expected the start taken: %s", got.body)
	require.Equal(t, 200, gotSecond.status, "expected the other taken: %s", gotSecond.body)
	require.Equal(t, 1, count(e.commands(), "new docket"), "expected one session created")
}

// restartLoading is landedEnv, with its hand-off written, where the project's
// .envrc is text.
func restartLoading(t *testing.T, text string, change ...func(*rexSetup)) (e *rexEnv, dir string) {
	t.Helper()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	e, logDir := landedEnv(t, append(change, func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })...)
	dir = filepath.Join(e.workspace, "docket")
	allow(t, dir, text)
	t.Cleanup(func() { releaseLoads(t, dir) })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	return e, dir
}

// pollUntil polls until the log holds a line of the action.
func (e *rexEnv) pollUntil(action string) {
	e.t.Helper()
	require.Eventually(e.t, func() bool {
		e.poll(4 * time.Minute)
		return slices.ContainsFunc(e.lines(), func(l loggedLine) bool { return l.Action == action })
	}, 10*time.Second, 10*time.Millisecond, "expected a %s line", action)
}

func TestServer_a_restart_waits_for_its_load_off_the_poll_and_holds_up_no_start(t *testing.T) {
	t.Parallel()
	e, dir := restartLoading(t, loadingEnvrc(""))
	e.mkdir(filepath.Join(e.workspace, "plain"))
	lines := len(e.lines())

	e.poll(4 * time.Minute)
	e.awaitLoad(dir)
	e.poll(4 * time.Minute)
	other := e.exec(startRequest("p1:2", "plain", "auto", "meanwhile"))
	waiting := e.newActions(lines)
	releaseLoads(t, dir)
	e.pollUntil("session.replaced")

	require.Equal(t, 200, other.status, "expected the other start taken: %s", other.body)
	require.Equal(t, []string{"handoff.complete", "session.started"}, waiting, "expected no line of the restart while it loads")
	require.Equal(t, []string{"handoff.complete", "session.started", "restart.opening", "session.started", "session.closed", "session.replaced"},
		e.newActions(lines), "expected the restart once loaded")
	require.Equal(t, "load\n", loadsBegun(dir), "expected one load")
}

// landedIn starts a session in the project under the change id, has the Claude
// session id report in from it and types a land into it.
func (e *rexEnv) landedIn(project, change, session string) {
	e.t.Helper()
	start := e.started(startRequest(change, project, "auto", "meanwhile"))
	e.requireOK(e.reportIn(session, start.TabLabel))
	e.landed(session)
}

// newActionsBySession is newActions of each session apart.
func (e *rexEnv) newActionsBySession(n int) map[string][]string {
	e.t.Helper()
	did := map[string][]string{}
	for _, l := range e.newLines(n) {
		did[l.Session] = append(did[l.Session], l.Action)
	}
	return did
}

func TestServer_other_landings_go_on_while_a_restart_loads(t *testing.T) {
	t.Parallel()
	e, dir := restartLoading(t, loadingEnvrc(""))
	logDir := filepath.Dir(e.home)
	e.mkdir(filepath.Join(e.workspace, "plain"))
	// claude-2 hands off and claude-3 does not, both in a project with no .envrc.
	e.landedIn("plain", "p1:2", "claude-2")
	e.landedIn("plain", "p1:3", "claude-3")
	// In the background, so that a poll that waited for the load fails the test.
	e.pollInBackground(4 * time.Minute)()
	e.awaitLoad(dir)
	e.writeHandOff(logDir, "claude-2", handOffFile)
	lines := len(e.lines())

	e.pollInBackground(11 * time.Minute)()

	did := e.newActionsBySession(lines)
	require.Equal(t, map[string][]string{
		"claude-2": {"handoff.complete", "restart.opening", "session.started", "session.closed", "session.replaced"},
		"claude-3": {"handoff.asked-again"},
	}, did, "expected the other landings' hand-off, restart, close and reminder, and nothing of the loading one")
	require.Equal(t, "load\n", loadsBegun(dir), "expected one load")
}

func TestServer_a_card_posted_while_a_restart_loads_calls_it_off_and_opens_no_tab(t *testing.T) {
	t.Parallel()
	e, dir := restartLoading(t, loadingEnvrc(""))
	e.poll(4 * time.Minute)
	e.awaitLoad(dir)
	e.asks("claude-1", "which port?")
	releaseLoads(t, dir)

	e.pollUntil("land.called-off")
	e.poll(time.Hour)

	require.Equal(t, 1, e.claudeTabs(), "expected no tab but the landing session's")
}

func TestServer_a_stop_ends_the_load_of_a_restart_and_logs_nothing_of_it(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, dir := restartLoading(t, loadingEnvrc(""), func(s *rexSetup) { s.stderr = stderr })
	lines := len(e.lines())
	e.poll(4 * time.Minute)
	e.awaitLoad(dir)

	e.stopping()
	e.poll(4 * time.Minute)
	e.stop()

	require.Equal(t, []string{"handoff.complete"}, e.newActions(lines), "expected no line of the restart")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func TestScheduler_opens_the_tab_of_a_run_once_it_has_loaded(t *testing.T) {
	t.Parallel()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	e := newScheduler(t, "linux", func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })
	allow(t, e.alpha, loadingEnvrc(""))
	t.Cleanup(func() { releaseLoads(t, e.alpha) })
	e.beads(e.alpha, phone)
	e.knowProjects("al")
	e.switchOn()
	e.awaitLoad(e.alpha)
	e.settle()
	waiting := e.windowsAsked()

	releaseLoads(t, e.alpha)
	// No pass is sent: the end of the load asks for one.
	e.awaitStarts(1)

	require.Empty(t, waiting, "expected no tab while it loads")
	require.Len(t, e.windowsAsked(), 1, "expected one tab")
	require.Equal(t, "load\n", loadsBegun(e.alpha), "expected one load")
}

// brokenRuns is a switched-on scheduler with one slot and the two projects alpha
// and beta, each with a bead and an .envrc that adds a line to its file "loads"
// and fails.
func brokenRuns(t *testing.T) (e *schedEnv, beta string) {
	t.Helper()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	e = newScheduler(t, "linux", func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })
	beta = e.project(filepath.Join(e.workspace, "beta"), "be")
	for _, dir := range []string{e.alpha, beta} {
		allow(t, dir, "echo load >>loads\nexit 1\n")
	}
	e.beads(e.alpha, phone)
	e.beads(beta, epic("be-e", "Shop", 2))
	e.knowProjects("al", "be")
	e.switchOn()
	require.Eventually(t, func() bool { return loadsBegun(beta) != "" }, 10*time.Second, 10*time.Millisecond, "expected beta loaded after alpha failed")
	return e, beta
}

func TestScheduler_loads_each_broken_run_once_as_their_loads_end(t *testing.T) {
	t.Parallel()
	e, beta := brokenRuns(t)

	again := func() bool { return loadsBegun(e.alpha) != "load\n" || loadsBegun(beta) != "load\n" }

	require.Never(t, again, time.Second, 20*time.Millisecond, "expected no load tried again")
}

func TestScheduler_tries_a_failed_load_again_at_once_when_the_slots_are_set(t *testing.T) {
	t.Parallel()
	e, _ := brokenRuns(t)

	e.setSlots(2)

	require.Eventually(t, func() bool { return loadsBegun(e.alpha) == "load\nload\n" }, 10*time.Second, 10*time.Millisecond, "expected alpha loaded again")
}
