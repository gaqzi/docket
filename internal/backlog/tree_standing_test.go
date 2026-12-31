package backlog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
)

// lines returns, by id, what the line of each entry says of its standing.
func lines(entries []backlog.Entry) map[string]string {
	said := map[string]string{}
	for _, e := range entries {
		said[e.ID] = ""
		if e.State != "" {
			said[e.ID] = e.State + ": " + e.Reason
		}
	}
	return said
}

func TestHolding_says_where_the_tree_holds_a_bead(t *testing.T) {
	const ready = "ready:dispatch"
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  map[string]string
	}{
		{name: "a ready:define epic with nothing under it", beads: []backlog.Listed{labelled(epic(task("al-e")), "ready:define")},
			want: map[string]string{}},
		{name: "a marked epic with nothing under it", beads: []backlog.Listed{labelled(epic(task("al-e")), ready)},
			want: map[string]string{"al-e": "stuck: needs stories or closing"}},
		{name: "an epic whose only story is deferred",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", status(task("al-e.1"), "deferred"))},
			want:  map[string]string{"al-e": "stuck: everything in it is put aside"}},
		{name: "an epic with a deferred feedback bead and an open ruling bead under it",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", status(labelled(task("al-e.1"), "feedback"), "deferred")),
				in("al-e", labelled(task("al-e.2"), "ruling"))},
			want: map[string]string{"al-e": "stuck: needs stories or closing"}},
		{name: "an epic with a marked sub-epic",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", labelled(epic(task("al-e.1")), ready)), task("al-2", "al-e")},
			want:  map[string]string{"al-e": "waiting: for its sub-epics", "al-e.1": "stuck: needs stories or closing"}},
		{name: "a marked epic with an unmarked sub-epic",
			beads: []backlog.Listed{labelled(epic(task("al-e")), ready), in("al-e", epic(task("al-e.1")))},
			want:  map[string]string{"al-e": "stuck: no marked sub-epic", "al-e.1": "stuck: needs stories or closing"}},
		{name: "an unmarked epic with an unmarked sub-epic, held by no bead",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", epic(task("al-e.1")))},
			want:  map[string]string{"al-e.1": "stuck: needs stories or closing"}},
		{name: "an unmarked epic with an open story that a bead waits for",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", task("al-e.1")), task("al-2", "al-e")},
			want:  map[string]string{"al-e": "stuck: nothing marks it ready"}},
		{name: "a marked story in an unmarked epic",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", labelled(task("al-e.1"), ready))},
			want:  map[string]string{"al-e.1": "stuck: its epic is not marked ready"}},
		{name: "a marked story beside a marked sub-epic",
			beads: []backlog.Listed{labelled(epic(task("al-e")), ready), in("al-e", labelled(epic(task("al-e.1")), ready)),
				in("al-e", labelled(task("al-e.2"), ready))},
			want: map[string]string{"al-e.1": "stuck: needs stories or closing", "al-e.2": "stuck: a story beside sub-epics"}},
		{name: "a marked story whose parent is a task",
			beads: []backlog.Listed{task("al-t"), in("al-t", labelled(task("al-t.1"), ready))},
			want:  map[string]string{"al-t.1": "stuck: its parent is closed or not an epic"}},
		{name: "a story under a marked epic in progress",
			beads: []backlog.Listed{status(labelled(epic(task("al-e")), ready), "in_progress"), in("al-e", task("al-e.1")),
				task("al-2", "al-e.1")},
			want: map[string]string{"al-e.1": "waiting: goes with epic al-e"}},
		{name: "a story blocked by hand under a marked epic in progress",
			beads: []backlog.Listed{status(labelled(epic(task("al-e")), ready), "in_progress"),
				in("al-e", status(task("al-e.1"), "blocked")), task("al-2", "al-e.1")},
			want: map[string]string{"al-e.1": "waiting: goes with epic al-e"}},
		{name: "a marked story under a marked epic docket could start, which has no state of its own",
			beads: []backlog.Listed{labelled(epic(task("al-e")), ready), in("al-e", labelled(task("al-e.1"), ready)),
				task("al-2", "al-e.1")},
			want: map[string]string{"al-e.1": "waiting: goes with epic al-e"}},
		{name: "a marked feedback bead under a marked epic in progress",
			beads: []backlog.Listed{status(labelled(epic(task("al-e")), ready), "in_progress"),
				in("al-e", labelled(labelled(task("al-e.1"), ready), "feedback")), task("al-2", "al-e.1")},
			want: map[string]string{"al-e.1": "waiting: goes with epic al-e"}},
		{name: "an unmarked ruling bead under a marked epic in progress",
			beads: []backlog.Listed{status(labelled(epic(task("al-e")), ready), "in_progress"),
				in("al-e", labelled(task("al-e.1"), "ruling")), task("al-2", "al-e.1")},
			want: map[string]string{"al-e.1": "waiting: goes with epic al-e"}},
		{name: "a marked ruling bead in an unmarked epic",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", labelled(labelled(task("al-e.1"), ready), "ruling")),
				task("al-2", "al-e.1")},
			want: map[string]string{"al-e": "stuck: needs stories or closing", "al-e.1": "stuck: its epic is not marked ready"}},
		{name: "a marked feedback bead beside a marked sub-epic",
			beads: []backlog.Listed{labelled(epic(task("al-e")), ready), in("al-e", labelled(epic(task("al-e.1")), ready)),
				in("al-e", labelled(labelled(task("al-e.2"), ready), "feedback")), task("al-2", "al-e.2")},
			want: map[string]string{"al-e.1": "stuck: needs stories or closing", "al-e.2": "stuck: a story beside sub-epics"}},
		{name: "a marked feedback bead whose parent is a task",
			beads: []backlog.Listed{task("al-t"), in("al-t", labelled(labelled(task("al-t.1"), ready), "feedback")),
				task("al-2", "al-t.1")},
			want: map[string]string{"al-t.1": "stuck: its parent is closed or not an epic"}},
		{name: "a marked feedback epic under an epic, which is no story",
			beads: []backlog.Listed{epic(task("al-e")), in("al-e", labelled(labelled(epic(task("al-e.1")), ready), "feedback")),
				task("al-2", "al-e.1")},
			want: map[string]string{"al-e": "stuck: needs stories or closing", "al-e.1": "stuck: docket never starts it"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, lines(got), "expected the lines of the entries")
		})
	}
}

func TestHolding_says_a_marked_bead_waits_that_bd_ready_does_not_list(t *testing.T) {
	const notListed = "waiting: bd does not call it ready"
	for _, tc := range []struct {
		name  string
		bead  backlog.Listed
		error string
		want  string
	}{
		{name: "marked ready:dispatch", bead: labelled(task("al-1"), "ready:dispatch"), want: notListed},
		{name: "marked ready:define", bead: labelled(task("al-1"), "ready:define"), want: notListed},
		{name: "bd ready failed", bead: labelled(task("al-1"), "ready:dispatch"), error: "bd could not tell which beads are ready"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := shopUnready("al-1", tc.bead, task("al-2", "al-1"))
			sections[0].ReadyError = tc.error

			got := backlog.Holding(sections, false)

			require.Equal(t, map[string]string{"al-1": tc.want}, lines(got), "expected the line of al-1")
		})
	}
}

// The scheduler never sees a bead whose id lacks its project's prefix.
func TestHolding_says_of_a_story_without_the_projects_prefix_what_its_epic_decides(t *testing.T) {
	const ready = "ready:dispatch"
	going := status(labelled(epic(task("al-e")), ready), "in_progress")
	story := in("al-e", labelled(task("zz-1"), ready))
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  map[string]string
	}{
		{name: "a marked epic", beads: []backlog.Listed{going, story, task("al-2", "zz-1")},
			want: map[string]string{"zz-1": "waiting: goes with epic al-e"}},
		{name: "an unmarked epic", beads: []backlog.Listed{epic(task("al-e")), story},
			want: map[string]string{"zz-1": "stuck: its epic is not marked ready"}},
		{name: "a marked epic with a sub-epic",
			beads: []backlog.Listed{going, in("al-e", labelled(epic(task("al-e.1")), ready)), story},
			want:  map[string]string{"al-e.1": "stuck: needs stories or closing", "zz-1": "stuck: a story beside sub-epics"}},
		{name: "a parent that is no epic", beads: []backlog.Listed{task("al-t"), in("al-t", labelled(task("zz-1"), ready))},
			want: map[string]string{"zz-1": "stuck: docket never starts it"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := shop(tc.beads...)
			sections[0].Unsee([]string{"zz-1"})

			got := backlog.Holding(sections, false)

			require.Equal(t, tc.want, lines(got), "expected the lines of the entries")
		})
	}
}
