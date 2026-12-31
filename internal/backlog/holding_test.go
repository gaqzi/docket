package backlog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
)

// task is an open P2 task, titled by its id, that the beads named block.
func task(id string, blockers ...string) backlog.Listed {
	bead := backlog.Listed{ID: id, Title: id, Status: "open", Priority: 2, Type: "task"}
	for _, blocker := range blockers {
		bead.Dependencies = append(bead.Dependencies, backlog.Dependency{On: blocker, Type: "blocks"})
	}
	return bead
}

func closed(bead backlog.Listed) backlog.Listed {
	bead.Status = "closed"
	return bead
}

func depending(bead backlog.Listed, kind, on string) backlog.Listed {
	bead.Dependencies = append(bead.Dependencies, backlog.Dependency{On: on, Type: kind})
	return bead
}

func labelled(bead backlog.Listed, label string) backlog.Listed {
	bead.Labels = append(bead.Labels, label)
	return bead
}

// in puts the bead under its parent.
func in(parent string, bead backlog.Listed) backlog.Listed {
	bead.Parent = parent
	return bead
}

func epic(bead backlog.Listed) backlog.Listed {
	bead.Type = "epic"
	return bead
}

// unmarked is the standing of an open bead without labels that others wait for.
var unmarked = backlog.Standing{State: "stuck", Reason: "nothing marks it ready"}

// entry is an entry of the project /w/shop for an unmarked bead, its beads
// titled by their ids.
func entry(id string, behind ...backlog.Behind) backlog.Entry {
	return backlog.Entry{Project: "/w/shop", ID: id, Title: id, Standing: unmarked, Behind: behind}
}

func under(id, above string) backlog.Behind {
	return backlog.Behind{ID: id, Title: id, Under: above}
}

// shop is the project /w/shop with these beads in bd list, as the server hands
// it over: bd ready lists every one.
func shop(beads ...backlog.Listed) []backlog.Section {
	return shopUnready("", beads...)
}

// shopUnready is shop with one bead that bd ready does not list. The scheduler
// is on, and has started nothing.
func shopUnready(unready string, listed ...backlog.Listed) []backlog.Section {
	beads := backlog.Unclosed(listed)
	for i := range beads {
		beads[i].Ready = beads[i].ID != unready
	}
	sections := []backlog.Section{{Project: "/w/shop", StartAs: "shop", Beads: beads, Listed: backlog.ByID(listed)}}
	(scheduler.Known{}).Fill(sections, scheduler.Tries{})
	// A Known that holds nothing is of a scheduler that is off.
	sections[0].SchedulerOff = false
	return sections
}

func TestHolding_lists_each_bead_that_others_wait_for_and_that_waits_for_none(t *testing.T) {
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  []backlog.Entry
	}{
		{name: "a feedback bead and a ruling bead", want: []backlog.Entry{entry("al-f", under("al-r", "al-f"))},
			beads: []backlog.Listed{labelled(task("al-f"), "feedback"), labelled(task("al-r", "al-f"), "ruling")}},
		{name: "a blocker bd list leaves out", beads: []backlog.Listed{task("al-2", "al-9")}, want: []backlog.Entry{}},
		{name: "a closed blocker", beads: []backlog.Listed{closed(task("al-1")), task("al-2", "al-1")}, want: []backlog.Entry{}},
		{name: "a closed waiter", beads: []backlog.Listed{task("al-1"), closed(task("al-2", "al-1"))}, want: []backlog.Entry{}},
		{name: "a dependency that does not block", want: []backlog.Entry{}, beads: []backlog.Listed{task("al-1"),
			depending(task("al-2"), "parent-child", "al-1"), depending(task("al-3"), "related", "al-1"),
			depending(task("al-4"), "discovered-from", "al-1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, got, "expected the entries of the beads")
		})
	}
}

func TestHolding_an_epics_blocker_holds_what_is_under_it(t *testing.T) {
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  []backlog.Entry
	}{
		{name: "at any depth", want: []backlog.Entry{entry("al-1", under("al-e", "al-1"), under("al-f", "al-1"), under("al-s", "al-1"))},
			beads: []backlog.Listed{task("al-1"), epic(task("al-e", "al-1")), in("al-e", epic(task("al-f"))), in("al-f", task("al-s"))}},
		{name: "not a parent that is no epic", want: []backlog.Entry{entry("al-1", under("al-t", "al-1"))},
			beads: []backlog.Listed{task("al-1"), task("al-t", "al-1"), in("al-t", task("al-s"))}},
		{name: "epics that are each others parents", want: []backlog.Entry{entry("al-1", under("al-e", "al-1"), under("al-f", "al-1"))},
			beads: []backlog.Listed{task("al-1"), in("al-f", epic(task("al-e", "al-1"))), in("al-e", epic(task("al-f")))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, got, "expected the entries of the beads")
		})
	}
}

func urgent(bead backlog.Listed, priority int) backlog.Listed {
	bead.Priority = priority
	return bead
}

func TestHolding_places_each_bead_behind_an_entry_once_under_one_it_waits_for(t *testing.T) {
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  []backlog.Entry
	}{
		{name: "a bead that waits for two beads behind one entry",
			want:  []backlog.Entry{entry("al-1", under("al-2", "al-1"), under("al-3", "al-1"), under("al-4", "al-2"))},
			beads: []backlog.Listed{task("al-1"), task("al-2", "al-1"), task("al-3", "al-1"), task("al-4", "al-3", "al-2")}},
		{name: "the blocker placed earliest, whatever its priority",
			want:  []backlog.Entry{entry("al-1", under("al-2", "al-1"), under("al-4", "al-1"), under("al-3", "al-2"))},
			beads: []backlog.Listed{task("al-1"), task("al-2", "al-1"), urgent(task("al-3", "al-2"), 0), task("al-4", "al-3", "al-1")}},
		{name: "of two placed in one round, the one of the higher priority",
			want:  []backlog.Entry{entry("al-1", under("al-3", "al-1"), under("al-2", "al-1"), under("al-4", "al-3"))},
			beads: []backlog.Listed{task("al-1"), task("al-2", "al-1"), urgent(task("al-3", "al-1"), 1), task("al-4", "al-2", "al-3")}},
		{name: "a story with its own blocker behind the entry stands under that one",
			want:  []backlog.Entry{entry("al-1", under("al-e", "al-1"), under("al-e.1", "al-1"), under("al-e.2", "al-e.1"))},
			beads: []backlog.Listed{task("al-1"), epic(task("al-e", "al-1")), in("al-e", task("al-e.1")), in("al-e", task("al-e.2", "al-e.1"))}},
		{name: "a story with its own blocker elsewhere stands under its epic's",
			want:  []backlog.Entry{entry("al-1", under("al-e", "al-1"), under("al-e.1", "al-1")), entry("al-9", under("al-e.1", "al-9"))},
			beads: []backlog.Listed{task("al-1"), task("al-9"), epic(task("al-e", "al-1")), in("al-e", task("al-e.1", "al-9"))}},
		{name: "stories that block each other, under the epic's blocker placed first of two",
			want: []backlog.Entry{
				entry("al-1", under("al-2", "al-1"), under("al-e", "al-1"), under("al-e.1", "al-1"), under("al-e.2", "al-e.1")),
				looped("al-e.1", "al-e.2", under("al-e.2", "al-e.1")), looped("al-e.2", "al-e.1", under("al-e.1", "al-e.2"))},
			beads: []backlog.Listed{task("al-1"), urgent(task("al-2", "al-1"), 0), epic(task("al-e", "al-1", "al-2")),
				in("al-e", task("al-e.1", "al-e.2")), in("al-e", task("al-e.2", "al-e.1"))}},
		{name: "a story whose own blocker is elsewhere takes its epic's blocker in the first round",
			want: []backlog.Entry{
				entry("al-1", under("al-3", "al-1"), under("al-e", "al-1"), under("al-e.1", "al-1"),
					under("al-4", "al-3"), under("al-6", "al-e.1")),
				entry("al-9", under("al-e.1", "al-9"), under("al-6", "al-e.1"))},
			beads: []backlog.Listed{task("al-1"), task("al-9"), epic(task("al-e", "al-1")), in("al-e", task("al-e.1", "al-9")),
				task("al-3", "al-1"), task("al-4", "al-3"), task("al-6", "al-e.1", "al-4")}},
		{name: "stories that block each other, the first under their epic's blocker",
			want: []backlog.Entry{entry("al-1", under("al-e.2", "al-1"), under("al-e", "al-1"), under("al-e.1", "al-e.2")),
				looped("al-e.2", "al-e.1", under("al-e.1", "al-e.2")), looped("al-e.1", "al-e.2", under("al-e.2", "al-e.1"))},
			beads: []backlog.Listed{task("al-1"), epic(task("al-e", "al-1")),
				in("al-e", task("al-e.1", "al-e.2")), in("al-e", urgent(task("al-e.2", "al-e.1"), 1))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, got, "expected the entries of the beads")
		})
	}
}

func TestHolding_orders_entries_by_the_number_behind_then_priority_id_and_project(t *testing.T) {
	// tied is an entry of the folder with one bead behind it.
	tied := func(folder, id string) backlog.Entry {
		return backlog.Entry{Project: folder, ID: id, Title: id, Standing: unmarked, Behind: []backlog.Behind{under(id+"-w", id)}}
	}
	sections := []backlog.Section{
		{Project: "/w/zoo", Listed: backlog.ByID([]backlog.Listed{task("al-3"), task("al-3-w", "al-3")})},
		{Project: "/w/shop", Listed: backlog.ByID([]backlog.Listed{
			task("al-3"), task("al-3-w", "al-3"),
			task("al-2"), task("al-2-w", "al-2"),
			urgent(task("al-9"), 1), task("al-9-w", "al-9"),
			urgent(task("al-7"), 4), task("al-7-w", "al-7"), task("al-7-x", "al-7"),
		})},
	}

	got := backlog.Holding(sections, false)

	require.Equal(t, []backlog.Entry{
		{Project: "/w/shop", ID: "al-7", Title: "al-7", Standing: unmarked, Behind: []backlog.Behind{under("al-7-w", "al-7"), under("al-7-x", "al-7")}},
		tied("/w/shop", "al-9"), tied("/w/shop", "al-2"), tied("/w/shop", "al-3"), tied("/w/zoo", "al-3"),
	}, got, "expected the entries in their order")
}

// While a project's prefix is looked up, a project may not be read yet.
func TestHolding_is_nil_only_while_a_prefix_is_looked_up_with_no_entry_and_no_error(t *testing.T) {
	chain := shop(task("al-1"), task("al-2", "al-1"))
	chained := []backlog.Entry{entry("al-1", under("al-2", "al-1"))}
	for _, tc := range []struct {
		name     string
		sections []backlog.Section
		looking  bool
		want     []backlog.Entry
	}{
		{name: "looking, nothing held", sections: shop(task("al-1")), looking: true, want: nil},
		{name: "looking, no project read", sections: nil, looking: true, want: nil},
		{name: "looking, an entry", sections: chain, looking: true, want: chained},
		{name: "looking, beads not listed", looking: true, want: []backlog.Entry{},
			sections: []backlog.Section{{Project: "/w/shop", Error: "bd could not list the beads"}}},
		{name: "looking, ready beads not told", looking: true, want: []backlog.Entry{},
			sections: []backlog.Section{{Project: "/w/shop", ReadyError: "bd could not tell which beads are ready"}}},
		{name: "not looking, no project", sections: nil, looking: false, want: []backlog.Entry{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(tc.sections, tc.looking)

			require.Equal(t, tc.want, got, "expected the list, or none")
		})
	}
}
