// What GET /api/backlog shows of a failed bd run and of a failed prefix
// lookup, and when the lookup is run a second time. The black-box pair of the
// backlog is in backlog_test.go and the stand-in bd in beads_test.go.

package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	lockedDB   = "Error: database is locked\nsecond line\n"
	noDatabase = "Error: no beads database found\nHint: run bd init\n"
	// bd 1.4.0 writes this first on every call where .beads is not 0700.
	permissionsWarning = "Warning: /w/alpha/.beads has permissions 0755 (recommended: 0700). Run: chmod 700 /w/alpha/.beads\n"
)

// failedProject is the reply's entry of a project with no beads and the error.
func failedProject(dir, reason string) string {
	quoted := mustJSONString("bd could not list the beads: " + reason)
	return fmt.Sprintf(`{"project":%q,"name":%q,"beads":[],"error":%s}`, dir, filepath.Base(dir), quoted)
}

func TestBacklog_runs_a_failed_prefix_lookup_a_second_time_and_shows_the_failure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		file   string
		stderr string
		want   string
		limit  time.Duration
	}{
		{"bd fails", ".prefixfail", lockedDB, "Error: database is locked", bdLimit},
		{"bd fails with no stderr", ".prefixfail", "", "bd config get issue_prefix failed: exit status 1", bdLimit},
		{"bd does not answer", ".slowprefix", "", "bd did not answer in time", slowBdLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBeadWithLimit(t, "", nil, tt.limit)
			dir := b.project("beta", "")
			b.write(dir, tt.file, tt.stderr)
			b.ask("s1", dir)

			b.awaitBacklog(backlogOf(failedProject(dir, tt.want)))

			awaitLookups(b, 2)
			b.neverMoreLookups(2, 100*time.Millisecond, nil)
		})
	}
}

// A priority change is answered 503 while the project's lookup runs, so its
// other answer says the lookup has ended.
func TestBacklog_runs_a_prefix_lookup_that_has_not_failed_only_once_and_shows_no_failure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files map[string]string
	}{
		{"no beads database", map[string]string{".prefixfail": noDatabase}},
		{"no prefix set", nil},
		{"an unusable prefix", map[string]string{".prefix": "a b\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, "")
			dir := b.project("beta", "")
			b.writeAll(dir, tt.files)
			b.ask("s1", dir)
			b.board()
			awaitLookups(b, 1)
			ended := b.awaitAnswer(priorityRequest("p1:1", "be-1", dir, 1))

			got := b.backlog()

			b.requireError(ended, 400, "docket cannot confirm that be-1 is a bead of "+dir)
			b.requireJSON(`{"projects":[],"reportBeads":[],"holding":[]}`, got, 200)
			b.neverMoreLookups(1, 100*time.Millisecond, nil)
		})
	}
}

func (b *beadEnv) writeAll(dir string, files map[string]string) {
	b.t.Helper()
	for name, content := range files {
		b.write(dir, name, content)
	}
}

func TestBacklog_runs_the_lookup_of_a_project_with_a_prefix_once(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	dir := b.project("beta", "be")
	b.ask("s1", dir)
	b.awaitPrefixes("be")

	got := b.backlog()

	b.requireJSON(backlogOf(listedProject(dir)), got, 200)
	b.neverMoreLookups(1, 100*time.Millisecond, nil)
}

func TestBacklog_shows_that_bd_could_not_be_started_for_a_lookup(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	dir := b.project("beta", "")
	b.ask("s1", dir)
	require.NoError(t, os.Remove(filepath.Join(b.root, "bd")), "setup: remove the stand-in bd")

	b.awaitBacklog(backlogOf(failedProject(dir, "bd config get issue_prefix failed: bd could not be started")))
}

// The first lookup fails and holds the second one until it is released.
func TestBacklog_shows_the_first_failure_while_the_second_lookup_runs_and_starts_no_third(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		file     string
		content  string
		want     func(dir string) string
		prefixes []string
	}{
		{"the retry succeeds", ".prefix", "be\n",
			func(dir string) string { return backlogOf(listedProject(dir)) }, []string{"be"}},
		{"the retry fails too", ".prefixfail", "Error: disk is full\n",
			func(dir string) string {
				return backlogOf(failedProject(dir, "Error: disk is full; restart docket to try again"))
			}, []string{}},
		{"the retry finds no beads database", ".prefixfail", noDatabase,
			func(string) string { return backlogOf() }, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBeadWithLimit(t, "", nil, heldBdLimit)
			dir := b.project("beta", "")
			b.write(dir, ".prefixfailonce", lockedDB)
			release := b.releaser(".holdprefix", dir)
			b.ask("s1", dir)
			first := backlogOf(failedProject(dir, "Error: database is locked"))
			b.awaitBacklog(first)
			awaitLookups(b, 2)
			b.write(dir, tt.file, tt.content)

			during := b.backlog()
			release()
			b.awaitBacklog(tt.want(dir))
			after := b.backlog()

			b.requireJSON(first, during, 200)
			b.requireJSON(tt.want(dir), after, 200)
			require.Equal(t, tt.prefixes, b.prefixes(), "expected the prefixes after the retry")
			b.neverMoreLookups(2, 200*time.Millisecond, nil)
		})
	}
}

func TestBacklog_shows_a_failed_bd_run_on_its_project(t *testing.T) {
	t.Parallel()
	const (
		listed     = `[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"issue_type":"bug","labels":["ready:dispatch"]}]`
		unmarked   = `"beads":[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"bug","labels":["ready:dispatch"],"ready":false}]`
		noList     = `"beads":[],"error":"bd could not list the beads: `
		noReady    = unmarked + `,"readyError":"bd could not tell which beads are ready: `
		notAList   = "bd answered with something that is not a bead list"
		tooLate    = "bd did not answer in time"
		listFailed = "bd list --json --limit 0 failed: exit status 1"
		readyFail  = "bd ready --json --limit 0 failed: exit status 1"
	)
	tests := []struct {
		name      string
		file      string
		content   string
		want      string
		readyRuns int
		limit     time.Duration
	}{
		{"bd list does not answer", ".listslow", "", noList + tooLate + `"`, 0, slowBdLimit},
		{"bd list gives no bead list", ".list.json", "oops", noList + notAList + `"`, 0, bdLimit},
		{"bd list fails with no stderr", ".listfail", "", noList + listFailed + `"`, 0, bdLimit},
		{"bd list warns about permissions before it says why", ".listfail", permissionsWarning + lockedDB, noList + `Error: database is locked"`, 0, bdLimit},
		{"bd ready fails", ".readyfail", lockedDB, noReady + `Error: database is locked"`, 1, bdLimit},
		{"bd ready does not answer", ".readyslow", "", noReady + tooLate + `"`, 1, slowBdLimit},
		{"bd ready gives no bead list", ".ready.json", "oops", noReady + notAList + `"`, 1, bdLimit},
		{"bd ready fails with no stderr", ".readyfail", "", noReady + readyFail + `"`, 1, bdLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBeadWithLimit(t, "", nil, tt.limit)
			dir := b.project("alpha", "al")
			b.write(dir, ".list.json", listed)
			b.write(dir, tt.file, tt.content)
			b.ask("s1", dir)
			b.awaitPrefixes("al")

			got := b.backlog()

			b.requireJSON(backlogOf(fmt.Sprintf(`{"project":%q,"name":"alpha",%s}`, dir, tt.want)), got, 200)
			require.Len(t, b.readies(), tt.readyRuns, "expected bd ready run only after a bd list that answered")
		})
	}
}

func TestBacklog_lists_the_beads_when_a_title_from_bd_is_not_valid_utf8(t *testing.T) {
	t.Parallel()
	const titled = "[{\"id\":\"al-1\",\"title\":\"Fix the log\xffn\",\"status\":\"open\",\"priority\":1,\"issue_type\":\"bug\",\"labels\":[\"ready:dispatch\"]}]"
	b := startBead(t, "")
	dir := b.project("alpha", "al")
	b.write(dir, ".list.json", titled)
	b.write(dir, ".ready.json", titled)
	b.ask("s1", dir)
	b.awaitPrefixes("al")

	got := b.backlog()

	b.requireJSON(backlogOf(projectWith(dir, `{"id":"al-1","title":"Fix the log\ufffdn","status":"open","priority":1,"type":"bug","labels":["ready:dispatch"],"ready":true}`)), got, 200)
}

// The four slots are held by bd updates whose output stays open a second past
// their kill, longer than the backlog's bd list waits.
func TestBacklog_shows_a_run_that_gets_no_slot_as_late(t *testing.T) {
	t.Parallel()
	b, dir := alpha(t, slowBdLimit)
	b.write(dir, ".holders", "")
	t.Cleanup(func() { killAll(t, filepath.Join(dir, ".holders")) })
	b.write(dir, ".slowupdate", "")
	b.sendChanges(4, dir)
	b.awaitUpdates(4)

	got := b.backlog()

	b.requireJSON(backlogOf(failedProject(dir, "bd did not answer in time")), got, 200)
}

func TestBacklog_shows_a_failed_prefix_lookup_until_the_retry_it_starts_succeeds(t *testing.T) {
	t.Parallel()
	b := startBeadWithLimit(t, "", nil, heldBdLimit)
	beta := b.project("beta", "be")
	b.write(beta, ".prefixfailonce", lockedDB)
	b.write(beta, ".list.json", `[{"id":"be-1","title":"Ship it","status":"open","priority":2,"issue_type":"task","labels":[]}]`)
	release := b.releaser(".holdprefix", beta)
	gamma := b.project("gamma", "ga")
	plain := b.project("plain", "")
	bare := b.project("bare", "")
	b.write(bare, ".prefixfail", noDatabase)
	b.ask("s1", gamma)
	b.ask("s2", plain)
	b.ask("s3", beta)
	b.ask("s4", bare)
	healthy := listedProject(gamma)

	b.awaitBacklog(backlogOf(failedProject(beta, "Error: database is locked"), healthy))
	awaitLookups(b, 5)
	release()

	b.awaitBacklog(backlogOf(projectWith(beta, `{"id":"be-1","title":"Ship it","status":"open","priority":2,"type":"task","labels":[],"ready":false}`), healthy))
}
