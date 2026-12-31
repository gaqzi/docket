package backlog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
)

func status(bead backlog.Listed, status string) backlog.Listed {
	bead.Status = status
	return bead
}

func TestHolding_says_the_standing_of_an_entry(t *testing.T) {
	for _, tc := range []struct {
		name          string
		bead          backlog.Listed
		state, reason string
	}{
		{name: "no label", bead: task("al-1"), state: "stuck", reason: "nothing marks it ready"},
		{name: "the status deferred", bead: status(task("al-1"), "deferred"), state: "put aside", reason: "deferred"},
		{name: "the status deferred and the label awaiting-use", bead: status(labelled(task("al-1"), "awaiting-use"), "deferred"),
			state: "put aside", reason: "deferred"},
		{name: "the label ready:dispatch", bead: labelled(task("al-1"), "ready:dispatch"), state: "waiting", reason: "for a slot"},
		{name: "the label ready:define", bead: labelled(task("al-1"), "ready:define"), state: "waiting", reason: "for a slot"},
		{name: "an epic without a label and with nothing under it", bead: epic(task("al-1")), state: "stuck",
			reason: "needs stories or closing"},
		{name: "the status blocked", bead: status(task("al-1"), "blocked"), state: "stuck", reason: "blocked by hand"},
		{name: "the status hooked", bead: status(task("al-1"), "hooked"), state: "stuck", reason: "blocked by hand"},
		{name: "a marked epic with the status blocked", bead: status(labelled(epic(task("al-1")), "ready:dispatch"), "blocked"),
			state: "stuck", reason: "blocked by hand"},
		{name: "the status in_progress", bead: status(task("al-1"), "in_progress"), state: "running", reason: "in progress"},
		{name: "the label awaiting-use", bead: labelled(task("al-1"), "awaiting-use"), state: "stuck", reason: "awaits your use"},
		{name: "the label awaiting-use and the status in_progress", bead: status(labelled(task("al-1"), "awaiting-use"), "in_progress"),
			state: "stuck", reason: "awaits your use"},
		{name: "an epic with the label awaiting-use", bead: status(labelled(epic(task("al-1")), "awaiting-use"), "blocked"),
			state: "stuck", reason: "blocked by hand"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.bead, task("al-2", "al-1")), false)

			want := entry("al-1", under("al-2", "al-1"))
			want.Standing = backlog.Standing{State: tc.state, Reason: tc.reason}
			require.Equal(t, []backlog.Entry{want}, got, "expected al-1 to be listed with its standing")
		})
	}
}

// looped is an entry whose standing is that it is in a loop with those.
func looped(id, with string, behind ...backlog.Behind) backlog.Entry {
	e := entry(id, behind...)
	e.Standing = backlog.Standing{State: "stuck", Reason: "in a loop with " + with}
	return e
}

func TestHolding_a_bead_of_a_loop_reads_the_standing_of_its_own_before_the_loop(t *testing.T) {
	for _, tc := range []struct {
		name          string
		bead          backlog.Listed
		state, reason string
	}{
		{name: "deferred", bead: status(task("al-1", "al-2"), "deferred"), state: "put aside", reason: "deferred"},
		{name: "awaiting use", bead: labelled(task("al-1", "al-2"), "awaiting-use"), state: "stuck", reason: "awaits your use"},
		{name: "in progress", bead: status(task("al-1", "al-2"), "in_progress"), state: "running", reason: "in progress"},
		{name: "blocked by hand", bead: status(task("al-1", "al-2"), "blocked"), state: "stuck", reason: "in a loop with al-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.bead, task("al-2", "al-1")), false)

			first := entry("al-1", under("al-2", "al-1"))
			first.Standing = backlog.Standing{State: tc.state, Reason: tc.reason}
			require.Equal(t, []backlog.Entry{first, looped("al-2", "al-1", under("al-1", "al-2"))}, got, "expected both beads listed")
		})
	}
}

func TestHolding_lists_every_bead_of_a_loop_with_all_that_waits_for_it(t *testing.T) {
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  []backlog.Entry
	}{
		{name: "two beads that block each other", beads: []backlog.Listed{task("al-1", "al-2"), task("al-2", "al-1")},
			want: []backlog.Entry{looped("al-1", "al-2", under("al-2", "al-1")), looped("al-2", "al-1", under("al-1", "al-2"))}},
		{name: "three beads, each naming the others by id",
			beads: []backlog.Listed{task("al-1", "al-3"), task("al-2", "al-1"), task("al-3", "al-2")},
			want: []backlog.Entry{looped("al-1", "al-2, al-3", under("al-2", "al-1"), under("al-3", "al-2")),
				looped("al-2", "al-1, al-3", under("al-3", "al-2"), under("al-1", "al-3")),
				looped("al-3", "al-1, al-2", under("al-1", "al-3"), under("al-2", "al-1"))}},
		{name: "a loop that waits for a bead and is waited for",
			beads: []backlog.Listed{task("al-0"), task("al-1", "al-0", "al-2"), task("al-2", "al-1"), task("al-3", "al-2")},
			want: []backlog.Entry{entry("al-0", under("al-1", "al-0"), under("al-2", "al-1"), under("al-3", "al-2")),
				looped("al-1", "al-2", under("al-2", "al-1"), under("al-3", "al-2")),
				looped("al-2", "al-1", under("al-1", "al-2"), under("al-3", "al-2"))}},
		{name: "a story that blocks its own epic", beads: []backlog.Listed{epic(task("al-e", "al-e.1")), in("al-e", task("al-e.1"))},
			want: []backlog.Entry{looped("al-e.1", "al-e", under("al-e", "al-e.1"))}},
		{name: "a story that blocks two epics above it",
			beads: []backlog.Listed{epic(task("al-e", "al-s")), in("al-e", epic(task("al-f", "al-s"))), in("al-f", task("al-s"))},
			want:  []backlog.Entry{looped("al-s", "al-e, al-f", under("al-e", "al-s"), under("al-f", "al-s"))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, got, "expected the entries of the beads")
		})
	}
}

// alone is an entry for al-1 with that standing and nothing behind it.
func alone(state, reason string) backlog.Entry {
	e := entry("al-1")
	e.Standing = backlog.Standing{State: state, Reason: reason}
	return e
}

func TestHolding_lists_a_stuck_bead_also_when_nothing_waits_for_it(t *testing.T) {
	for _, tc := range []struct {
		name  string
		beads []backlog.Listed
		want  []backlog.Entry
	}{
		{name: "awaiting use", beads: []backlog.Listed{labelled(task("al-1"), "awaiting-use")},
			want: []backlog.Entry{alone("stuck", "awaits your use")}},
		{name: "blocked by hand, but waiting for a bead", beads: []backlog.Listed{task("al-0"), status(task("al-1", "al-0"), "blocked")},
			want: []backlog.Entry{entry("al-0", under("al-1", "al-0"))}},
		{name: "awaiting use, though waiting for a bead", beads: []backlog.Listed{task("al-0"), labelled(task("al-1", "al-0"), "awaiting-use")},
			want: []backlog.Entry{entry("al-0", under("al-1", "al-0")), alone("stuck", "awaits your use")}},
		{name: "running", beads: []backlog.Listed{status(task("al-1"), "in_progress")}, want: []backlog.Entry{}},
		{name: "put aside", beads: []backlog.Listed{status(task("al-1"), "deferred")}, want: []backlog.Entry{}},
		{name: "an idea", beads: []backlog.Listed{task("al-1")}, want: []backlog.Entry{}},
		{name: "closed", beads: []backlog.Listed{closed(labelled(task("al-1"), "awaiting-use"))}, want: []backlog.Entry{}},
		{name: "a feedback bead blocked by hand", beads: []backlog.Listed{status(labelled(task("al-1"), "feedback"), "blocked")},
			want: []backlog.Entry{}},
		{name: "a ruling bead awaiting use", beads: []backlog.Listed{labelled(labelled(task("al-1"), "ruling"), "awaiting-use")},
			want: []backlog.Entry{}},
		{name: "a stuck bead behind nothing stands last, whatever its priority",
			beads: []backlog.Listed{urgent(labelled(task("al-1"), "awaiting-use"), 0), task("al-2"), task("al-3", "al-2")},
			want:  []backlog.Entry{entry("al-2", under("al-3", "al-2")), alone("stuck", "awaits your use")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := backlog.Holding(shop(tc.beads...), false)

			require.Equal(t, tc.want, got, "expected the entries of the beads")
		})
	}
}
