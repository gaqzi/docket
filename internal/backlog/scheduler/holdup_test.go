// What a round finds to keep the free slots empty, with made-up Rex and beads.

package scheduler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/logline"
)

// marked is b with the label that marks it ready too.
func marked(b scheduler.Bead) scheduler.Bead {
	b.Bead.Labels = append([]string{"ready:dispatch"}, b.Bead.Labels...)
	return b
}

// story is a marked open story of /work/shop with no parent, which bd ready
// does not list.
func story(id string) scheduler.Bead {
	return marked(under("", id, "story", "open"))
}

// holdupOf is what the board shows to keep the free slots empty.
func holdupOf(round *scheduler.Round) (holdup *scheduler.Holdup) {
	round.Look(func(held scheduler.Held) { holdup = round.ShownHoldup(held) })
	return holdup
}

// found is a Holdup of the tally, with no project that cannot be read.
func found(tally scheduler.Tally) *scheduler.Holdup {
	if tally.Unreadable == nil {
		tally.Unreadable = []string{}
	}
	return &scheduler.Holdup{Tally: &tally}
}

// startedAndEnded starts and ends a run of each bead.
func (m *madeUp) startedAndEnded(beads ...string) {
	m.t.Helper()
	for _, bead := range beads {
		m.apply(runStarted(m.set.Seq()+1, bead, "tab-"+bead, "s1"))
		m.apply(runEnded(m.set.Seq()+1, bead, "tab gone"))
	}
}

func TestRound_ShownHoldup_counts_each_marked_bead_once_under_why_it_takes_no_slot(t *testing.T) {
	tests := []struct {
		name    string
		beads   []scheduler.Bead
		taken   []string
		started []string
		want    scheduler.Tally
	}{
		{"one bd ready does not list", []scheduler.Bead{story("al-1")}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"one the round did not get to", []scheduler.Bead{ready(0, story("al-1"))}, nil, nil, scheduler.Tally{Startable: 1}},
		{"one bd ready lists, worked on by a unit", []scheduler.Bead{ready(0, story("al-1"))}, []string{"al-1"}, nil, scheduler.Tally{WorkedOn: 1}},
		{"one in progress", []scheduler.Bead{marked(under("", "al-1", "story", "in_progress"))}, nil, nil, scheduler.Tally{WorkedOn: 1}},
		{"one blocked", []scheduler.Bead{marked(under("", "al-1", "story", "blocked"))}, nil, nil, scheduler.Tally{OnHold: 1}},
		{"two blocked and two the round did not get to", []scheduler.Bead{marked(under("", "al-1", "story", "blocked")), marked(under("", "al-2", "story", "blocked")), ready(0, story("al-3")), ready(0, story("al-4"))}, nil, nil, scheduler.Tally{OnHold: 2, Startable: 2}},
		{"one deferred", []scheduler.Bead{marked(under("", "al-1", "story", "deferred"))}, nil, nil, scheduler.Tally{OnHold: 1}},
		{"one hooked", []scheduler.Bead{marked(under("", "al-1", "story", "hooked"))}, nil, nil, scheduler.Tally{OnHold: 1}},
		{"one with an unfinished run", []scheduler.Bead{marked(under("", "dk-2", "story", "in_progress"))}, nil, nil, scheduler.Tally{}},
		{"one not marked", []scheduler.Bead{under("", "al-1", "story", "open")}, nil, nil, scheduler.Tally{}},
		{"one started before and now blocked", []scheduler.Bead{marked(under("", "al-1", "story", "blocked"))}, nil, []string{"al-1"}, scheduler.Tally{StartedBefore: 1}},
		{"one started before and worked on", []scheduler.Bead{story("al-1")}, []string{"al-1"}, []string{"al-1"}, scheduler.Tally{WorkedOn: 1}},
		{"an epic with an open story", []scheduler.Bead{marked(under("", "al-1", "epic", "open")), under("al-1", "al-1.1", "story", "open")}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"an epic with no open child", []scheduler.Bead{marked(under("", "al-1", "epic", "open"))}, nil, nil, scheduler.Tally{EmptyEpic: 1}},
		{"an epic over an open epic", []scheduler.Bead{marked(under("", "al-1", "epic", "open")), under("al-1", "al-1.1", "epic", "open")}, nil, nil, scheduler.Tally{NoMarkedSubEpic: 1}},
		{"a story in a marked epic", []scheduler.Bead{marked(under("", "al-1", "epic", "open")), marked(under("al-1", "al-1.1", "story", "open"))}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"a sub-epic that waits, and not its story", []scheduler.Bead{under("", "al-e", "epic", "open"), marked(under("al-e", "al-e.2", "epic", "open")), marked(under("al-e.2", "al-e.2.1", "story", "open"))}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"one for its stories that bd ready does not list", []scheduler.Bead{stillLabelled(under("", "al-1", "story", "open"))}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"one that awaits its stories and the round did not get to", []scheduler.Bead{awaiting(0, under("", "al-1", "story", "open"))}, nil, nil, scheduler.Tally{Startable: 1}},
		{"an epic for its stories with nothing open in it, also marked ready", []scheduler.Bead{marked(stillLabelled(under("", "al-1", "epic", "open")))}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"a sub-epic for its stories", []scheduler.Bead{under("", "al-1", "epic", "open"), stillLabelled(under("al-1", "al-1.1", "epic", "open"))}, nil, nil, scheduler.Tally{Waiting: 1}},
		{"an epic over an open epic, for its stories", []scheduler.Bead{stillLabelled(under("", "al-1", "epic", "open")), under("al-1", "al-1.1", "epic", "open")}, nil, nil, scheduler.Tally{NoMarkedSubEpic: 1}},
		{"a story in an epic, for its stories", []scheduler.Bead{under("", "al-1", "epic", "open"), stillLabelled(under("al-1", "al-1.1", "story", "open"))}, nil, nil, scheduler.Tally{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.startedAndEnded(tt.started...)
			m.taken = tt.taken
			round := m.startingRound(nil, nil, nil)
			round.Beads = reads(tt.beads...)
			// The run of dk-2 takes it, so that the round starts nothing.
			round.UnsetSlots = 1

			round.Run(t.Context(), minute(10))

			require.Equal(t, found(tt.want), holdupOf(round), "expected these counts")
		})
	}
}

func TestRound_ShownHoldup_counts_a_marked_open_story_nobody_works_on_as_in_an_unmarked_epic(t *testing.T) {
	epic := func() scheduler.Bead { return under("", "al-h", "epic", "open") }
	child := func(beadType, status string) scheduler.Bead { return marked(under("al-h", "al-h.1", beadType, status)) }
	inBeta := epic()
	inBeta.Project = "/work/beta"
	tests := []struct {
		name  string
		beads []scheduler.Bead
		taken []string
		want  scheduler.Tally
	}{
		{"an open story", []scheduler.Bead{epic(), child("story", "open")}, nil, scheduler.Tally{InUnmarkedEpic: 1}},
		{"two open stories", []scheduler.Bead{epic(), child("story", "open"), marked(under("al-h", "al-h.2", "story", "open"))}, nil, scheduler.Tally{InUnmarkedEpic: 2}},
		{"a story bd ready lists", []scheduler.Bead{epic(), ready(0, child("story", "open"))}, nil, scheduler.Tally{InUnmarkedEpic: 1}},
		{"a story not marked", []scheduler.Bead{epic(), under("al-h", "al-h.1", "story", "open")}, nil, scheduler.Tally{}},
		{"a story in progress", []scheduler.Bead{epic(), child("story", "in_progress")}, nil, scheduler.Tally{}},
		{"a story worked on by a unit", []scheduler.Bead{epic(), child("story", "open")}, []string{"al-h.1"}, scheduler.Tally{}},
		{"a story of a marked epic", []scheduler.Bead{marked(epic()), child("story", "open")}, nil, scheduler.Tally{Waiting: 1}},
		{"a story of an epic marked for its stories", []scheduler.Bead{stillLabelled(epic()), child("story", "open")}, nil, scheduler.Tally{Waiting: 1}},
		{"a story whose parent was not read", []scheduler.Bead{child("story", "open")}, nil, scheduler.Tally{}},
		{"a story whose parent is in another project", []scheduler.Bead{inBeta, child("story", "open")}, nil, scheduler.Tally{}},
		{"a story whose parent is no epic", []scheduler.Bead{under("", "al-h", "story", "open"), child("story", "open")}, nil, scheduler.Tally{}},
		{"an epic under an unmarked epic", []scheduler.Bead{epic(), child("epic", "open")}, nil, scheduler.Tally{EmptyEpic: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.taken = tt.taken
			round := m.startingRound(nil, nil, nil)
			round.Beads = reads(tt.beads...)

			round.Run(t.Context(), minute(10))

			require.Equal(t, found(tt.want), holdupOf(round), "expected these counts")
		})
	}
}

func TestRound_ShownHoldup_counts_a_bead_as_started_before_once_its_stories_were(t *testing.T) {
	tests := []struct {
		name string
		bead scheduler.Bead
	}{
		{"one that awaits them again, also marked ready", marked(awaiting(0, under("", "al-1", "story", "open")))},
		{"one bd ready does not list", stillLabelled(under("", "al-1", "story", "open"))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.apply(storiesStarted(m.set.Seq()+1, "al-1", "stories-al-1", "s1"), runEnded(m.set.Seq()+2, "al-1", "tab gone"))
			round := m.startingRound(nil, nil, nil)
			round.Beads = reads(tt.bead)

			round.Run(t.Context(), minute(10))

			require.Equal(t, found(scheduler.Tally{StartedBefore: 1}), holdupOf(round), "expected al-1 counted as started before")
		})
	}
}

func TestRound_ShownHoldup_counts_a_marked_bead_that_can_never_start_by_why(t *testing.T) {
	feature := func() scheduler.Bead { return marked(under("", "al-f", "epic", "open")) }
	subEpic := func() scheduler.Bead { return under("al-f", "al-f.1", "epic", "open") }
	itsStory := func() scheduler.Bead { return under("al-f.1", "al-f.1.1", "story", "open") }
	beside := func(id, status string) scheduler.Bead { return marked(under("al-f", id, "story", status)) }
	empty := func(id, status string) scheduler.Bead { return marked(under("", id, "epic", status)) }
	tests := []struct {
		name  string
		beads []scheduler.Bead
		taken []string
		want  scheduler.Tally
	}{
		{"two features with no marked sub-epic", []scheduler.Bead{feature(), subEpic(), itsStory(), marked(under("", "al-g", "epic", "open")), under("al-g", "al-g.1", "epic", "open")}, nil, scheduler.Tally{NoMarkedSubEpic: 2}},
		{"a feature with a marked sub-epic", []scheduler.Bead{feature(), marked(subEpic()), itsStory()}, nil, scheduler.Tally{Waiting: 1}},
		{"a feature worked on", []scheduler.Bead{feature(), subEpic()}, []string{"al-f"}, scheduler.Tally{WorkedOn: 1}},
		{"two stories beside sub-epics", []scheduler.Bead{feature(), marked(subEpic()), itsStory(), beside("al-f.2", "open"), beside("al-f.3", "open")}, nil, scheduler.Tally{Waiting: 1, StoryBesideSubEpic: 2}},
		{"a story beside sub-epics that is in progress", []scheduler.Bead{feature(), subEpic(), beside("al-f.2", "in_progress")}, nil, scheduler.Tally{NoMarkedSubEpic: 1}},
		{"a story beside sub-epics that is worked on", []scheduler.Bead{feature(), subEpic(), beside("al-f.2", "open")}, []string{"al-f.2"}, scheduler.Tally{NoMarkedSubEpic: 1}},
		{"a story beside sub-epics of an unmarked feature", []scheduler.Bead{under("", "al-f", "epic", "open"), subEpic(), beside("al-f.2", "open")}, nil, scheduler.Tally{InUnmarkedEpic: 1}},
		{"two epics with nothing open, one bd ready lists", []scheduler.Bead{empty("al-1", "open"), ready(0, empty("al-2", "open")), under("al-1", "al-1.1", "story", "closed")}, nil, scheduler.Tally{EmptyEpic: 2}},
		{"epics on hold with nothing open or no marked sub-epic", []scheduler.Bead{empty("al-1", "blocked"), empty("al-2", "deferred"), empty("al-3", "hooked"), empty("al-g", "blocked"), under("al-g", "al-g.1", "epic", "open")}, nil, scheduler.Tally{OnHold: 4}},
		{"an epic on hold with a marked sub-epic", []scheduler.Bead{marked(under("", "al-f", "epic", "blocked")), marked(subEpic()), itsStory()}, nil, scheduler.Tally{Waiting: 1}},
		{"epics in progress or worked on, with nothing open or no marked sub-epic", []scheduler.Bead{empty("al-1", "in_progress"), empty("al-2", "blocked"), empty("al-g", "in_progress"), under("al-g", "al-g.1", "epic", "open")}, []string{"al-2"}, scheduler.Tally{WorkedOn: 3}},
		{"a feature marked for its stories with no marked sub-epic", []scheduler.Bead{stillLabelled(under("", "al-f", "epic", "open")), subEpic(), itsStory()}, nil, scheduler.Tally{NoMarkedSubEpic: 1}},
		{"a feature marked for its stories, in progress", []scheduler.Bead{stillLabelled(under("", "al-f", "epic", "in_progress")), subEpic()}, nil, scheduler.Tally{WorkedOn: 1}},
		{"a feature marked for its stories, blocked", []scheduler.Bead{stillLabelled(under("", "al-f", "epic", "blocked")), subEpic()}, nil, scheduler.Tally{OnHold: 1}},
		{"a feature in progress over a marked sub-epic", []scheduler.Bead{marked(under("", "al-f", "epic", "in_progress")), marked(subEpic()), itsStory()}, nil, scheduler.Tally{Waiting: 1}},
		{"a story beside sub-epics marked for its stories alone", []scheduler.Bead{feature(), marked(subEpic()), itsStory(), stillLabelled(under("al-f", "al-f.2", "story", "open"))}, nil, scheduler.Tally{Waiting: 1}},
		{"a marked epic under a sub-epic that is not open", []scheduler.Bead{feature(), subEpic(), under("al-f.1", "al-f.1.2", "epic", "deferred"), marked(under("al-f.1.2", "al-f.1.2.1", "epic", "open")), under("al-f.1.2.1", "al-f.1.2.1.1", "story", "open")}, nil, scheduler.Tally{NoMarkedSubEpic: 1, Waiting: 1}},
		{"an epic on hold that is not marked", []scheduler.Bead{under("", "al-1", "epic", "blocked")}, nil, scheduler.Tally{}},
		{"a story beside sub-epics that is blocked", []scheduler.Bead{feature(), marked(subEpic()), itsStory(), beside("al-f.2", "blocked")}, nil, scheduler.Tally{Waiting: 1}},
		{"a feature with a sub-epic marked for its stories", []scheduler.Bead{feature(), stillLabelled(subEpic()), itsStory()}, nil, scheduler.Tally{Waiting: 1}},
		{"a feature with a marked sub-epic two levels down", []scheduler.Bead{feature(), subEpic(), marked(under("al-f.1", "al-f.1.2", "epic", "open")), under("al-f.1.2", "al-f.1.2.1", "story", "open")}, nil, scheduler.Tally{Waiting: 1}},
		{"two epics under each other", []scheduler.Bead{marked(under("al-2", "al-1", "epic", "open")), under("al-1", "al-2", "epic", "open")}, nil, scheduler.Tally{NoMarkedSubEpic: 1}},
		{"a story beside sub-epics of a feature marked for its stories", []scheduler.Bead{stillLabelled(under("", "al-f", "epic", "open")), subEpic(), beside("al-f.2", "open")}, nil, scheduler.Tally{NoMarkedSubEpic: 1, StoryBesideSubEpic: 1}},
		{"an epic with nothing open that has an unfinished run", []scheduler.Bead{empty("dk-2", "open")}, nil, scheduler.Tally{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.taken = tt.taken
			round := m.startingRound(nil, nil, nil)
			round.Beads = reads(tt.beads...)
			// The run of dk-2 takes it, so that the round starts nothing.
			round.UnsetSlots = 1

			round.Run(t.Context(), minute(10))

			require.Equal(t, found(tt.want), holdupOf(round), "expected these counts")
		})
	}
}

func TestRound_ShownHoldup_names_the_projects_that_cannot_be_read(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound(nil, nil, nil)
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) { return nil, []string{"shop", "till"}, nil }

	round.Run(t.Context(), minute(10))

	require.Equal(t, found(scheduler.Tally{Unreadable: []string{"shop", "till"}}), holdupOf(round), "expected both projects named")
}

// asIs leaves Rex as it is.
func asIs(*scheduler.Round) {}

// unlistedAfterALook has Rex list its tabs by label once, and fail after.
func unlistedAfterALook(round *scheduler.Round) {
	list, looked := round.LabelledTabs, false
	round.LabelledTabs = func(ctx context.Context) (map[string]string, error) {
		if looked {
			return nil, errors.New("no answer")
		}
		looked = true
		return list(ctx)
	}
}

func TestRound_ShownHoldup_names_the_first_refused_start_and_counts_no_refused_bead(t *testing.T) {
	first := marked(ready(1, under("", "al-1", "story", "open")))
	second := marked(ready(2, under("", "al-2", "story", "open")))
	forItsStories := awaiting(1, under("", "al-1", "story", "open"))
	refused := errors.New("no room")
	refusal := &scheduler.Refusal{ID: "al-1", Why: "rex wrote no room"}
	late := &scheduler.Refusal{ID: "al-1", Why: "rex wrote context deadline exceeded"}
	tests := []struct {
		name     string
		beads    []scheduler.Bead
		open     map[string]string
		failures map[string]error
		rex      func(*scheduler.Round)
		want     scheduler.Tally
	}{
		{"one refused start", []scheduler.Bead{first}, nil, map[string]error{"tab-al-1": refused}, asIs, scheduler.Tally{Refused: refusal}},
		{"two refused starts", []scheduler.Bead{first, second}, nil, map[string]error{"tab-al-1": refused, "tab-al-2": refused}, asIs, scheduler.Tally{Refused: refusal}},
		{"a refused start of a story run of a bead not marked ready", []scheduler.Bead{forItsStories}, nil, map[string]error{"stories-al-1": refused}, asIs, scheduler.Tally{Refused: refusal}},
		{"a start Rex did not answer in time, after which no more is started", []scheduler.Bead{first, second}, nil, map[string]error{"tab-al-1": context.DeadlineExceeded}, asIs, scheduler.Tally{Refused: late, Startable: 1}},
		{"a refused start after which the tabs cannot be listed", []scheduler.Bead{first, second}, nil, map[string]error{"tab-al-1": refused}, unlistedAfterALook, scheduler.Tally{Refused: refusal, Startable: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round := m.startingRound(nil, tt.open, tt.failures)
			round.Beads = reads(tt.beads...)
			tt.rex(round)

			round.Run(t.Context(), minute(10))

			require.Equal(t, found(tt.want), holdupOf(round), "expected this refusal")
		})
	}
}

func TestRound_ShownHoldup_is_nothing_after_a_round_that_read_while_a_prefix_was_looked_up(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound(nil, nil, nil)
	round.Run(t.Context(), minute(10))
	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "setup: the counts of a round")
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) { return nil, nil, scheduler.ErrLookingUp }

	round.Run(t.Context(), minute(11))

	require.Nil(t, holdupOf(round), "expected nothing")
}

func TestRound_ShownHoldup_says_why_a_round_could_read_no_project(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound(nil, nil, nil)
	round.RexText = wording
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) {
		return nil, nil, errors.New("cannot list the projects")
	}

	round.Run(t.Context(), minute(10))

	require.Equal(t, &scheduler.Holdup{Failed: "cannot list the projects"}, holdupOf(round), "expected why, in its own words")
}

func TestRound_ShownHoldup_says_why_a_round_stopped_early_while_a_prefix_was_looked_up(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound(nil, nil, nil)
	round.RexText = wording
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) {
		return []scheduler.Bead{ready(0, story("al-1"))}, nil, scheduler.ErrLookingUp
	}
	round.LabelledTabs = func(context.Context) (map[string]string, error) { return nil, errors.New("no answer") }

	round.Run(t.Context(), minute(10))

	require.Equal(t, &scheduler.Holdup{Failed: "rex could not: no answer"}, holdupOf(round), "expected why the round stopped")
}

// refusedFor is what the board shows with the start of the bead refused for why
// and nothing else to say.
func refusedFor(bead, why string) *scheduler.Holdup {
	return found(scheduler.Tally{Refused: &scheduler.Refusal{ID: bead, Why: why}})
}

func TestRound_ShownHoldup_names_a_run_whose_load_failed_until_a_load_of_it_succeeds(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Run(t.Context(), second(0))
	loads.end("tab-dk-5", errors.New("broken"))
	round.Run(t.Context(), second(1))
	atOnce := holdupOf(round)
	round.Run(t.Context(), second(2))
	delayed := holdupOf(round)
	round.Run(t.Context(), second(31))
	loadingAgain, takenAgain := holdupOf(round), takenOf(round)
	loads.end("tab-dk-5", nil)

	round.Run(t.Context(), second(32))

	require.Equal(t, refusedFor("dk-5", "rex wrote broken"), atOnce, "expected dk-5 named as its load is found failed")
	require.Equal(t, refusedFor("dk-5", "rex wrote broken"), delayed, "expected dk-5 named while it waits out its delay")
	require.Equal(t, refusedFor("dk-5", "rex wrote broken"), loadingAgain, "expected dk-5 named while it is loaded again")
	require.Equal(t, 2, takenAgain, "expected a slot held by dk-5 while it is loaded again")
	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "expected nothing once dk-5 is started")
}

func TestRound_ShownHoldup_names_a_loaded_run_whose_tab_could_not_be_opened_while_it_waits(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Open = func(context.Context, logline.Started, string) (logline.Started, error) {
		return logline.Started{}, errors.New("no room")
	}
	round.LabelledTabs = func(context.Context) (map[string]string, error) { return nil, nil }
	round.Run(t.Context(), second(0))
	loads.end("tab-dk-5", nil)
	round.Run(t.Context(), second(1))
	round.Run(t.Context(), second(2))
	waiting := holdupOf(round)

	round.Run(t.Context(), second(31))

	require.Equal(t, refusedFor("dk-5", "rex wrote no room"), waiting, "expected dk-5 named while it waits")
	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "expected no refusal once dk-5 is loaded again")
}

// opensAndFails has each open leave its tab open and fail.
func opensAndFails(round *scheduler.Round) {
	tabs := map[string]string{}
	round.LabelledTabs = func(context.Context) (map[string]string, error) { return tabs, nil }
	round.Open = func(_ context.Context, start logline.Started, _ string) (logline.Started, error) {
		tabs[start.TabLabel] = "window:w2"
		return start, errors.New("no answer")
	}
}

func TestRound_ShownHoldup_names_no_refused_start_whose_run_the_round_then_finds(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5"}, nil, nil)
	opensAndFails(round)

	round.Run(t.Context(), minute(10))

	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "expected no refusal")
}

// wording has Rex's errors read apart from their own text.
func wording(err error) string { return "rex could not: " + err.Error() }

func TestRound_ShownHoldup_says_why_a_round_stopped_early_until_one_gets_through(t *testing.T) {
	noAnswer := errors.New("no answer")
	tests := []struct {
		name string
		fail func(round *scheduler.Round)
	}{
		{"at the tabs of the runs", func(round *scheduler.Round) {
			round.Tabs = func(context.Context) ([]string, error) { return nil, noAnswer }
			round.NoSession = func(error) bool { return false }
		}},
		{"at the tabs of runs not written down", func(round *scheduler.Round) {
			round.LabelledTabs = func(context.Context) (map[string]string, error) { return nil, noAnswer }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round := m.startingRound([]string{"dk-5"}, nil, nil)
			round.RexText = wording
			tabs, labelled := func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }, round.LabelledTabs
			round.Tabs = tabs
			tt.fail(round)
			round.Run(t.Context(), minute(10))
			stopped := holdupOf(round)
			round.Tabs, round.LabelledTabs = tabs, labelled

			round.Run(t.Context(), minute(11))

			require.Equal(t, &scheduler.Holdup{Failed: "rex could not: no answer"}, stopped, "expected why the round stopped")
			require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "expected the counts of the round that got through")
		})
	}
}

func TestRound_ShownHoldup_is_nothing_before_the_first_round_of_a_scheduler_switched_on(t *testing.T) {
	m := newMadeUp(t)
	round := m.startingRound(nil, nil, nil)

	m.switchOn()

	require.Nil(t, holdupOf(round), "expected nothing")
}

func TestRound_ShownHoldup_is_nothing_once_forgotten(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound(nil, nil, nil)
	round.Run(t.Context(), minute(10))
	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "setup: the counts of a round")

	round.Look(func(scheduler.Held) { round.ForgetHoldup() })

	require.Nil(t, holdupOf(round), "expected nothing")
}

func TestRound_ShownHoldup_is_nothing_after_a_round_the_scheduler_was_switched_off_during(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5"}, nil, nil)
	open := round.Open
	round.Open = func(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
		m.apply(switched(m.set.Seq()+1, "false"))
		return open(ctx, start, earlier)
	}

	round.Run(t.Context(), minute(10))

	require.Nil(t, holdupOf(round), "expected nothing")
}

func TestRound_ShownHoldup_keeps_what_it_found_once_docket_is_stopping(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5"}, nil, nil)
	round.UnsetSlots = 1
	round.Run(t.Context(), minute(10))
	// Docket stops once the tabs of the runs are checked.
	stopping := false
	round.Tabs = func(context.Context) ([]string, error) {
		stopping = true
		return []string{"window:w1", "window:w2"}, nil
	}
	round.RefuseStep = func() error { return map[bool]error{true: errStopping}[stopping] }

	round.Run(t.Context(), minute(11))

	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "expected the counts of the round before")
}

// takenOf is how many slots the board shows as taken.
func takenOf(round *scheduler.Round) (taken int) {
	round.Look(func(held scheduler.Held) { taken = round.ShownTaken(held) })
	return taken
}

func TestRound_a_marked_bead_on_its_first_load_holds_a_slot_and_is_counted_under_nothing(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, _ := m.loadingRound()
	round.Beads = reads(ready(0, story("al-1")))

	round.Run(t.Context(), minute(10))

	require.Equal(t, 2, takenOf(round), "expected the run of dk-2 and the one that loads")
	require.Equal(t, found(scheduler.Tally{}), holdupOf(round), "expected al-1 not said to start next")
}

func TestRound_ShownTaken_counts_a_loaded_run_once_as_soon_as_it_is_logged(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Run(t.Context(), minute(10))
	loads.end("tab-dk-5", nil)
	var logged int
	round.MarkOpening = func(string) func() { return func() { logged = takenOf(round) } }

	round.Run(t.Context(), minute(11))

	require.Equal(t, 2, logged, "expected the runs of dk-2 and dk-5, and no load beside them")
}

func TestRound_ShownTaken_with_the_scheduler_off_counts_a_load_under_way_and_no_failed_one(t *testing.T) {
	tests := []struct {
		name string
		end  func(loads *madeLoads)
		want int
	}{
		{"under way", func(*madeLoads) {}, 2},
		{"failed", func(loads *madeLoads) { loads.end("tab-dk-5", errors.New("broken")) }, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round, loads := m.loadingRound("dk-5")
			round.Run(t.Context(), minute(10))
			require.NoError(t, m.set.Apply(switched(50, "false")), "expected the scheduler to be switched off")
			tt.end(loads)

			round.Run(t.Context(), minute(11))

			require.Equal(t, tt.want, takenOf(round), "expected these slots taken, that of dk-2 included")
		})
	}
}
