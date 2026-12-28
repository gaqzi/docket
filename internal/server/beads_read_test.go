// How the server puts internal/backlog to use, seen only in a running server:
// the rules have their tests in that package, but which projects a read hands
// the index, which one owns a shared prefix and whether a project may still get
// its prefix come from the server's known folders, scan and looked-up prefixes,
// a section keeps what bd list gave whatever bd ready then does, and what GET
// /api/beads/{id} and a priority change reply to each of backlog's results is
// the handler's. The stand-in bd is in beads_test.go.

package server_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBacklog_does_not_find_a_report_s_bead_in_a_project_this_read_does_not_show(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, inBead("r1", "al-1")...)
	b := knowing(t, root)
	require.NoError(t, os.RemoveAll(al), "setup: remove the project")
	// The board reads which folders there are; the prefix stays known.
	b.board()

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"al-1","error":"docket does not know its project"}]`, got, "expected the bead of no project the read shows")
	require.Empty(t, b.shows(), "expected bd not asked for the bead")
}

// sharingPrefix is a server whose log holds a report gone into sh-1, with two
// projects of the prefix sh that each list and show that bead, once it has
// looked up both. first is the first of them by path.
func sharingPrefix(t *testing.T) (b *beadEnv, first string) {
	t.Helper()
	root, _ := beadRoot(t, inBead("r1", "sh-1")...)
	b = serveBead(t, root, "", nil, bdLimit)
	// By name, which orders the sections, the second comes first.
	first = b.project("a/zeta", "sh")
	second := b.project("b/alpha", "sh")
	b.write(first, ".list.json", `[{"id":"sh-1","title":"First's bead","status":"open"}]`)
	b.write(second, ".list.json", `[{"id":"sh-1","title":"Second's bead","status":"open"}]`)
	b.bead(first, "sh-1", "First's bead")
	b.bead(second, "sh-1", "Second's bead")
	b.ask("s1", first)
	b.ask("s2", second)
	b.awaitPrefixes("sh")
	b.awaitTitle("sh-1", second, "Second's bead")
	b.awaitTitle("sh-1", "", "First's bead")
	return b, first
}

func TestBacklog_finds_a_report_s_bead_of_a_shared_prefix_in_the_first_project_by_path(t *testing.T) {
	t.Parallel()
	b, _ := sharingPrefix(t)

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"sh-1","title":"First's bead","status":"open"}]`, got, "expected the bead as the first project by path lists it")
}

func TestBacklog_finds_a_report_s_bead_of_a_shared_prefix_in_a_project_this_read_shows(t *testing.T) {
	t.Parallel()
	b, first := sharingPrefix(t)
	require.NoError(t, os.RemoveAll(first), "setup: remove the first project by path")
	// The board reads which folders there are; the prefix stays known.
	b.board()

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"sh-1","title":"Second's bead","status":"open"}]`, got, "expected the bead as the project still there lists it")
}

func TestBacklog_says_a_report_s_bead_is_of_no_project_only_once_the_folders_are_scanned(t *testing.T) {
	t.Parallel()
	root, _ := beadRoot(t, inBead("r1", "zz-1")...)
	b := serveBead(t, root, t.TempDir(), nil, bdLimit)

	before := b.reportBeads()
	// The first board read scans the sessions' folders.
	b.board()
	after := b.reportBeads()

	require.JSONEq(t, `[{"id":"zz-1"}]`, before, "expected no error before the scan")
	require.JSONEq(t, `[{"id":"zz-1","error":"docket does not know its project"}]`, after, "expected the error after the scan")
}

// An id such as -1 is in no outcome docket takes, but a log may hold it.
func TestBacklog_gives_a_report_s_bead_to_no_project_that_has_no_prefix(t *testing.T) {
	t.Parallel()
	root, _ := beadRoot(t, inBead("r1", "-1")...)
	b := serveBead(t, root, "", nil, bdLimit)
	beta := b.project("beta", "")
	b.write(beta, ".prefixfail", "Error: database is locked\n")
	b.ask("s1", beta)
	b.board()
	awaitLookups(b, 1)
	// Answered other than 503 once the second lookup has ended too.
	b.awaitAnswer(priorityRequest("p1:1", "be-1", beta, 1))

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"-1","error":"docket does not know its project"}]`, got, "expected the bead of no project")
}

func TestBacklog_finds_a_report_s_bead_in_the_list_though_bd_ready_fails(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, inBead("r1", "al-1")...)
	b := knowing(t, root)
	b.write(al, ".list.json", `[{"id":"al-1","title":"Fix the login","status":"open"}]`)
	b.write(al, ".readyfail", "Error: database is locked\n")

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"al-1","title":"Fix the login","status":"open"}]`, got, "expected the bead as bd list gave it")
	require.Empty(t, b.shows(), "expected bd not asked for the bead")
}

func TestBeads_answers_what_bd_show_gave_of_a_bead(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id, answer string
		status           int
		want             func(dir string) string
	}{
		{"404 for an empty list", "sh-12", `[]`, 404,
			func(dir string) string {
				return mustJSONString(map[string]string{"error": "sh-12 was not found in " + dir})
			}},
		{"502 for text that is no list", "sh-12", `not JSON`, 502,
			func(string) string { return `{"error":"bd answered with something that is not a bead list"}` }},
		{"the first entry though its id is another", "sh-1", `[{"id":"sh-12","title":"Ship the cart","status":"open"}]`, 200,
			func(string) string { return `{"id":"sh-12","title":"Ship the cart","status":"open","labels":[]}` }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, "")
			shop := b.project("shop", "sh")
			b.write(shop, tt.id+".json", tt.answer)
			b.ask("s1", shop)
			b.awaitPrefixes("sh")

			got := b.show(tt.id, shop)

			b.requireJSON(tt.want(shop), got, tt.status)
		})
	}
}

func TestPriority_a_value_that_is_no_whole_number_as_written_is_refused_and_runs_no_bd(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body string
	}{
		{"null", `{"priority":null}`},
		{"a whole number with a fraction", `{"priority":2.0}`},
		{"an exponent", `{"priority":1e0}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b, _ := alpha(t, bdLimit)
			r := priorityRequest("p1:1", "al-1", "", 1)
			r.body = tt.body
			before := b.logged()

			got := b.exec(r)

			b.requireRefused(got, 400, "priority must be 0 to 4", before)
		})
	}
}
