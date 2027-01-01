// What a whole round does with the scheduler off, with tabs that cannot be
// listed, with starts and with a number of slots set, with made-up Rex and
// beads.

package scheduler_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/log"
	"docket/internal/logline"
)

// flaggedBeside adds the run of dk-8, nudged at minute 3 and idle since, so that
// a round later than minute 23 flags it.
func (m *madeUp) flaggedBeside() {
	m.t.Helper()
	nudged := line(3, "scheduler", logline.ActionSchedulerNudged, `{"epic":"dk-8","token":"dk-31"}`)
	nudged.At = minute(3)
	assert.NoError(m.t, m.set.Apply(runStarted(2, "dk-8", "dk-31", "s1")), "expected the run of dk-8 to start")
	assert.NoError(m.t, m.set.Apply(nudged), "expected the run of dk-8 to be nudged")
}

// failedBeside adds, after flaggedBeside, the run of dk-9, whose unit has
// failed, so that a round ends it.
func (m *madeUp) failedBeside() {
	m.t.Helper()
	failed := line(5, "s1", logline.ActionStatus, `{"project":"/work/shop","unit":"dk-9","state":"failed","why":"tests fail"}`)
	assert.NoError(m.t, m.set.Apply(runStarted(4, "dk-9", "dk-32", "s1")), "expected the run of dk-9 to start")
	assert.NoError(m.t, m.set.Apply(failed), "expected the unit of dk-9 to have failed")
}

// switchOn switches the scheduler on.
func (m *madeUp) switchOn() {
	m.t.Helper()
	assert.NoError(m.t, m.set.Apply(switched(2, "true")), "expected the scheduler to be switched on")
}

// recordingRound is round, which also writes down each look at the units and the
// windows, each read of the beads, each look for tabs by label and each tab it
// opens.
func (m *madeUp) recordingRound() *scheduler.Round {
	round := m.round()
	round.Observe = func(context.Context) { m.did = append(m.did, "observed the units") }
	round.Tabs = func(context.Context) ([]string, error) {
		m.did = append(m.did, "listed the windows")
		return []string{"window:w1"}, nil
	}
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) {
		m.did = append(m.did, "read the beads")
		return nil, nil, nil
	}
	round.LabelledTabs = func(context.Context) (map[string]string, error) {
		m.did = append(m.did, "looked for tabs by label")
		return nil, nil
	}
	round.Open = func(_ context.Context, start logline.Started, _ string) (logline.Started, error) {
		m.did = append(m.did, "opened "+start.TabLabel)
		return start, nil
	}
	return round
}

// startingRound is a round with three slots that has the beads to start. The
// tab of the run that builds a bead has the tab label "tab-" and its id, and that
// of the one that writes its stories "stories-" and its id. open are the
// tabs Rex lists by label, and failures what opening a tab fails with, by tab
// label.
func (m *madeUp) startingRound(beads []string, open map[string]string, failures map[string]error) *scheduler.Round {
	round := m.round()
	round.Look = func(f func(scheduler.Held)) {
		f(scheduler.Held{
			Runs:            m.runs,
			Unit:            func(string, string) scheduler.LiveUnit { return scheduler.LiveUnit{} },
			RecordBegun:     m.write,
			StartedTab:      func(string) (logline.Started, bool) { return logline.Started{}, false },
			LinkedFrom:      func(string) string { return "" },
			LinkEarlyReport: func(string) error { return nil },
			Taken:           func(_, bead string) bool { return slices.Contains(m.taken, bead) },
		})
	}
	round.UnsetSlots = 3
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) {
		var ready []scheduler.Bead
		for _, id := range beads {
			ready = append(ready, readyBead(id))
		}
		return ready, nil, nil
	}
	round.LabelledTabs = func(context.Context) (map[string]string, error) {
		m.did = append(m.did, "looked for tabs by label")
		return open, nil
	}
	round.Start = func(b scheduler.Bead) logline.Started {
		if b.ForStories {
			return logline.Started{TabLabel: "stories-" + b.Bead.ID}
		}
		return logline.Started{TabLabel: "tab-" + b.Bead.ID}
	}
	round.MarkOpening = func(string) func() { return func() {} }
	// Every run's folder has loaded.
	round.Load = func(context.Context, string, string) (bool, error) { return true, nil }
	round.Forget = func(string) {}
	round.Open = func(_ context.Context, start logline.Started, _ string) (logline.Started, error) {
		m.did = append(m.did, "opened "+start.TabLabel)
		start.Tab = "window:w2"
		return start, failures[start.TabLabel]
	}
	return round
}

// refuseOnceLooked refuses each step after the tabs were looked for by label.
func (m *madeUp) refuseOnceLooked() error {
	if slices.Contains(m.did, "looked for tabs by label") {
		return errStopping
	}
	return nil
}

// flagOf returns the flag the board shows on the second run, that of dk-8.
func flagOf(round *scheduler.Round) (flag *scheduler.RunFlag) {
	round.Look(func(held scheduler.Held) { flag = round.ShownRuns(held)[1].Flag })
	return flag
}

func TestRound_Run_with_the_scheduler_off_only_looks_flags_ends_and_nudges(t *testing.T) {
	m := newMadeUp(t)
	m.flaggedBeside()
	m.failedBeside()
	round := m.recordingRound()

	round.Run(t.Context(), minute(30))

	require.Equal(t, []string{"observed the units", "listed the windows", "wrote scheduler.ended", "pasted continue into block:b1", "pressed Enter in block:b1", "wrote scheduler.nudged"},
		m.did, "expected no bead read, no tab looked for by label and none opened")
	require.Equal(t, &scheduler.RunFlag{Kind: "idle after nudge", At: minute(3)}, flagOf(round), "expected the flag of dk-8 to be raised")
}

func TestRound_Run_raises_the_flags_and_does_nothing_else_when_the_tabs_cannot_be_listed(t *testing.T) {
	m := newMadeUp(t)
	m.flaggedBeside()
	require.NoError(t, m.set.Apply(switched(4, "true")), "expected the scheduler to be switched on")
	round := m.recordingRound()
	round.Tabs = func(context.Context) ([]string, error) { return nil, errors.New("no answer") }
	round.NoSession = func(error) bool { return false }

	round.Run(t.Context(), minute(30))

	require.Equal(t, []string{"observed the units"}, m.did, "expected no end, nudge, bead read or start")
	require.Equal(t, &scheduler.RunFlag{Kind: "idle after nudge", At: minute(3)}, flagOf(round), "expected the flag of dk-8 to be raised")
	require.Equal(t, "scheduler cannot check the tabs of its runs: no answer\n", m.stderr.String(), "expected the failure on stderr")
}

func TestRound_Run_gives_an_open_tab_nobody_wrote_down_its_slot_and_does_not_open_it_again(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6", "dk-7"}, map[string]string{"tab-dk-5": "window:w5"}, nil)

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"looked for tabs by label", "wrote session.started", "wrote scheduler.started",
		"opened tab-dk-6", "wrote session.started", "wrote scheduler.started"},
		m.did, "expected dk-5 written down, dk-6 alone opened and no slot for dk-7")
}

func TestRound_Run_ends_the_round_after_a_start_that_times_out(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, map[string]error{"tab-dk-5": context.DeadlineExceeded})

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"looked for tabs by label", "opened tab-dk-5", "looked for tabs by label"},
		m.did, "expected no start after the one that timed out")
	require.Equal(t, "scheduler cannot start dk-5: context deadline exceeded\n", m.stderr.String(), "expected the failure on stderr")
}

func TestRound_Run_goes_on_to_the_next_start_after_one_that_fails(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, map[string]error{"tab-dk-5": errors.New("refused")})

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"looked for tabs by label", "opened tab-dk-5", "looked for tabs by label",
		"opened tab-dk-6", "wrote session.started", "wrote scheduler.started"},
		m.did, "expected dk-6 to be started")
	require.Equal(t, "scheduler cannot start dk-5: refused\n", m.stderr.String(), "expected the failure on stderr")
}

func TestRound_Run_says_nothing_when_docket_stops_before_a_start(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5"}, nil, nil)
	round.RefuseStep = m.refuseOnceLooked

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"looked for tabs by label"}, m.did, "expected no tab to be opened")
	require.Empty(t, m.stderr.String(), "expected nothing on stderr")
}

func TestRound_Run_names_the_bead_held_back_when_the_tabs_cannot_be_listed_after_a_refused_start(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, map[string]error{"tab-dk-5": errors.New("refused")})
	listed := round.LabelledTabs
	round.LabelledTabs = func(ctx context.Context) (map[string]string, error) {
		if slices.Contains(m.did, "looked for tabs by label") {
			return nil, errors.New("no answer")
		}
		return listed(ctx)
	}

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"looked for tabs by label", "opened tab-dk-5"}, m.did, "expected no tab to be opened for dk-6")
	require.Equal(t, "scheduler cannot start dk-5: refused\nscheduler cannot start dk-6: no answer\n",
		m.stderr.String(), "expected the refused start and then the bead held back on stderr")
}

// nextOf is the id of the bead the board shows as next, "" for none.
func nextOf(round *scheduler.Round) (id string) {
	round.Look(func(held scheduler.Held) {
		next, _ := round.ShownNext(held)
		id = next.Bead.ID
	})
	return id
}

func TestRound_ShownNext_is_the_first_bead_the_last_round_left_waiting(t *testing.T) {
	refused := map[string]error{"tab-dk-5": errors.New("refused")}
	tests := []struct {
		name     string
		beads    []string
		failures map[string]error
		want     string
	}{
		{"with every slot taken", []string{"dk-5", "dk-6", "dk-7"}, nil, "dk-7"},
		{"with a bead whose start failed", []string{"dk-5", "dk-6"}, refused, "dk-5"},
		{"with every bead started", []string{"dk-5"}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round := m.startingRound(tt.beads, nil, tt.failures)

			round.Run(t.Context(), minute(10))

			require.Equal(t, tt.want, nextOf(round), "expected this bead shown as next")
		})
	}
}

func TestRound_ShownNext_is_none_before_a_round_while_off_and_until_a_round_after_that(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6", "dk-7"}, nil, nil)
	round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }
	before := nextOf(round)
	round.Run(t.Context(), minute(10))
	require.NoError(t, m.set.Apply(switched(50, "false")), "expected the scheduler to be switched off")
	off := nextOf(round)
	round.Run(t.Context(), minute(11))
	require.NoError(t, m.set.Apply(switched(51, "true")), "expected the scheduler to be switched on")
	onAgain := nextOf(round)

	round.Run(t.Context(), minute(12))

	require.Equal(t, []string{"", "", ""}, []string{before, off, onAgain}, "expected no bead shown as next")
	require.Equal(t, "dk-7", nextOf(round), "expected the round to find it again")
}

// apply tells the runs the lines.
func (m *madeUp) apply(lines ...log.Line) {
	m.t.Helper()
	for _, l := range lines {
		assert.NoError(m.t, m.set.Apply(l), "expected line %d to apply", l.Seq)
	}
}

func landedRun(seq int, bead string) log.Line {
	return line(seq, "s1", logline.ActionStatus, `{"project":"/work/shop","unit":"`+bead+`","standing":"landed"}`)
}

// The runs of dk-2, dk-3 and dk-4 are started and the number is then set to 2.
func TestRound_Run_with_the_number_of_slots_lowered_ends_nothing_and_starts_only_below_it(t *testing.T) {
	noStart := []string{"looked for tabs by label", "looked for tabs by label"}
	tests := []struct {
		name   string
		landed []log.Line
		want   []string
	}{
		{"three unfinished", nil, noStart},
		{"two unfinished", []log.Line{landedRun(6, "dk-2")}, noStart},
		{"one unfinished", []log.Line{landedRun(6, "dk-2"), landedRun(7, "dk-3")},
			[]string{"looked for tabs by label", "opened tab-dk-5", "wrote session.started", "wrote scheduler.started", "looked for tabs by label"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.apply(runStarted(3, "dk-3", "dk-31", "s1"), runStarted(4, "dk-4", "dk-32", "s1"), slotsSet(5, "2"))
			m.apply(tt.landed...)
			round := m.startingRound([]string{"dk-5", "dk-6"}, nil, nil)
			round.Cores = 16
			// The tab of a run the first round starts is open at the second.
			round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }

			round.Run(t.Context(), minute(10))
			round.Run(t.Context(), minute(11))

			require.Equal(t, tt.want, m.did, "expected no run ended and a tab only for a slot below 2")
		})
	}
}

func TestRound_Run_opens_no_further_tab_once_the_number_of_slots_is_lowered_during_it(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, nil)
	round.Cores = 16
	open := round.Open
	round.Open = func(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
		m.apply(slotsSet(m.set.Seq()+1, "1"))
		return open(ctx, start, earlier)
	}

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"opened tab-dk-5"}, m.opened(), "expected only the tab being opened as the number was lowered")
}

// atTheTurnOf calls then each time the round asks whether the bead is taken,
// which it does as a pass over the candidates reaches it.
func atTheTurnOf(round *scheduler.Round, bead string, then func()) {
	look := round.Look
	round.Look = func(f func(scheduler.Held)) {
		look(func(held scheduler.Held) {
			taken := held.Taken
			held.Taken = func(project, asked string) bool {
				if asked == bead {
					then()
				}
				return taken(project, asked)
			}
			f(held)
		})
	}
}

func TestRound_Run_keeps_a_slot_added_during_it_for_the_bead_it_has_passed_over(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	// The run of dk-2 holds the one slot.
	m.apply(slotsSet(3, "1"))
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, nil)
	round.Cores = 16
	// The tab of a run the first round starts is open at the second.
	round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }
	atTheTurnOf(round, "dk-6", func() { m.apply(slotsSet(m.set.Seq()+1, "2")) })

	round.Run(t.Context(), minute(10))
	round.Run(t.Context(), minute(11))

	require.Equal(t, []string{"opened tab-dk-5"}, m.opened(), "expected the added slot to go to dk-5")
}

// dk-5 is passed over at its turn to start, not as the walk reaches it.
func TestRound_Run_keeps_a_slot_added_during_it_for_a_bead_that_lost_its_own_before_its_turn(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, nil)
	round.Cores = 16
	// The first turn waited for after the look for open tabs is that of the start
	// of dk-5. The run of dk-2 holds a slot.
	lowered := false
	round.StartLock = &turnLock{waiting: func() {
		if !lowered && slices.Contains(m.did, "looked for tabs by label") {
			lowered = true
			m.apply(slotsSet(m.set.Seq()+1, "1"))
		}
	}}
	atTheTurnOf(round, "dk-6", func() { m.apply(slotsSet(m.set.Seq()+1, "2")) })

	round.Run(t.Context(), minute(10))

	require.Empty(t, m.opened(), "expected the added slot left for the next round to give to dk-5")
}

func TestRound_Run_with_no_slots_opens_no_tab_and_still_ends_and_nudges(t *testing.T) {
	m := newMadeUp(t)
	m.flaggedBeside()
	gone := line(4, "scheduler", logline.ActionSchedulerStarted,
		`{"epic":"dk-9","title":"Fonts","project":"/work/shop","token":"dk-32","window":"window:w9","session":"s1"}`)
	m.apply(gone, switched(5, "true"), slotsSet(6, "0"))
	round := m.startingRound([]string{"dk-5"}, nil, nil)
	round.Cores = 16

	round.Run(t.Context(), minute(30))

	require.Equal(t, []string{"wrote scheduler.ended", "pasted continue into block:b1", "pressed Enter in block:b1", "wrote scheduler.nudged", "looked for tabs by label"},
		m.did, "expected the gone run ended, the idle one nudged and no tab opened")
	require.Empty(t, nextOf(round), "expected no bead shown as next")
}

// turnLock is a StartLock that calls waiting while its caller waits for its turn.
type turnLock struct {
	turn    sync.Mutex
	waiting func()
}

func (l *turnLock) Lock() {
	l.waiting()
	l.turn.Lock()
}

func (l *turnLock) Unlock() { l.turn.Unlock() }

// lowerSlotsBehindAStart sets the number of slots to 1 while the start after the
// first one, whose bead is chosen by then, waits for its turn.
func (m *madeUp) lowerSlotsBehindAStart() {
	m.t.Helper()
	if len(m.opened()) == 1 {
		m.apply(slotsSet(m.set.Seq()+1, "1"))
	}
}

func TestRound_Run_opens_no_tab_for_a_chosen_bead_once_the_number_of_slots_is_lowered_before_its_turn(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil, nil)
	round.Cores = 16
	// The run of dk-2 holds one slot already, so dk-5 and dk-6 fill the other two.
	round.StartLock = &turnLock{waiting: m.lowerSlotsBehindAStart}

	round.Run(t.Context(), minute(10))

	require.Equal(t, []string{"opened tab-dk-5"}, m.opened(), "expected no tab for dk-6")
}
