// Black-box budget: one project's beads listed by GET /api/backlog is the happy
// path of the backlog boundary, and a project whose bd list fails, shown beside
// one that answers, is the unhappy path. The other failed runs and the failed
// prefix lookups are in backlog_failure_test.go. Each further rule is one test: no projects,
// the order of projects and an empty one, a unit's project, the lookup a backlog
// read starts, the board beside a slow bd, the limit on bd runs, and the shell
// of /backlog. Of when one bead is ready, only the labelled and listed case is
// here; the others are a table through it in backlog_ready_test.go. Then one
// test each for one bd ready run per project marking only what it lists, for
// ready running after list, and for the limit ready shares with list. The
// stand-in bd is in beads_test.go.

package server_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

func (b *beadEnv) backlog() reply {
	b.t.Helper()
	return b.do("GET", "/api/backlog", "", "")
}

// tryBacklog is backlog for a goroutine.
func (e *env) tryBacklog() (reply, error) {
	return e.tryExec(jsonRequest("GET", "/api/backlog", "", ""))
}

// backlogLater reads the backlog off the test's goroutine; a request that fails
// answers with status -1.
func (b *beadEnv) backlogLater() <-chan reply {
	out := make(chan reply, 1)
	b.reads.Go(func() {
		got, err := b.tryBacklog()
		if err != nil {
			out <- reply{status: -1, body: err.Error()}
			return
		}
		out <- got
	})
	return out
}

// awaitBacklog polls the backlog until it answers 200 with the JSON want.
func (b *beadEnv) awaitBacklog(want string) {
	b.t.Helper()
	var seen testsetup.LastSeen
	var failed error
	require.Eventually(b.t, func() bool {
		var got reply
		got, failed = b.tryBacklog()
		seen.Set("%d %s", got.status, got.body)
		return failed != nil || got.status == 200 && sameJSON(want, got.body)
	}, b.prefixWait(), 20*time.Millisecond, "expected the backlog %s, last got %v", want, &seen)
	require.NoError(b.t, failed, "expected the backlog to be answered")
}

func sameJSON(want, got string) bool {
	var w, g any
	return json.Unmarshal([]byte(want), &w) == nil && json.Unmarshal([]byte(got), &g) == nil && reflect.DeepEqual(w, g)
}

// listsOf lists the calls that list a project's beads.
func listsOf(calls []string) []string {
	return callsOfKind(calls, listCall)
}

func (b *beadEnv) lists() []string {
	b.t.Helper()
	return listsOf(b.calls())
}

// readies is the calls that list a project's ready beads.
func (b *beadEnv) readies() []string {
	b.t.Helper()
	return callsOfKind(b.calls(), readyCall)
}

func (b *beadEnv) awaitLists(n int) {
	b.t.Helper()
	awaitCount(b.t, n, "bd lists", func() (int, error) {
		calls, err := b.tryCalls()
		return len(listsOf(calls)), err
	})
}

// neverMoreRuns watches the stand-in's log for the time given and fails once
// count gives more than n of its calls, or the log cannot be read.
func (b *beadEnv) neverMoreRuns(n int, window time.Duration, what string, count func([]string) int) {
	b.t.Helper()
	var seen testsetup.LastSeen
	require.Never(b.t, func() bool {
		calls, err := b.tryCalls()
		got := count(calls)
		seen.Set("%d (%v)", got, err)
		return err != nil || got > n
	}, window, 20*time.Millisecond, "expected no more than %d %s, got %v", n, what, &seen)
}

func countLists(calls []string) int { return len(listsOf(calls)) }

func countReadies(calls []string) int { return len(callsOfKind(calls, readyCall)) }

// heldRuns counts the runs the stand-in holds back: every bd ready, and the bd
// list of the projects in listHeld.
func heldRuns(calls, listHeld []string) int {
	held := countReadies(calls)
	for _, c := range listsOf(calls) {
		if slices.ContainsFunc(listHeld, func(dir string) bool { return strings.HasPrefix(c, dir+"|") }) {
			held++
		}
	}
	return held
}

// releaser is the release of what the files of the name hold back in each
// directory, by removing them. The test's end releases too.
func (b *beadEnv) releaser(name string, dirs ...string) (release func()) {
	b.t.Helper()
	release = sync.OnceFunc(func() {
		b.t.Helper()
		for _, dir := range dirs {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				b.t.Errorf("expected %s to be released in %s: %v", name, dir, err)
			}
		}
	})
	// Registered after the wait for the reads, so that it frees them first.
	b.t.Cleanup(release)
	return release
}

// hold writes the file of the name in each directory and returns its releaser.
// A test holds once the prefixes are known, so that the backlog a failed wait
// for them reads runs nothing held.
func (b *beadEnv) hold(name string, dirs ...string) (release func()) {
	b.t.Helper()
	for _, dir := range dirs {
		// Rebuilt from b.root, as the guard on test writes does not follow a
		// range variable; the path is the same.
		rel, err := filepath.Rel(b.root, dir)
		require.NoError(b.t, err, "setup: make %s relative to the test's root", dir)
		b.write(filepath.Join(b.root, rel), name, "")
	}
	return b.releaser(name, dirs...)
}

// askProjects puts a session on the board for each of n new projects, the i-th
// named and prefixed p<i>.
func (b *beadEnv) askProjects(n int) (dirs, prefixes, entries []string) {
	b.t.Helper()
	for i := range n {
		name := fmt.Sprintf("p%d", i)
		dir := b.project(name, name)
		b.ask(fmt.Sprintf("s%d", i), dir)
		dirs, prefixes, entries = append(dirs, dir), append(prefixes, name), append(entries, listedProject(dir))
	}
	return dirs, prefixes, entries
}

// listedProject is the reply's entry of a project with no beads.
func listedProject(dir string) string {
	return fmt.Sprintf(`{"project":%q,"name":%q,"beads":[]}`, dir, filepath.Base(dir))
}

func backlogOf(projects ...string) string {
	return `{"projects":[` + strings.Join(projects, ",") + `],"reportBeads":[],"holding":[]}`
}

func TestBacklog_lists_a_projects_unclosed_beads_by_priority_then_id_without_feedback_and_rulings(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", `[
		{"id":"al-2","title":"Pick a font","status":"in_progress","priority":2,"issue_type":"task","parent":"al-9","description":"Serif or not"},
		{"id":"al-3","title":"Stop narrating","status":"open","priority":2,"issue_type":"task","labels":["feedback","triage"]},
		{"id":"al-1","title":"Fix the login","status":"open","priority":1,"issue_type":"bug"},
		{"id":"al-4","title":"Rule on ports","status":"open","priority":2,"issue_type":"task","labels":["ruling"]},
		{"id":"al-10","title":"Name the tabs","status":"blocked","priority":2,"issue_type":"feature","labels":["area:docket","ui"]},
		{"id":"al-6","title":"Shipped already","status":"closed","priority":1,"issue_type":"task"},
		{"id":"al-5","title":"Plan the epic","status":"deferred","priority":0,"issue_type":"epic"}
	]`)
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	b.requireJSON(fmt.Sprintf(`{"projects":[{"project":%q,"name":"alpha","beads":[
		{"id":"al-5","title":"Plan the epic","status":"deferred","priority":0,"type":"epic","labels":[],"ready":false},
		{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"bug","labels":[],"ready":false},
		{"id":"al-10","title":"Name the tabs","status":"blocked","priority":2,"type":"feature","labels":["area:docket","ui"],"ready":false},
		{"id":"al-2","title":"Pick a font","status":"in_progress","priority":2,"type":"task","parent":"al-9","labels":[],"ready":false}
	]}],"reportBeads":[],"holding":[{"project":%q,"id":"al-10","title":"Name the tabs","state":"stuck","reason":"blocked by hand","behind":[]}]}`,
		alpha, alpha), got, 200)
}

func TestBacklog_shows_a_failed_bd_list_on_its_project_only(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", "["+labelledBead("al-1", 2)+"]")
	beta := b.project("beta", "be")
	b.write(beta, ".listfail", "Error: database is locked\nsecond line\n")
	b.ask("s1", alpha)
	b.ask("s2", beta)
	b.awaitPrefixes("al", "be")

	got := b.backlog()

	b.requireProjects(got,
		projectWith(alpha, repliedBead("al-1", 2, false)),
		fmt.Sprintf(`{"project":%q,"name":"beta","beads":[],"error":"bd could not list the beads: Error: database is locked"}`, beta),
	)
}

func TestBacklog_answers_an_empty_list_of_projects_when_none_is_known(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")

	got := b.backlog()

	b.requireJSON(`{"projects":[],"reportBeads":[],"holding":[]}`, got, 200)
}

func TestBacklog_sorts_projects_by_directory_name_and_lists_one_with_no_unclosed_beads(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	zulu := b.project("a-dir/zulu", "zu")
	alpha := b.project("z-dir/alpha", "al")
	b.write(alpha, ".list.json", `[{"id":"al-4","title":"Rule on ports","status":"open","priority":2,"issue_type":"task","labels":["ruling"]}]`)
	b.ask("s1", zulu)
	b.ask("s2", alpha)
	b.awaitPrefixes("al", "zu")

	got := b.backlog()

	b.requireJSON(backlogOf(listedProject(alpha), listedProject(zulu)), got, 200)
}

func TestBacklog_lists_the_project_of_a_scanned_work_unit(t *testing.T) {
	t.Parallel()
	sessions, blog := t.TempDir(), filepath.Join(t.TempDir(), "blog")
	writeRecord(t, filepath.Join(blog, ".dispatch/bl-1-x/work-status/bl-1"),
		"version: 1\nunit: bl-1\nstanding: working\nproject: "+blog+"\ntitle: Tags\nstep: build\n"+liveRecord)
	writeRecord(t, filepath.Join(blog, ".prefix"), "bl\n")
	liveSession(t, sessions, blog)
	b := startBead(t, sessions)
	b.awaitPrefixes("bl")

	got := b.backlog()

	b.requireJSON(backlogOf(listedProject(blog)), got, 200)
}

func TestBacklog_starts_the_lookup_of_a_project_not_seen_yet_and_does_not_wait_for_it(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	shop := b.project("shop", "sh")
	b.write(shop, ".holdprefix", "")
	release := b.releaser(".holdprefix", shop)
	b.ask("s1", shop)

	first := b.backlog()
	release()

	b.requireJSON(`{"projects":[],"reportBeads":[]}`, first, 200)
	b.awaitBacklog(backlogOf(listedProject(shop)))
}

func TestBacklog_a_slow_bd_list_does_not_delay_the_board(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	shop := b.project("shop", "sh")
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	release := b.hold(".holdlist", shop)
	pending := b.backlogLater()
	b.awaitLists(1)

	board := b.within(3*time.Second, "the board, without waiting for bd list", b.tryBoard)
	release()

	require.Equal(t, 200, board.status, "expected the board to answer, got body %s", board.body)
	b.requireJSON(backlogOf(listedProject(shop)), <-pending, 200)
}

func TestBacklog_runs_at_most_4_bd_lists_at_once_and_still_lets_a_bead_be_read(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	dirs, prefixes, entries := b.askProjects(6)
	// The first of them again: making a project that is there changes nothing.
	p0 := b.project("p0", "p0")
	b.bead(p0, "p0-1", "Ship the cart")
	b.awaitPrefixes(prefixes...)
	release := b.hold(".holdlist", dirs...)

	first, second := b.backlogLater(), b.backlogLater()
	b.awaitLists(4)
	b.neverMoreRuns(4, 300*time.Millisecond, "bd list runs", countLists)
	inFlight := len(b.lists())
	panel := b.show("p0-1", p0)
	release()

	require.Equal(t, 4, inFlight, "expected 4 bd list runs at once over two backlog reads of 6 projects")
	b.requireBead(wantBead("p0-1", "Ship the cart"), panel)
	b.requireJSON(backlogOf(entries...), <-first, 200)
	b.requireJSON(backlogOf(entries...), <-second, 200)
}

// labelledBead is bd's entry of an open task labelled ready:dispatch.
func labelledBead(id string, priority int) string {
	return fmt.Sprintf(`{"id":%q,"title":"Install it","status":"open","priority":%d,"issue_type":"task","labels":["ready:dispatch"]}`, id, priority)
}

// repliedBead is the reply's entry of a labelledBead.
func repliedBead(id string, priority int, ready bool) string {
	return fmt.Sprintf(`{"id":%q,"title":"Install it","status":"open","priority":%d,"type":"task","labels":["ready:dispatch"],"ready":%t}`, id, priority, ready)
}

// requireProjects checks the projects of a backlog reply, for a test that says
// nothing of what holds the backlog back.
func (b *beadEnv) requireProjects(got reply, projects ...string) {
	b.t.Helper()
	require.JSONEq(b.t, "["+strings.Join(projects, ",")+"]", b.field("projects", got), "expected the projects")
}

func projectWith(dir string, beads ...string) string {
	return fmt.Sprintf(`{"project":%q,"name":%q,"beads":[%s]}`, dir, filepath.Base(dir), strings.Join(beads, ","))
}

func TestBacklog_marks_a_labelled_bead_ready_when_bd_ready_lists_it(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", `[{"id":"al-e","title":"Phone app","status":"open","priority":2,"issue_type":"task","labels":["area:docket","ready:dispatch"]}]`)
	b.write(alpha, ".ready.json", `[{"id":"al-e"}]`)
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	b.requireProjects(got, projectWith(alpha, `{"id":"al-e","title":"Phone app","status":"open","priority":2,"type":"task","labels":["area:docket","ready:dispatch"],"ready":true}`))
}

func TestBacklog_runs_bd_ready_once_in_each_project_and_marks_only_the_beads_it_lists(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", "["+labelledBead("al-1", 0)+","+labelledBead("al-2", 2)+","+labelledBead("al-3", 3)+"]")
	b.write(alpha, ".ready.json", `[{"id":"al-2"},{"id":"al-3"}]`)
	beta := b.project("beta", "be")
	b.write(beta, ".list.json", "["+labelledBead("be-1", 1)+","+labelledBead("be-2", 2)+"]")
	b.write(beta, ".ready.json", `[{"id":"be-1"}]`)
	b.ask("s1", alpha)
	b.ask("s2", beta)
	b.awaitPrefixes("al", "be")

	got := b.backlog()
	readies := b.readies()
	slices.Sort(readies)

	b.requireProjects(got,
		projectWith(alpha, repliedBead("al-1", 0, false), repliedBead("al-2", 2, true), repliedBead("al-3", 3, true)),
		projectWith(beta, repliedBead("be-1", 1, true), repliedBead("be-2", 2, false)),
	)
	require.Equal(t, []string{alpha + "|ready\x00--json\x00--limit\x000", beta + "|ready\x00--json\x00--limit\x000"}, readies, "expected one bd ready in each project")
}

func TestBacklog_runs_bd_ready_only_after_the_projects_bd_list_has_answered(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	shop := b.project("shop", "sh")
	b.write(shop, ".list.json", "["+labelledBead("sh-1", 2)+"]")
	b.write(shop, ".ready.json", `[{"id":"sh-1"}]`)
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
	release := b.hold(".holdlist", shop)

	pending := b.backlogLater()
	b.awaitLists(1)
	b.neverMoreRuns(0, 300*time.Millisecond, "bd ready runs", countReadies)
	whileListing := len(b.readies())
	release()

	require.Equal(t, 0, whileListing, "expected no bd ready while bd list has not answered")
	b.requireProjects(<-pending, projectWith(shop, repliedBead("sh-1", 2, true)))
}

func TestBacklog_runs_at_most_4_of_bd_list_and_bd_ready_together(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	dirs, prefixes, entries := b.askProjects(6)
	b.awaitPrefixes(prefixes...)
	listHeld, readyHeld := dirs[:3], dirs[3:]
	releaseLists, releaseReadies := b.hold(".holdlist", listHeld...), b.hold(".holdready", readyHeld...)
	countHeld := func(calls []string) int { return heldRuns(calls, listHeld) }

	pending := b.backlogLater()
	awaitCount(t, 4, "held bd runs", func() (int, error) {
		calls, err := b.tryCalls()
		return countHeld(calls), err
	})
	b.neverMoreRuns(4, time.Second, "held bd runs", countHeld)
	inFlight := countHeld(b.calls())
	releaseLists()
	releaseReadies()

	require.Equal(t, 4, inFlight, "expected 4 held bd runs at once, of bd list in 3 projects and bd ready in 3 others")
	b.requireJSON(backlogOf(entries...), <-pending, 200)
}

func TestBacklog_the_page_at_backlog_is_the_board_shell_with_the_backlog_view(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.do("GET", "/backlog", "", "")

	require.Equal(t, 200, got.status, "expected the shell to be served, got body %s", got.body)
	require.Equal(t, []bool{true, true}, []bool{pageFlag.MatchString(got.body), strings.Contains(got.body, `view: "backlog"`)}, "expected a page id and the backlog view in the flags")
}
