// Black-box budget: one project's beads listed by GET /api/backlog is the happy
// path of the backlog boundary, and a project whose bd list fails beside one
// that answers is the unhappy path. Each further rule is one test: no projects,
// the order of projects and an empty one, a unit's project, the lookup a backlog
// read starts, the board beside a slow bd, the limit on bd runs, and the shell
// of /backlog. The stand-in bd is in beads_test.go.

package server_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

// heldBdLimit is long enough that a held bd run ends only when its test
// releases it.
const heldBdLimit = 20 * time.Second

func (b *beadEnv) backlog() reply {
	b.t.Helper()
	return b.do("GET", "/api/backlog", "", "")
}

// tryBacklog is backlog for a goroutine.
func (b *beadEnv) tryBacklog() (reply, error) {
	return b.tryExec(jsonRequest("GET", "/api/backlog", "", ""))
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
	}, 5*time.Second, 20*time.Millisecond, "expected the backlog %s, last got %v", want, &seen)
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

func (b *beadEnv) awaitLists(n int) {
	b.t.Helper()
	awaitCount(b.t, n, "bd lists", func() (int, error) {
		calls, err := b.tryCalls()
		return len(listsOf(calls)), err
	})
}

// neverMoreLists watches the stand-in's log for the time given and fails once
// it holds more than n bd list runs, or cannot be read.
func (b *beadEnv) neverMoreLists(n int, window time.Duration) {
	b.t.Helper()
	var seen testsetup.LastSeen
	require.Never(b.t, func() bool {
		calls, err := b.tryCalls()
		lists := listsOf(calls)
		seen.Set("%q (%v)", lists, err)
		return err != nil || len(lists) > n
	}, window, 20*time.Millisecond, "expected no more than %d bd list runs, got %v", n, &seen)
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

// askHeldProjects puts a session on the board for each of n new projects, the
// i-th named and prefixed p<i>, whose bd list is held.
func (b *beadEnv) askHeldProjects(n int) (dirs, prefixes, entries []string) {
	b.t.Helper()
	for i := range n {
		name := fmt.Sprintf("p%d", i)
		dir := b.project(name, name)
		b.write(dir, ".holdlist", "")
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
	return `{"projects":[` + strings.Join(projects, ",") + `]}`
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
	]}]}`, alpha), got, 200)
}

func TestBacklog_leaves_out_a_project_whose_prefix_lookup_or_bd_list_fails(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	broken := b.project("broken", "br")
	b.write(broken, ".listfail", "Error: database is locked\n")
	plain := b.project("plain", "")
	b.ask("s1", shop)
	b.ask("s2", broken)
	b.ask("s3", plain)
	b.awaitPrefixes("br", "sh")

	got := b.backlog()

	b.requireJSON(backlogOf(listedProject(shop)), got, 200)
}

func TestBacklog_answers_an_empty_list_of_projects_when_none_is_known(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")

	got := b.backlog()

	b.requireJSON(`{"projects":[]}`, got, 200)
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

	b.requireJSON(`{"projects":[]}`, first, 200)
	b.awaitBacklog(backlogOf(listedProject(shop)))
}

func TestBacklog_a_slow_bd_list_does_not_delay_the_board(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	shop := b.project("shop", "sh")
	b.write(shop, ".holdlist", "")
	release := b.releaser(".holdlist", shop)
	b.ask("s1", shop)
	b.awaitPrefixes("sh")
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
	dirs, prefixes, entries := b.askHeldProjects(6)
	release := b.releaser(".holdlist", dirs...)
	// The first of them again: making a project that is there changes nothing.
	p0 := b.project("p0", "p0")
	b.bead(p0, "p0-1", "Ship the cart")
	b.awaitPrefixes(prefixes...)

	first, second := b.backlogLater(), b.backlogLater()
	b.awaitLists(4)
	b.neverMoreLists(4, 300*time.Millisecond)
	inFlight := len(b.lists())
	panel := b.show("p0-1", p0)
	release()

	require.Equal(t, 4, inFlight, "expected 4 bd list runs at once over two backlog reads of 6 projects")
	b.requireBead(wantBead("p0-1", "Ship the cart"), panel)
	b.requireJSON(backlogOf(entries...), <-first, 200)
	b.requireJSON(backlogOf(entries...), <-second, 200)
}

func TestBacklog_the_page_at_backlog_is_the_board_shell_with_the_backlog_view(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.do("GET", "/backlog", "", "")

	require.Equal(t, 200, got.status, "expected the shell to be served, got body %s", got.body)
	require.Equal(t, []bool{true, true}, []bool{pageFlag.MatchString(got.body), strings.Contains(got.body, `view: "backlog"`)}, "expected a page id and the backlog view in the flags")
}
