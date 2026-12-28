// A bead's priority set with POST /api/beads/{id}/priority. The black-box pair
// of this boundary, p and a number with its dropped connection and the tap on the
// priority button, is in e2e/backlog/priority.spec.ts. Here each rule is one test: the bd
// run, its project and its log line; the refusals; a change docket cannot
// confirm the project of yet, the second lookup of a failed one, and one it
// cannot confirm at all; a failed bd
// run; one that outlasts the limit; a resend, also after a restart, and one that arrives while bd still
// runs; a client that has gone; the limit on bd runs; the board beside a slow
// bd; a log with older lines; the Docket-Seq of a backlog read; a change cut
// off by, or arriving after, docket's stop; what Close does with the running
// and the waiting ones; and a bd that a signal stopped, ended by it or catching
// it. The stand-in bd is in beads_test.go.

package server_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

const prioritizedAction = "bead.prioritized"

// priorityRequest sets the priority of the bead id as page p1 does, with the
// change id.
func priorityRequest(change, id, project string, priority int) request {
	path := "/api/beads/" + url.PathEscape(id) + "/priority?project=" + url.QueryEscape(project)
	return changed(change, pageRequest(path, `{"priority":`+strconv.Itoa(priority)+`}`))
}

// alpha is a server that knows the project alpha with the prefix al.
func alpha(t *testing.T, limit time.Duration) (*beadEnv, string) {
	t.Helper()
	return alphaWithStderr(t, limit, nil)
}

// alphaWithStderr is alpha with the server's stderr lines going to stderr.
func alphaWithStderr(t *testing.T, limit time.Duration, stderr io.Writer) (*beadEnv, string) {
	t.Helper()
	b := startBeadWithLimit(t, "", stderr, limit)
	dir := b.project("alpha", "al")
	b.ask("s1", dir)
	b.awaitPrefixes("al")
	return b, dir
}

// restartBead stops the server and starts one on the same log and bd.
func (b *beadEnv) restartBead() *beadEnv {
	b.t.Helper()
	return b.restartBeadWith("", nil)
}

// restartBeadWith is restartBead with sessions as the server's sessions folder
// and stderr for its stderr lines.
func (b *beadEnv) restartBeadWith(sessions string, stderr io.Writer) *beadEnv {
	b.t.Helper()
	b.srv.Close()
	return serveBead(b.t, b.root, sessions, stderr, b.limit)
}

func (b *beadEnv) updates() []string {
	b.t.Helper()
	return callsOfKind(b.calls(), updateKind)
}

func countUpdates(calls []string) int { return len(callsOfKind(calls, updateKind)) }

// updateCall is the stand-in's log of bd setting the priority in dir.
func updateCall(dir, id string, priority int) string {
	return dir + "|update\x00--priority\x00" + strconv.Itoa(priority) + "\x00--\x00" + id
}

func (b *beadEnv) awaitUpdates(n int) {
	b.t.Helper()
	awaitCount(b.t, n, "bd update runs", func() (int, error) {
		calls, err := b.tryCalls()
		return countUpdates(calls), err
	})
}

// awaitPrioritized waits until the log holds n bead.prioritized lines.
func (e *env) awaitPrioritized(n int) {
	e.t.Helper()
	awaitCount(e.t, n, "bead.prioritized lines", func() (int, error) {
		raw, err := os.ReadFile(e.path)
		return strings.Count(string(raw), `"action":"`+prioritizedAction+`"`), err
	})
}

// prioritized is the bead.prioritized lines of the log.
func (e *env) prioritized() []logged {
	e.t.Helper()
	return e.lines(prioritizedAction)
}

// sendOn runs trip on a goroutine that Close waits for, and gives what it got.
func (b *beadEnv) sendOn(trip func() sentReply) <-chan sentReply {
	out := make(chan sentReply, 1)
	b.reads.Go(func() { out <- trip() })
	return out
}

// sendLater sends r off the test's goroutine.
func (b *beadEnv) sendLater(r request) <-chan sentReply {
	b.t.Helper()
	req := b.newRequest(r, strings.NewReader(r.body))
	return b.sendOn(func() sentReply { return b.roundTrip(req) })
}

func TestPriority_is_set_with_bd_update_in_the_beads_project_and_logged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		asked    string
		priority int
		ranIn    string
	}{
		{"the lowest priority in the asked project", "b-second", 0, "b-second"},
		{"the highest, no project asked", "", 4, "a-first"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, "")
			first := b.project("a-first", "al")
			second := b.project("b-second", "al")
			b.bead(first, "al-1", "First's bead")
			b.bead(second, "al-1", "Second's bead")
			b.ask("s1", first)
			b.ask("s2", second)
			b.awaitPrefixes("al")
			b.awaitTitle("al-1", second, "Second's bead")
			b.awaitTitle("al-1", "", "First's bead")
			asked := map[string]string{"a-first": first, "b-second": second}[tt.asked]
			ranIn := map[string]string{"a-first": first, "b-second": second}[tt.ranIn]

			seq := b.changeSeq(priorityRequest("p1:1", "al-1", asked, tt.priority))

			require.Equal(t, "3", seq, "expected Docket-Seq of the reply, the seq of the line after the two asks")
			require.Equal(t, []string{updateCall(ranIn, "al-1", tt.priority)}, b.updates(), "expected bd update run once, in the project")
			lines := b.prioritized()
			require.Len(t, lines, 1, "expected one bead.prioritized line")
			require.Equal(t, []any{3, "p1"}, []any{lines[0].Seq, lines[0].Session}, "expected the line's seq and the page as its session")
			require.Equal(t, map[string]any{"id": "al-1", "project": ranIn, "priority": float64(tt.priority), "change": "p1:1", "format": "change"},
				decodeMap(t, string(lines[0].Data)), "expected the line's data")
		})
	}
}

func TestPriority_a_request_that_is_not_valid_is_refused_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	const outOfRange = "priority must be 0 to 4"
	tests := []struct {
		name   string
		page   string
		change string
		body   string
		want   string
	}{
		{"below 0", "p1", "p1:1", `{"priority":-1}`, outOfRange},
		{"above 4", "p1", "p1:1", `{"priority":5}`, outOfRange},
		{"no priority", "p1", "p1:1", `{}`, outOfRange},
		{"a fraction", "p1", "p1:1", `{"priority":1.5}`, outOfRange},
		{"a string", "p1", "p1:1", `{"priority":"1"}`, outOfRange},
		{"no page header", "", "p1:1", `{"priority":1}`, "missing Docket-Page header"},
		{"a change id that is not valid", "p1", "p1_1", `{"priority":1}`, "Docket-Change is not valid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b, _ := alpha(t, bdLimit)
			r := priorityRequest(tt.change, "al-1", "", 1)
			r.headers["Docket-Page"], r.body = tt.page, tt.body
			before := b.logged()

			got := b.exec(r)

			b.requireRefused(got, 400, tt.want, before)
		})
	}
}

// awaitAnswer sends r until it is answered other than 503, as the page does.
func (b *beadEnv) awaitAnswer(r request) reply {
	b.t.Helper()
	var seen testsetup.LastSeen
	var got reply
	var failed error
	require.Eventually(b.t, func() bool {
		got, failed = b.tryExec(r)
		seen.Set("%d %s", got.status, got.body)
		return failed != nil || got.status != 503
	}, b.prefixWait(), 20*time.Millisecond, "expected an answer other than 503, last got %v%v", &seen, backlogAtFailure{b.env})
	require.NoError(b.t, failed, "expected the change to be answered")
	return got
}

// requireLands sends r as awaitAnswer does and requires it to be answered 200
// with {}.
func (b *beadEnv) requireLands(r request) {
	b.t.Helper()
	got := b.awaitAnswer(r)
	require.Equal(b.t, 200, got.status, "expected the change to land, got body %s%v", got.body, backlogAtFailure{b.env})
	b.requireJSON(`{}`, got, 200)
}

// requireRefused is requireError for a change that ran no bd update and logged
// nothing since before.
func (b *beadEnv) requireRefused(got reply, status int, want string, before []logged) {
	b.t.Helper()
	b.requireError(got, status, want)
	require.Equal(b.t, []string(nil), b.updates(), "expected no bd update run")
	require.Equal(b.t, before, b.logged(), "expected nothing logged")
}

func TestPriority_a_change_is_answered_503_while_its_prefix_is_looked_up_and_lands_after(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		id     string
		named  bool
		prefix string
	}{
		{"the named project", "al-1", true, "al"},
		{"no project named, a child bead of a hyphenated prefix", "my-app-3.1", false, "my-app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBeadWithLimit(t, "", nil, heldBdLimit)
			dir := b.project("alpha", tt.prefix)
			b.write(dir, ".holdprefix", "")
			release := b.releaser(".holdprefix", dir)
			b.ask("s1", dir)
			b.board()
			asked := map[bool]string{true: dir}[tt.named]
			change := priorityRequest("p1:1", tt.id, asked, 1)
			before := b.logged()

			refused := b.exec(change)

			b.requireRefused(refused, 503, "docket does not know the beads of "+tt.prefix+" yet", before)
			release()
			b.requireLands(change)
			require.Equal(t, []string{updateCall(dir, tt.id, 1)}, b.updates(), "expected bd update run once")
		})
	}
}

// Only the change itself is sent after the restart: no board or backlog read
// starts the lookup.
func TestPriority_a_change_kept_across_a_restart_starts_the_lookups_and_lands(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.write(dir, ".holdprefix", "")
	release := b.releaser(".holdprefix", dir)
	b = b.restartBead()
	change := priorityRequest("p1:1", "al-1", dir, 1)
	before := b.logged()

	refused := b.exec(change)

	b.requireRefused(refused, 503, "docket does not know the beads of al yet", before)
	release()
	b.requireLands(change)
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once")
}

func TestPriority_waits_for_the_named_project_and_does_not_run_bd_in_another_of_its_prefix(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	first := b.project("a-first", "al")
	second := b.project("b-second", "al")
	b.write(second, ".holdprefix", "")
	release := b.releaser(".holdprefix", second)
	b.ask("s1", first)
	b.ask("s2", second)
	b.awaitPrefixes("al")
	change := priorityRequest("p1:1", "al-1", second, 1)
	before := b.logged()

	refused := b.exec(change)

	b.requireRefused(refused, 503, "docket does not know the beads of al yet", before)
	release()
	b.requireLands(change)
	require.Equal(t, []string{updateCall(second, "al-1", 1)}, b.updates(), "expected bd update run once, in the named project")
}

func TestPriority_a_named_project_whose_lookup_failed_is_refused_and_no_other_of_its_prefix_runs_bd(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	first := b.project("a-first", "al")
	second := b.project("b-second", "al")
	b.write(second, ".prefixfail", "Error: database is locked\n")
	b.ask("s1", first)
	b.ask("s2", second)
	b.awaitPrefixes("al")
	change := priorityRequest("p1:1", "al-1", second, 1)
	before := b.logged()

	got := b.awaitAnswer(change)
	again := b.exec(change)

	b.requireRefused(got, 400, "docket cannot confirm that al-1 is a bead of "+second, before)
	b.requireRefused(again, 400, "docket cannot confirm that al-1 is a bead of "+second, before)
	lookup := "|config\x00get\x00issue_prefix"
	require.Equal(t, []string{first + lookup, second + lookup, second + lookup}, sorted(b.lookups()), "expected two lookups of the failing project, and no third")
}

// repeatUntilLookups sends r until bd has run n prefix lookups, and gives the
// answers.
func (b *beadEnv) repeatUntilLookups(n int, r request) []reply {
	b.t.Helper()
	var seen testsetup.LastSeen
	var answers []reply
	var failed error
	require.Eventually(b.t, func() bool {
		var calls []string
		calls, failed = b.tryCalls()
		lookups := callsOfKind(calls, lookupCall)
		seen.Set("%q", lookups)
		if failed != nil || len(lookups) >= n {
			return true
		}
		var got reply
		got, failed = b.tryExec(r)
		answers = append(answers, got)
		return failed != nil
	}, b.prefixWait(), 20*time.Millisecond, "expected %d prefix lookups, got %v%v", n, &seen, backlogAtFailure{b.env})
	require.NoError(b.t, failed, "expected the request to be answered")
	return answers
}

func (b *beadEnv) requireEachRefused(got []reply, status int, want string, before []logged) {
	b.t.Helper()
	for _, r := range got {
		b.requireRefused(r, status, want, before)
	}
}

// No backlog is read, so the change itself starts the second lookup.
func TestPriority_a_change_starts_the_second_lookup_of_a_failed_one_and_lands(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	dir := b.project("alpha", "al")
	b.write(dir, ".prefixfailonce", "Error: database is locked\n")
	release := b.releaser(".holdprefix", dir)
	b.ask("s1", dir)
	change := priorityRequest("p1:1", "al-1", dir, 1)
	before := b.logged()
	const notYet = "docket does not know the beads of al yet"

	starting := b.repeatUntilLookups(2, change)
	during := b.exec(change)

	b.requireEachRefused(starting, 503, notYet, before)
	b.requireRefused(during, 503, notYet, before)
	release()
	b.requireLands(change)
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once")
}

func TestPriority_a_change_waits_for_a_second_lookup_that_a_backlog_read_started(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	dir := b.project("alpha", "al")
	b.write(dir, ".prefixfailonce", "Error: database is locked\n")
	release := b.releaser(".holdprefix", dir)
	b.ask("s1", dir)
	b.board()
	b.repeatUntilLookups(2, jsonRequest("GET", "/api/backlog", "", ""))
	change := priorityRequest("p1:1", "al-1", dir, 1)
	before := b.logged()

	during := b.exec(change)

	b.requireRefused(during, 503, "docket does not know the beads of al yet", before)
	release()
	b.requireLands(change)
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once")
}

func TestPriority_a_change_no_lookup_can_confirm_is_refused_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	const cannotConfirm = "docket cannot confirm that "
	tests := []struct {
		name  string
		id    string
		asked string
		want  string
	}{
		{"an id that does not fit the named project's prefix", "al-my-fix", "a-first", cannotConfirm + "al-my-fix is a bead of DIR"},
		{"a named project with another prefix, while another project has the id's", "al-1", "shop", cannotConfirm + "al-1 is a bead of DIR"},
		{"a project docket does not know", "al-1", "elsewhere", cannotConfirm + "al-1 is a bead of DIR"},
		{"no project named and no known project with the prefix", "my-app-3.1", "", "docket does not know the beads of my-app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, "")
			first := b.project("a-first", "al")
			shop := b.project("shop", "sh")
			b.ask("s1", first)
			b.ask("s2", shop)
			b.awaitPrefixes("al", "sh")
			asked := map[string]string{"a-first": first, "shop": shop, "elsewhere": filepath.Join(b.root, "projects", "elsewhere")}[tt.asked]
			before := b.logged()

			got := b.exec(priorityRequest("p1:1", tt.id, asked, 1))

			b.requireRefused(got, 400, strings.ReplaceAll(tt.want, "DIR", asked), before)
		})
	}
}

func TestPriority_a_named_project_with_another_prefix_is_refused_while_another_project_is_looked_up(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	shop := b.project("shop", "sh")
	slow := b.project("slow", "al")
	b.write(slow, ".holdprefix", "")
	b.ask("s1", shop)
	b.ask("s2", slow)
	b.awaitPrefixes("sh")
	before := b.logged()

	got := b.exec(priorityRequest("p1:1", "al-1", shop, 1))

	b.requireRefused(got, 400, "docket cannot confirm that al-1 is a bead of "+shop, before)
}

// The first board read scans the work-status units, which may name a project
// docket does not know yet.
func TestPriority_a_change_docket_cannot_confirm_is_answered_503_until_the_units_are_scanned(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		id     string
		asked  string
		prefix string
		want   string
	}{
		{"a named project docket does not know", "al-1", "elsewhere", "al", "docket cannot confirm that al-1 is a bead of DIR"},
		{"no project named and a prefix no project uses", "zz-1", "", "zz", "docket does not know the beads of zz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, t.TempDir())
			asked := map[string]string{"elsewhere": filepath.Join(b.root, "projects", "elsewhere")}[tt.asked]
			change := priorityRequest("p1:1", tt.id, asked, 1)

			unscanned := b.exec(change)

			b.requireRefused(unscanned, 503, "docket does not know the beads of "+tt.prefix+" yet", nil)
			b.ask("s1", b.project("alpha", "al"))
			b.awaitPrefixes("al")
			before := b.logged()
			b.requireRefused(b.exec(change), 400, strings.ReplaceAll(tt.want, "DIR", asked), before)
		})
	}
}

// After the restart the log makes the project known, and no board is read, so no
// units are scanned.
func TestPriority_a_known_project_that_cannot_be_confirmed_is_refused_before_the_units_are_scanned(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	dir := b.project("alpha", "al")
	b.ask("s1", dir)
	b = b.restartBeadWith(t.TempDir(), nil)
	before := b.logged()

	got := b.awaitAnswer(priorityRequest("p1:1", "al-my-fix", dir, 1))

	b.requireRefused(got, 400, "docket cannot confirm that al-my-fix is a bead of "+dir, before)
}

func TestPriority_a_change_for_a_project_known_only_through_work_units_lands_after_the_first_board_read(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	b := startBead(t, sessions)
	blog := b.project("blog", "bl")
	liveSession(t, sessions, blog)
	writeRecord(t, filepath.Join(blog, ".dispatch/bl-1-x/work-status/bl-1"),
		"version: 1\nunit: bl-1\nstanding: working\nproject: "+blog+"\ntitle: Tags\nstep: build\n"+liveRecord)
	change := priorityRequest("p1:1", "bl-1", blog, 1)

	unscanned := b.exec(change)

	b.requireRefused(unscanned, 503, "docket does not know the beads of bl yet", nil)
	b.awaitPrefixes("bl")
	b.requireLands(change)
	require.Equal(t, []string{updateCall(blog, "bl-1", 1)}, b.updates(), "expected bd update run once")
}

func TestPriority_a_bd_failure_is_answered_400_and_the_change_can_be_sent_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		bdStderr   string
		bdStatus   string
		want       string
		wantStderr string
	}{
		{"bd says why", "database is locked\n", "1", "bd could not set al-1's priority: database is locked", ""},
		{"bd warns about permissions before it says why", permissionsWarning + lockedDB, "1", "bd could not set al-1's priority: Error: database is locked", ""},
		{"bd fails with no stderr", "", "1", "bd could not set al-1's priority: bd update --priority 3 -- al-1 failed: exit status 1",
			"bd update --priority 3 -- al-1 in DIR: exit status 1\n"},
		{"bd says a cancel's words and exits other than 1", "Error: context canceled\n", "2", "bd could not set al-1's priority: Error: context canceled", ""},
		{"bd warns with a cancel's words before it says why", "warning: background check: context canceled\nError: al-1: issue not found\n", "1",
			"bd could not set al-1's priority: warning: background check: context canceled", ""},
		{"bd's error repeats a path with a cancel's words", "Error: open /home/o/context canceled/.beads: permission denied\n", "1",
			"bd could not set al-1's priority: Error: open /home/o/context canceled/.beads: permission denied", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			b := startBeadWithStderr(t, "", stderr)
			dir := b.project("alpha", "al")
			b.ask("s1", dir)
			b.awaitPrefixes("al")
			b.write(dir, ".updatestatus", tt.bdStatus)
			b.write(dir, ".updatefail", tt.bdStderr)
			release := b.releaser(".updatefail", dir)
			change := priorityRequest("p1:1", "al-1", dir, 3)
			before := b.logged()

			failed := b.exec(change)
			written, afterFailure := stderr.String(), b.logged()
			release()
			resent := b.exec(change)

			b.requireError(failed, 400, tt.want)
			require.Equal(t, strings.ReplaceAll(tt.wantStderr, "DIR", dir), written, "expected the bd failure on the stderr option")
			require.Equal(t, before, afterFailure, "expected nothing logged for the failed run")
			b.requireJSON(`{}`, resent, 200)
			require.Equal(t, []string{updateCall(dir, "al-1", 3), updateCall(dir, "al-1", 3)}, b.updates(), "expected bd update run again by the resend")
			require.Len(t, b.prioritized(), 1, "expected one bead.prioritized line")
		})
	}
}

// Another line is logged before the resend, so the resend's seq has to come
// from the change's own line.
func TestPriority_a_resent_change_is_answered_as_before_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, bdLimit)
	change := priorityRequest("p1:1", "al-1", dir, 1)
	first := b.changeSeq(change)
	b.ask("s2", dir)
	before := b.logged()

	got := b.exec(change)
	seq := b.changeSeq(change)

	b.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{first, first}, []string{"2", seq}, "expected Docket-Seq of the first reply and of the resend")
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once")
	require.Equal(t, before, b.logged(), "expected nothing logged by the resends")
}

func TestPriority_a_change_resent_after_a_restart_is_answered_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, bdLimit)
	change := priorityRequest("p1:1", "al-1", dir, 1)
	b.given(change)
	b = b.restartBead()
	before := b.logged()

	got := b.exec(change)

	b.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once, before the restart")
	require.Equal(t, before, b.logged(), "expected nothing logged by the resend")
}

func TestPriority_bd_completes_and_the_change_is_logged_when_the_client_has_gone(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	change := priorityRequest("p1:1", "al-1", dir, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := b.newRequest(change, strings.NewReader(change.body)).WithContext(ctx)
	gone := b.sendOn(func() sentReply { return b.roundTrip(req) })
	b.awaitUpdates(1)

	cancel()
	<-gone
	b.neverMoreRuns(1, 300*time.Millisecond, "bd update runs", countUpdates)
	release()

	b.awaitPrioritized(1)
	require.Len(t, b.prioritized(), 1, "expected the change logged although its client had gone")
}

func TestPriority_a_change_resent_while_bd_still_runs_is_applied_once(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	change := priorityRequest("p1:1", "al-1", dir, 1)
	first := b.sendLater(change)
	b.awaitUpdates(1)

	second := b.sendLater(change)
	b.neverMoreRuns(1, 300*time.Millisecond, "bd update runs", countUpdates)
	release()

	b.requireEachJSON(`{}`, []reply{b.received(first), b.received(second)}, 200)
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once")
	require.Len(t, b.prioritized(), 1, "expected one bead.prioritized line")
}

// sendChanges sends n priority changes of the project's beads al-0 and on off
// the test's goroutine.
func (b *beadEnv) sendChanges(n int, dir string) []<-chan sentReply {
	b.t.Helper()
	var changes []<-chan sentReply
	for i := range n {
		changes = append(changes, b.sendLater(priorityRequest(fmt.Sprintf("p1:%d", i), fmt.Sprintf("al-%d", i), dir, 1)))
	}
	return changes
}

func (b *beadEnv) requireEachChanged(changes []<-chan sentReply) {
	b.t.Helper()
	for _, c := range changes {
		b.requireJSON(`{}`, b.received(c), 200)
	}
}

func countUpdatesAndLists(calls []string) int { return countUpdates(calls) + countLists(calls) }

func TestPriority_shares_the_backlogs_limit_of_4_bd_runs_and_not_bd_shows(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.bead(dir, "al-1", "Ship the cart")
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	changes := b.sendChanges(6, dir)
	b.awaitUpdates(4)

	backlog := b.backlogLater()
	b.neverMoreRuns(4, 300*time.Millisecond, "bd update and list runs", countUpdatesAndLists)
	updating, listing := len(b.updates()), len(b.lists())
	panel := b.show("al-1", dir)
	release()

	require.Equal(t, []int{4, 0}, []int{updating, listing}, "expected 4 bd update runs at once and no bd list beside them")
	b.requireBead(wantBead("al-1", "Ship the cart"), panel)
	b.requireEachChanged(changes)
	b.requireJSON(backlogOf(listedProject(dir)), <-backlog, 200)
}

func TestPriority_a_slow_bd_update_does_not_delay_the_board(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	pending := b.sendLater(priorityRequest("p1:1", "al-1", dir, 1))
	b.awaitUpdates(1)

	board := b.within(3*time.Second, "the board, without waiting for bd update", b.tryBoard)
	release()

	require.Equal(t, 200, board.status, "expected the board to answer, got body %s", board.body)
	b.requireJSON(`{}`, b.received(pending), 200)
}

// tellServed wraps a handler to close served when the first priority change has
// been served, however it ends.
func tellServed(served chan struct{}) func(http.Handler) http.Handler {
	once := sync.OnceFunc(func() { close(served) })
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/priority") {
				// Deferred, so that a dropped connection is told too.
				defer once()
			}
			h.ServeHTTP(w, r)
		})
	}
}

func TestPriority_a_change_cut_off_by_the_stop_is_not_logged_and_its_resend_lands_once(t *testing.T) {
	t.Parallel()
	stderr, restarted, served := &syncBuffer{}, &syncBuffer{}, make(chan struct{})
	b := startBeadWithLimit(t, "", stderr, heldBdLimit, tellServed(served))
	dir := b.project("alpha", "al")
	b.ask("s1", dir)
	b.awaitPrefixes("al")
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	change := priorityRequest("p1:1", "al-1", dir, 1)
	cut := b.sendLater(change)
	b.awaitUpdates(1)

	b.stopping()
	b.srv.CloseClientConnections()
	release()
	requireClosed(t, served, "expected the priority change to end")

	require.Error(t, (<-cut).err, "expected the connection dropped with no answer")
	require.Equal(t, []string{updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once before the restart")
	require.Empty(t, b.prioritized(), "expected no bead.prioritized line")
	require.Empty(t, stderr.String(), "expected nothing on stderr")

	b = b.restartBeadWith("", restarted)
	b.requireLands(change)

	require.Equal(t, []string{updateCall(dir, "al-1", 1), updateCall(dir, "al-1", 1)}, b.updates(), "expected bd update run once more, with the same priority")
	require.Len(t, b.prioritized(), 1, "expected one bead.prioritized line")
	require.Empty(t, restarted.String(), "expected nothing on stderr after the restart")
}

func TestPriority_a_change_arriving_after_the_stop_is_not_logged_and_gets_no_answer(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b := startBeadWithStderr(t, "", stderr)
	dir := b.project("alpha", "al")
	b.ask("s1", dir)
	b.awaitPrefixes("al")
	before := b.logged()
	b.stopping()

	got, err := b.tryExec(priorityRequest("p1:1", "al-1", dir, 1))

	require.Error(t, err, "expected the connection dropped with no answer, got %d %q", got.status, got.body)
	require.Equal(t, before, b.logged(), "expected no line for the change")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

// hangUpdates makes each bd update in dir record its process id in the file
// pids and then hang, until release is called. The test's end kills them.
func (b *beadEnv) hangUpdates(dir string) (pids string, release func()) {
	b.t.Helper()
	pids = filepath.Join(dir, ".hungupdates")
	b.write(dir, ".hungupdates", "")
	b.write(dir, ".hangupdate", "")
	b.t.Cleanup(func() { killAll(b.t, pids) })
	// Registered after the kill, so that no bd hangs once it has run.
	return pids, b.releaser(".hangupdate", dir)
}

func (b *beadEnv) requireEachDropped(changes []<-chan sentReply) {
	b.t.Helper()
	for _, c := range changes {
		select {
		case got := <-c:
			require.Error(b.t, got.err, "expected the connection dropped with no answer, got %d %q", got.reply.status, got.reply.body)
		case <-time.After(10 * time.Second):
			require.FailNow(b.t, "expected the change to end within 10 seconds")
		}
	}
}

// 6 changes: 4 have their bd running and 2 wait for a place.
func TestPriority_Close_ends_the_running_updates_starts_none_waiting_and_answers_none(t *testing.T) {
	t.Parallel()
	stderr, restarted := &syncBuffer{}, &syncBuffer{}
	b, dir := alphaWithStderr(t, heldBdLimit, stderr)
	pids, release := b.hangUpdates(dir)
	changes := b.sendChanges(6, dir)
	awaitCount(t, 4, "hung bd updates", func() (int, error) {
		got, err := pidsIn(pids)
		return len(got), err
	})
	b.neverMoreRuns(4, 300*time.Millisecond, "bd update runs", countUpdates)

	b.stopping()
	requireStops(t, b.stop)

	requireGone(t, pids)
	b.requireEachDropped(changes)
	require.Len(t, b.updates(), 4, "expected no bd update started for a waiting change")
	require.Empty(t, b.prioritized(), "expected no bead.prioritized line")
	require.Empty(t, stderr.String(), "expected nothing on stderr")

	release()
	b = b.restartBeadWith("", restarted)
	b.requireLands(priorityRequest("p1:0", "al-0", dir, 1))

	require.Len(t, b.prioritized(), 1, "expected one bead.prioritized line")
	require.Empty(t, restarted.String(), "expected nothing on stderr after the restart")
}

func TestPriority_a_change_waiting_for_its_turn_runs_no_bd_once_the_server_is_stopping(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b, dir := alphaWithStderr(t, heldBdLimit, stderr)
	b.write(dir, ".holdupdate", "")
	release := b.releaser(".holdupdate", dir)
	changes := b.sendChanges(6, dir)
	b.awaitUpdates(4)
	b.neverMoreRuns(4, 300*time.Millisecond, "bd update runs", countUpdates)

	b.stopping()
	release()

	b.requireEachDropped(changes)
	require.Len(t, b.updates(), 4, "expected no bd update started for a waiting change")
	require.Empty(t, b.prioritized(), "expected no bead.prioritized line")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func TestPriority_a_change_arriving_after_Close_runs_no_bd_and_gets_no_answer(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	b, dir := alphaWithStderr(t, bdLimit, stderr)
	before := b.logged()
	requireStops(t, b.stop)

	got, err := b.tryExec(priorityRequest("p1:1", "al-1", dir, 1))

	require.Error(t, err, "expected the connection dropped with no answer, got %d %q", got.status, got.body)
	require.Empty(t, b.updates(), "expected no bd update run")
	require.Equal(t, before, b.logged(), "expected no line for the change")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func TestPriority_a_bd_update_stopped_by_a_signal_is_answered_503_and_the_resend_lands(t *testing.T) {
	t.Parallel()
	// What bd 1.4.0, which catches the signal, leaves on its stderr.
	const canceled = "Error updating al-1: context canceled\n"
	tests := []struct {
		name   string
		signal string
		// caught is what bd writes on catching the signal before it exits 1;
		// with none the signal ends it.
		caught string
	}{
		{"ended by SIGINT", "INT", ""},
		{"ended by SIGTERM", "TERM", ""},
		{"ended by SIGHUP", "HUP", ""},
		{"catches SIGINT", "INT", canceled},
		{"catches SIGTERM", "TERM", canceled},
		{"catches SIGHUP, after a warning", "HUP", "Warning: the database is busy\n" + canceled},
		{"catches SIGTERM, with a summary after the error", "TERM", canceled + "0 of 1 issues updated\n"},
		{"catches SIGINT, with space around the error", "INT", "  Error updating al-1: context canceled \r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			b, dir := alphaWithStderr(t, bdLimit, stderr)
			b.write(dir, ".updatetrap", tt.caught)
			b.write(dir, ".updatesignal", tt.signal)
			release := b.releaser(".updatesignal", dir)
			change := priorityRequest("p1:1", "al-1", dir, 3)
			before := b.logged()

			stopped := b.exec(change)
			written, afterStop := stderr.String(), b.logged()
			release()
			resent := b.exec(change)

			b.requireError(stopped, 503, "bd was stopped before it set al-1's priority")
			require.Empty(t, written, "expected nothing on stderr")
			require.Equal(t, before, afterStop, "expected nothing logged for the stopped run")
			b.requireJSON(`{}`, resent, 200)
			require.Len(t, b.prioritized(), 1, "expected one bead.prioritized line")
		})
	}
}

func TestPriority_a_bd_update_that_outlasts_the_limit_is_answered_400(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, slowBdLimit)
	b.hangUpdates(dir)
	before := b.logged()

	got := b.exec(priorityRequest("p1:1", "al-1", dir, 3))

	b.requireError(got, 400, "bd could not set al-1's priority: bd did not answer in time")
	require.Equal(t, before, b.logged(), "expected nothing logged")
}

// Whether the cause names a core dump depends on the machine.
func TestPriority_a_bd_update_that_crashes_is_answered_400(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, bdLimit)
	b.write(dir, ".updatesignal", "SEGV")
	before := b.logged()

	got := b.exec(priorityRequest("p1:1", "al-1", dir, 3))

	require.Regexp(t, `^bd could not set al-1's priority: bd update --priority 3 -- al-1 failed: signal: segmentation fault( \(core dumped\))?$`,
		b.errorText(got, 400), "expected the crash answered as a failure of bd")
	require.Equal(t, before, b.logged(), "expected nothing logged")
}

func TestPriority_a_log_of_older_and_bead_prioritized_lines_is_replayed(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+
		answeredLine("2", `{"card":"c1","answer":"yes"}`)+
		`{"seq":3,"at":"2026-12-24T10:00:00Z","session":"p1","action":"bead.prioritized","data":{"id":"al-1","project":"/work/shop","priority":0,"change":"p1:5","format":"change"}}`+"\n"+
		answeredLine("4", `{"card":"c2","answer":"yes","change":"p1:6","format":"change"}`))

	e := start(t, path)
	resent := e.changeSeq(priorityRequest("p1:5", "al-1", "/work/shop", 0))
	backlog := e.seqTrip()()

	require.Equal(t, map[string]string{"c1": "answered", "c2": "answered"}, e.statuses(), "expected both cards answered")
	require.Equal(t, "3", resent, "expected the resent change answered from its line")
	require.Equal(t, sentReply{reply: reply{status: 200, body: "4"}}, backlog, "expected the backlog's Docket-Seq, the last replayed line")
}

// seqTrip reads the backlog, safe off the test's goroutine; the reply's body is
// its Docket-Seq header.
func (e *env) seqTrip() func() sentReply {
	e.t.Helper()
	req := e.newRequest(request{method: "GET", path: "/api/backlog"}, http.NoBody)
	return func() sentReply {
		res, err := e.srv.Client().Do(req)
		if err != nil {
			return sentReply{err: err}
		}
		defer func() { _ = res.Body.Close() }()
		_, err = io.Copy(io.Discard, res.Body)
		return sentReply{reply: reply{status: res.StatusCode, body: res.Header.Get("Docket-Seq")}, err: err}
	}
}

// backlogSeq is seqTrip off the test's goroutine.
func (b *beadEnv) backlogSeq() <-chan sentReply {
	b.t.Helper()
	return b.sendOn(b.seqTrip())
}

// A change logged while bd runs may be missing from what bd answered.
func TestBacklog_carries_the_seq_of_the_last_line_logged_before_its_bd_reads_began(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, heldBdLimit)
	b.write(dir, ".holdlist", "")
	release := b.releaser(".holdlist", dir)
	during := b.backlogSeq()
	b.awaitLists(1)

	b.ask("s2", dir)
	release()
	got := []reply{b.received(during), b.received(b.backlogSeq())}

	require.Equal(t, []reply{{status: 200, body: "1"}, {status: 200, body: "2"}}, got, "expected Docket-Seq of the read the line was logged during, and of the next")
}

// A log write that hangs holds the server's lock.
func TestBacklog_carries_its_seq_without_waiting_for_the_servers_lock(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, bdLimit)
	held, free := make(chan struct{}), make(chan struct{})
	b.env.log.fail = true
	b.env.log.onFail = func() {
		close(held)
		<-free
	}
	asked := b.sendLater(asksRequest(okCall(okAsk("Which disk?"))))
	t.Cleanup(func() {
		close(free)
		<-asked
	})
	requireClosed(t, held, "expected the ask of "+dir+" to reach the log")

	got := b.received(b.backlogSeq())

	require.Equal(t, reply{status: 200, body: "1"}, got, "expected the backlog answered with a Docket-Seq while the lock is held")
}
