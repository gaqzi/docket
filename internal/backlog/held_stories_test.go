package backlog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
)

// markedEpic is a marked epic al-e with that status, titled by its id.
func markedEpic(as string, blockers ...string) backlog.Listed {
	return status(labelled(epic(task("al-e", blockers...)), "ready:dispatch"), as)
}

// story is the story of al-e with that id, which the beads named block.
func story(id string, blockers ...string) backlog.Listed {
	return in("al-e", task(id, blockers...))
}

func TestHolding_the_stories_of_a_marked_epic_that_does_not_move_wait_for_it(t *testing.T) {
	stuck := backlog.Standing{State: "stuck", Reason: "blocked by hand"}
	held := func(standing backlog.Standing, behind ...backlog.Behind) []backlog.Entry {
		e := entry("al-e", behind...)
		e.Standing = standing
		return []backlog.Entry{e}
	}
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  []backlog.Entry
	}{
		{name: "blocked by hand, a story under the story it waits for",
			beads: []backlog.Listed{markedEpic("blocked"), story("al-e.1"), story("al-e.2", "al-e.1")},
			want:  held(stuck, under("al-e.1", "al-e"), under("al-e.2", "al-e.1"))},
		{name: "put aside", beads: []backlog.Listed{markedEpic("deferred"), story("al-e.1")},
			want: held(backlog.Standing{State: "put aside", Reason: "deferred"}, under("al-e.1", "al-e"))},
		{name: "a feedback bead under it, marked or not, but not a story a rule of its own fits",
			beads: []backlog.Listed{markedEpic("blocked"), labelled(story("al-e.1"), "awaiting-use"), story("al-e.2"),
				labelled(story("al-e.3"), "feedback")},
			want: append(held(stuck, under("al-e.2", "al-e"), under("al-e.3", "al-e")), backlog.Entry{Project: "/w/shop", ID: "al-e.1", Title: "al-e.1",
				State: "stuck", Reason: "awaits your use", Behind: nil})},
		{name: "a marked feedback bead under it, but not a closed one",
			beads: []backlog.Listed{markedEpic("blocked"), labelled(labelled(story("al-e.1"), "ready:dispatch"), "feedback"),
				closed(labelled(labelled(story("al-e.2"), "ready:dispatch"), "feedback"))},
			want: held(stuck, under("al-e.1", "al-e"))},
		{name: "not while the epic waits for a bead, though blocked by hand too",
			beads: []backlog.Listed{task("al-1"), markedEpic("blocked", "al-1"), story("al-e.1")},
			want:  []backlog.Entry{entry("al-1", under("al-e", "al-1"), under("al-e.1", "al-1"))}},
		{name: "not under an epic with open sub-epics",
			beads: []backlog.Listed{markedEpic("blocked"), in("al-e", labelled(epic(task("al-e.1")), "ready:define")), story("al-e.2"),
				task("al-2", "al-e.2")},
			want: append([]backlog.Entry{entry("al-e.2", under("al-2", "al-e.2"))}, held(stuck)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, got, "expected the entries of the beads")
		})
	}
}
