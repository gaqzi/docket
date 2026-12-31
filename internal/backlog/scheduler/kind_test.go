package scheduler_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
)

// shopBead is an open bead of the type under the parent with the labels, in the
// project /w/shop.
func shopBead(id, kind, parent string, labels ...string) scheduler.Bead {
	return scheduler.Bead{Project: "/w/shop", Bead: backlog.Bead{ID: id, Status: "open", Type: kind, Parent: parent, Labels: labels}}
}

func TestTree_NoRun_says_why_docket_starts_no_run_of_the_kind_of_a_bead(t *testing.T) {
	const ready, define = "ready:dispatch", "ready:define"
	markedEpic := shopBead("al-e", "epic", "", ready)
	epic := shopBead("al-e", "epic", "")
	story := shopBead("al-e.1", "task", "al-e")
	subEpic := shopBead("al-e.2", "epic", "al-e")
	markedSubEpic := shopBead("al-e.2", "epic", "al-e", ready)
	for _, tc := range []struct {
		name string
		bead scheduler.Bead
		rest []scheduler.Bead
		want scheduler.NoRun
	}{
		{name: "a bead with no parent", bead: shopBead("al-1", "task", ""), want: scheduler.RunOfItsKind},
		{name: "an epic with an open story", bead: epic, rest: []scheduler.Bead{story}, want: scheduler.RunOfItsKind},
		{name: "a ready:define epic with nothing under it", bead: shopBead("al-e", "epic", "", define), want: scheduler.RunOfItsKind},
		{name: "an epic with nothing under it", bead: markedEpic, want: scheduler.NothingOpen},
		{name: "an epic with a marked sub-epic", bead: epic, rest: []scheduler.Bead{markedSubEpic}, want: scheduler.TakenBySubEpics},
		{name: "an epic with no marked sub-epic", bead: markedEpic, rest: []scheduler.Bead{subEpic}, want: scheduler.NoMarkedSubEpic},
		{name: "a story of a marked epic", bead: story, rest: []scheduler.Bead{markedEpic}, want: scheduler.GoesWithEpic},
		{name: "a story beside sub-epics", bead: story, rest: []scheduler.Bead{markedEpic, subEpic}, want: scheduler.BesideSubEpics},
		{name: "a story of an unmarked epic", bead: story, rest: []scheduler.Bead{epic}, want: scheduler.EpicUnmarked},
		{name: "a story whose parent is not listed, as a closed one", bead: story, want: scheduler.ParentNoEpic},
		{name: "a story whose parent is not an epic", bead: story, rest: []scheduler.Bead{shopBead("al-e", "task", "", ready)},
			want: scheduler.ParentNoEpic},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := scheduler.TreeOf(append([]scheduler.Bead{tc.bead}, tc.rest...))

			got := tree.NoRun(tc.bead)

			require.Equal(t, tc.want, got, "expected why no run is started of the bead")
		})
	}
}
