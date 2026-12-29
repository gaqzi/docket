// Which epics can be started for their children, and what a round does with the
// sub-epics of a feature, with made-up Rex and beads.

package scheduler_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/logline"
)

// under is a bead of /work/shop that is not ready.
func under(parent, id, beadType, status string) scheduler.Bead {
	return scheduler.Bead{Project: "/work/shop", Bead: backlog.Bead{ID: id, Type: beadType, Status: status, Parent: parent}}
}

// ready is b, ready and of the priority.
func ready(priority int, b scheduler.Bead) scheduler.Bead {
	b.Bead.Ready = true
	b.Bead.Priority = priority
	return b
}

// feature is the ready epic al-e, which has no parent.
func feature() scheduler.Bead { return ready(0, under("", "al-e", "epic", "open")) }

// subEpic is a ready epic under al-e and its one story, which is open.
func subEpic(id string, priority int) []scheduler.Bead {
	return []scheduler.Bead{ready(priority, under("al-e", id, "epic", "open")), under(id, id+".1", "story", "open")}
}

// idsOf is the id of each bead.
func idsOf(beads []scheduler.Bead) []string {
	ids := []string{}
	for _, b := range beads {
		ids = append(ids, b.Bead.ID)
	}
	return ids
}

func TestCandidates_takes_an_epic_only_for_open_stories_of_its_own(t *testing.T) {
	story := func(status string) scheduler.Bead { return under("al-e", "al-e.3", "story", status) }
	epic := func(status string) scheduler.Bead { return under("al-e", "al-e.1", "epic", status) }
	inBeta := story("open")
	inBeta.Project = "/work/beta"
	tests := []struct {
		name     string
		children []scheduler.Bead
		want     []string
	}{
		{"an open story that is not ready", []scheduler.Bead{story("open")}, []string{"al-e"}},
		{"a story in progress", []scheduler.Bead{story("in_progress")}, []string{"al-e"}},
		{"a blocked story", []scheduler.Bead{story("blocked")}, []string{"al-e"}},
		{"a hooked story", []scheduler.Bead{story("hooked")}, []string{"al-e"}},
		{"a deferred story", []scheduler.Bead{story("deferred")}, []string{}},
		{"an open story and a deferred epic", []scheduler.Bead{story("open"), epic("deferred")}, []string{"al-e"}},
		{"an open, ready story and an open epic", []scheduler.Bead{ready(0, story("open")), epic("open")}, []string{}},
		{"an open story and a blocked epic", []scheduler.Bead{story("open"), epic("blocked")}, []string{}},
		{"a closed epic", []scheduler.Bead{epic("closed")}, []string{}},
		{"no beads", nil, []string{}},
		{"an open story of another project", []scheduler.Bead{inBeta}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scheduler.Candidates(append([]scheduler.Bead{feature()}, tt.children...))

			require.Equal(t, tt.want, idsOf(got), "expected these candidates of al-e and its children")
		})
	}
}

func TestCandidates_takes_a_sub_epic_at_any_depth_and_no_epic_above_it(t *testing.T) {
	got := scheduler.Candidates([]scheduler.Bead{
		feature(),
		ready(0, under("al-e", "al-e.1", "epic", "open")),
		ready(0, under("al-e.1", "al-e.1.4", "epic", "open")),
		under("al-e.1.4", "al-e.1.4.1", "story", "open"),
	})

	require.Equal(t, []string{"al-e.1.4"}, idsOf(got), "expected only the lowest epic")
}

func TestCandidates_leaves_out_a_sub_epic_that_is_not_ready(t *testing.T) {
	waiting := subEpic("al-e.2", 1)
	waiting[0].Bead.Ready = false

	got := scheduler.Candidates(slices.Concat([]scheduler.Bead{feature()}, waiting, subEpic("al-e.1", 2)))

	require.Equal(t, []string{"al-e.1"}, idsOf(got), "expected only the ready sub-epic")
}

func TestCandidates_takes_a_story_only_without_a_parent_whatever_its_children(t *testing.T) {
	got := scheduler.Candidates([]scheduler.Bead{
		under("", "al-e", "epic", "open"),
		ready(0, under("al-e", "al-e.3", "story", "open")),
		ready(0, under("", "al-9", "story", "open")),
		under("al-9", "al-9.1", "task", "open"),
	})

	require.Equal(t, []string{"al-9"}, idsOf(got), "expected only the story with no parent")
}

// oneSlotRound is startingRound of the beads with one slot free beside the run
// of dk-2.
func (m *madeUp) oneSlotRound(open map[string]string, failures map[string]error, beads ...scheduler.Bead) *scheduler.Round {
	round := m.startingRound(nil, open, failures)
	round.UnsetSlots = 2
	round.Beads = reads(beads...)
	return round
}

// reads is a read of the beads that gives these, in the order of Sort.
func reads(beads ...scheduler.Bead) func(context.Context) []scheduler.Bead {
	scheduler.Sort(beads)
	return func(context.Context) []scheduler.Bead { return beads }
}

// opened is each tab the rounds opened, in order.
func (m *madeUp) opened() []string {
	return slices.DeleteFunc(slices.Clone(m.did), func(did string) bool { return !strings.HasPrefix(did, "opened ") })
}

func TestRound_Run_starts_the_first_sub_epic_or_story_by_priority_then_id(t *testing.T) {
	tests := []struct {
		name  string
		first int
		other []scheduler.Bead
		want  string
	}{
		{"the first id of equal priorities", 1, subEpic("al-e.2", 1), "opened tab-al-e.1"},
		{"a story of a higher priority", 2, []scheduler.Bead{ready(1, under("", "al-9", "story", "open"))}, "opened tab-al-9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round := m.oneSlotRound(nil, nil, slices.Concat(tt.other, subEpic("al-e.1", tt.first), []scheduler.Bead{feature()})...)

			round.Run(t.Context(), minute(10))

			require.Equal(t, []string{tt.want}, m.opened(), "expected one tab")
		})
	}
}

func TestRound_Run_starts_the_next_sub_epic_once_the_one_it_waited_on_has_landed_and_is_closed(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	waiting := subEpic("al-e.2", 1)
	waiting[0].Bead.Ready = false
	round := m.oneSlotRound(nil, nil, slices.Concat([]scheduler.Bead{feature()}, subEpic("al-e.1", 2), waiting)...)
	round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }
	round.Run(t.Context(), minute(10))
	require.NoError(t, m.write("s2", logline.ActionStatus, map[string]string{"project": "/work/shop", "unit": "al-e.1", "standing": "landed"}),
		"expected the unit of al-e.1 to land")
	round.Beads = reads(append(subEpic("al-e.2", 1), feature())...)

	round.Run(t.Context(), minute(11))

	require.Equal(t, []string{"opened tab-al-e.1", "opened tab-al-e.2"}, m.opened(), "expected al-e.2 started after al-e.1")
}

func TestRound_Run_holds_a_sub_epic_back_for_its_own_unit_and_not_for_that_of_the_epic_above(t *testing.T) {
	tests := []struct {
		name  string
		taken string
		want  []string
	}{
		{"its own unit", "al-e.1", nil},
		{"the unit of the epic above", "al-e", []string{"opened tab-al-e.1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.taken = []string{tt.taken}
			round := m.oneSlotRound(nil, nil, append(subEpic("al-e.1", 2), feature())...)

			round.Run(t.Context(), minute(10))

			require.ElementsMatch(t, tt.want, m.opened(), "expected these tabs opened")
		})
	}
}

func TestRound_Run_logs_the_start_of_a_sub_epic_whose_tab_is_open_and_opens_no_second(t *testing.T) {
	for _, isReady := range []bool{true, false} {
		name := map[bool]string{true: "still ready", false: "no longer ready"}[isReady]
		t.Run(name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			beads := append(subEpic("al-e.1", 2), feature())
			beads[0].Bead.Ready = isReady
			round := m.oneSlotRound(map[string]string{"tab-al-e.1": "window:w1"}, nil, beads...)

			round.Run(t.Context(), minute(10))

			require.Equal(t, []string{"looked for tabs by label", "wrote session.started", "wrote scheduler.started"}, m.did,
				"expected both lines and no tab opened")
			require.True(t, m.runs.Scheduled("al-e.1"), "expected the start logged to be that of al-e.1")
		})
	}
}

func TestRound_Run_names_the_sub_epic_held_back_after_a_refused_start(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.oneSlotRound(nil, map[string]error{"tab-al-e.1": errors.New("refused")},
		slices.Concat([]scheduler.Bead{feature()}, subEpic("al-e.1", 1), subEpic("al-e.2", 2))...)
	listed := round.LabelledTabs
	round.LabelledTabs = func(ctx context.Context) (map[string]string, error) {
		if len(m.opened()) > 0 {
			return nil, errors.New("no answer")
		}
		return listed(ctx)
	}

	round.Run(t.Context(), minute(10))

	require.Equal(t, "scheduler cannot start al-e.1: refused\nscheduler cannot start al-e.2: no answer\n",
		m.stderr.String(), "expected the refused start and then the sub-epic held back on stderr")
}
