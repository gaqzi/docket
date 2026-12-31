// The list of what holds the backlog back, as GET /api/backlog replies it: here
// are the story's examples of who waits for whom and of when the list is left
// out. How the rows behind an entry are placed and ordered is in
// internal/backlog/holding_test.go.

package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// openBead is bd's entry of an open task that the beads named block.
func openBead(id string, blockers ...string) string {
	deps := make([]string, len(blockers))
	for i, blocker := range blockers {
		deps[i] = fmt.Sprintf(`{"issue_id":%q,"depends_on_id":%q,"type":"blocks"}`, id, blocker)
	}
	return fmt.Sprintf(`{"id":%q,"title":"Bead %s","status":"open","priority":2,"issue_type":"task","dependencies":[%s]}`,
		id, id, strings.Join(deps, ","))
}

// repliedOpenBead is the reply's bead of an openBead.
func repliedOpenBead(id string) string {
	return fmt.Sprintf(`{"id":%q,"title":"Bead %s","status":"open","priority":2,"type":"task","labels":[],"ready":false}`, id, id)
}

// holdingOf is the reply of one project's beads and the list of what holds them
// back.
func holdingOf(project, holding string) string {
	return fmt.Sprintf(`{"projects":[%s],"reportBeads":[],"holding":%s}`, project, holding)
}

func TestBacklog_the_end_of_a_chain_is_listed_with_all_that_waits_behind_it(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", "["+openBead("al-1")+","+openBead("al-2", "al-1")+","+openBead("al-3", "al-2")+"]")
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	b.requireJSON(holdingOf(
		projectWith(alpha, repliedOpenBead("al-1"), repliedOpenBead("al-2"), repliedOpenBead("al-3")),
		fmt.Sprintf(`[{"project":%q,"id":"al-1","title":"Bead al-1","state":"stuck","reason":"nothing marks it ready","behind":[
			{"id":"al-2","title":"Bead al-2","under":"al-1"},
			{"id":"al-3","title":"Bead al-3","under":"al-2"}]}]`, alpha),
	), got, 200)
}

func TestBacklog_a_blocked_epics_stories_wait_behind_its_blocker(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", `[`+openBead("al-1")+`,
		{"id":"al-e","title":"Bead al-e","status":"open","priority":2,"issue_type":"epic","dependencies":[{"issue_id":"al-e","depends_on_id":"al-1","type":"blocks"}]},
		{"id":"al-e.1","title":"Bead al-e.1","status":"open","priority":2,"issue_type":"task","parent":"al-e","dependencies":[{"issue_id":"al-e.1","depends_on_id":"al-e","type":"parent-child"}]},`+
		openBead("al-2", "al-e.1")+`]`)
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	require.JSONEq(t, fmt.Sprintf(`[{"project":%q,"id":"al-1","title":"Bead al-1","state":"stuck","reason":"nothing marks it ready","behind":[
		{"id":"al-e","title":"Bead al-e","under":"al-1"},
		{"id":"al-e.1","title":"Bead al-e.1","under":"al-1"},
		{"id":"al-2","title":"Bead al-2","under":"al-e.1"}]}]`, alpha), b.field("holding", got), "expected al-1 to hold the epic, its story and what waits for that")
}

func TestBacklog_a_marked_feedback_bead_with_no_epic_is_never_started(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", `[{"id":"al-1","title":"Bead al-1","status":"open","priority":2,"issue_type":"task","labels":["ready:dispatch","feedback"]},`+
		openBead("al-2", "al-1")+`]`)
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	require.JSONEq(t, fmt.Sprintf(`[{"project":%q,"id":"al-1","title":"Bead al-1","state":"stuck","reason":"docket never starts it",`+
		`"behind":[{"id":"al-2","title":"Bead al-2","under":"al-1"}]}]`, alpha),
		b.field("holding", got), "expected al-1 to be listed as never started")
}

func TestBacklog_a_stuck_bead_that_nothing_waits_for_is_listed_with_none_behind(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	b.write(alpha, ".list.json", `[{"id":"al-1","title":"Bead al-1","status":"open","priority":2,"issue_type":"task","labels":["awaiting-use"]}]`)
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	require.JSONEq(t, fmt.Sprintf(`[{"project":%q,"id":"al-1","title":"Bead al-1","state":"stuck","reason":"awaits your use","behind":[]}]`, alpha),
		b.field("holding", got), "expected al-1 to be listed with nothing behind it")
}

func TestBacklog_the_stories_of_a_stuck_marked_epic_wait_behind_it(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	alpha := b.project("alpha", "al")
	story := func(id, more string) string {
		return fmt.Sprintf(`{"id":%q,"title":"Bead %s","status":"open","priority":2,"issue_type":"task","parent":"al-e"%s}`, id, id, more)
	}
	b.write(alpha, ".list.json", `[{"id":"al-e","title":"Bead al-e","status":"blocked","priority":2,"issue_type":"epic","labels":["ready:dispatch"]},`+
		story("al-e.1", "")+","+story("al-e.2", `,"dependencies":[{"issue_id":"al-e.2","depends_on_id":"al-e.1","type":"blocks"}]`)+`]`)
	b.ask("s1", alpha)
	b.awaitPrefixes("al")

	got := b.backlog()

	require.JSONEq(t, fmt.Sprintf(`[{"project":%q,"id":"al-e","title":"Bead al-e","state":"stuck","reason":"blocked by hand","behind":[
		{"id":"al-e.1","title":"Bead al-e.1","under":"al-e"},
		{"id":"al-e.2","title":"Bead al-e.2","under":"al-e.1"}]}]`, alpha), b.field("holding", got), "expected al-e to hold its stories")
}
