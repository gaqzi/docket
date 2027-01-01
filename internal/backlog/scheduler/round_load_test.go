// What rounds do with runs whose environments take a while to load, with made-up
// loads.

package scheduler_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/logline"
)

// madeLoads is loads that have ended when the test says so.
type madeLoads struct {
	m *madeUp
	// held holds, by tab label, each load begun and not forgotten, and ended
	// with what each of those that has ended did.
	held  map[string]bool
	ended map[string]error
}

// loadingRound is startingRound whose loads end only once end is called.
func (m *madeUp) loadingRound(beads ...string) (*scheduler.Round, *madeLoads) {
	round := m.startingRound(beads, nil, nil)
	loads := &madeLoads{m: m, held: map[string]bool{}, ended: map[string]error{}}
	round.Load = func(_ context.Context, key, _ string) (bool, error) {
		if !loads.held[key] {
			loads.held[key] = true
			m.did = append(m.did, "loading "+key)
		}
		err, ended := loads.ended[key]
		return ended, err
	}
	round.Forget = func(key string) {
		delete(loads.held, key)
		delete(loads.ended, key)
	}
	return round, loads
}

// end ends the load of key with err.
func (l *madeLoads) end(key string, err error) {
	require.True(l.m.t, l.held[key], "expected a load of %s under way", key)
	l.ended[key] = err
}

// done returns the loads begun and the tabs opened by the rounds since the last
// call.
func (m *madeUp) done() []string {
	did := slices.DeleteFunc(m.did, func(s string) bool { return !strings.HasPrefix(s, "loading ") && !strings.HasPrefix(s, "opened ") })
	m.did = nil
	return append([]string{}, did...)
}

func TestRound_a_run_that_loads_takes_a_slot_and_is_opened_once_loaded(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6", "dk-7")
	round.UnsetSlots = 3

	round.Run(t.Context(), minute(10))
	first := m.done()
	round.Run(t.Context(), minute(11))
	again := m.done()
	loads.end("tab-dk-5", nil)
	round.Run(t.Context(), minute(12))

	require.Equal(t, []string{"loading tab-dk-5", "loading tab-dk-6"}, first, "expected two loads, and none for which there is no slot")
	require.Empty(t, again, "expected no second load and no tab while they load")
	require.Equal(t, []string{"opened tab-dk-5"}, m.done(), "expected dk-5 opened once loaded")
}

func TestRound_a_run_whose_load_failed_waits_out_its_delay_and_goes_after_the_others(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6", "dk-7")
	round.UnsetSlots = 2
	round.Run(t.Context(), second(0))
	m.done()

	loads.end("tab-dk-5", errors.New("broken"))
	round.Run(t.Context(), second(1))
	next := m.done()
	loads.end("tab-dk-6", errors.New("broken too"))
	round.Run(t.Context(), second(2))
	last := m.done()
	loads.end("tab-dk-7", errors.New("all broken"))
	round.Run(t.Context(), second(3))
	afterAll := m.done()
	round.Run(t.Context(), second(31))

	require.Equal(t, []string{"loading tab-dk-6"}, next, "expected the next bead loaded and dk-5 left")
	require.Equal(t, []string{"loading tab-dk-7"}, last, "expected the last bead loaded and the failed ones left")
	require.Empty(t, afterAll, "expected no load tried again before its delay is over")
	require.Equal(t, []string{"loading tab-dk-5"}, m.done(), "expected dk-5 tried again once it is")
	require.Equal(t, "scheduler cannot start dk-5: broken\nscheduler cannot start dk-6: broken too\nscheduler cannot start dk-7: all broken\n",
		m.stderr.String(), "expected each failure on stderr")
}

func TestRound_a_run_whose_load_failed_is_started_after_one_that_has_not(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 2
	round.Run(t.Context(), minute(10))
	loads.end("tab-dk-5", errors.New("broken"))
	round.UnsetSlots = 1
	round.Run(t.Context(), minute(11))
	m.done()

	round.UnsetSlots = 2
	round.Run(t.Context(), minute(12))

	require.Equal(t, []string{"loading tab-dk-6"}, m.done(), "expected dk-6 ahead of dk-5")
}

func TestRound_RunAsked_loads_one_that_has_not_failed_ahead_of_a_load_it_finds_failed(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 2
	round.Run(t.Context(), minute(10))
	m.done()

	loads.end("tab-dk-5", errors.New("broken"))
	round.RunAsked(t.Context(), minute(11))

	require.Equal(t, []string{"loading tab-dk-6"}, m.done(), "expected dk-6 loaded ahead of dk-5")
}

func TestRound_a_loaded_run_whose_tab_cannot_be_opened_is_not_loaded_again_at_once(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 3
	open := round.Open
	round.Open = func(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
		opened, err := open(ctx, start, earlier)
		require.NoError(t, err, "expected the made-up tab to open")
		return opened, errors.New("no window")
	}
	round.Run(t.Context(), second(0))
	loads.end("tab-dk-5", nil)
	round.Run(t.Context(), second(1))
	m.done()

	loads.end("tab-dk-6", nil)
	round.Run(t.Context(), second(2))
	atOnce := m.done()
	round.Run(t.Context(), second(31))

	require.Equal(t, []string{"opened tab-dk-6"}, atOnce, "expected no load of dk-5 in the round dk-6 asked for")
	require.Equal(t, []string{"loading tab-dk-5"}, m.done(), "expected dk-5 loaded again 30 s later")
}

func TestRound_opens_one_of_two_loaded_runs_when_one_slot_is_free(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 3
	round.Run(t.Context(), minute(10))
	m.done()

	loads.end("tab-dk-5", nil)
	loads.end("tab-dk-6", nil)
	round.UnsetSlots = 2
	round.Run(t.Context(), minute(11))

	require.Equal(t, []string{"opened tab-dk-5"}, m.done(), "expected the first of them opened")
}

func TestRound_opens_a_loaded_run_behind_a_bead_that_has_no_slot(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound()
	// The run of dk-2 holds one slot, so the load takes the other.
	round.UnsetSlots = 2
	ready := []scheduler.Bead{readyBead("dk-6")}
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) { return ready, nil, nil }
	round.Run(t.Context(), minute(10))
	m.done()

	// dk-5 is ahead of dk-6 from here on.
	ready = []scheduler.Bead{readyBead("dk-5"), readyBead("dk-6")}
	loads.end("tab-dk-6", nil)
	round.Run(t.Context(), minute(11))

	require.Equal(t, []string{"opened tab-dk-6"}, m.done(), "expected the run that held its slot opened")
}

func TestRound_gives_the_slot_of_a_refused_start_to_the_first_bead_passed_over_in_the_same_round(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound()
	// The run of dk-2 holds one slot, so the load takes the other.
	round.UnsetSlots = 2
	ready := []scheduler.Bead{readyBead("dk-6")}
	round.Beads = func(context.Context) ([]scheduler.Bead, []string, error) { return ready, nil, nil }
	open := round.Open
	round.Open = func(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
		started, err := open(ctx, start, earlier)
		return started, errors.Join(err, errors.New("no window"))
	}
	round.Run(t.Context(), minute(10))
	m.done()

	ready = []scheduler.Bead{readyBead("dk-5"), readyBead("dk-6"), readyBead("dk-7")}
	loads.end("tab-dk-6", nil)
	round.Run(t.Context(), minute(11))

	require.Equal(t, []string{"opened tab-dk-6", "loading tab-dk-5"}, m.done(), "expected dk-5, not dk-7, given the slot dk-6 left")
}

func TestRound_ShownNext_is_not_a_loaded_bead_that_has_been_started(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 3
	round.Run(t.Context(), minute(10))
	loads.end("tab-dk-5", nil)
	loads.end("tab-dk-6", nil)
	open := round.Open
	shown := map[string]string{}
	round.Open = func(ctx context.Context, start logline.Started, earlier string) (logline.Started, error) {
		shown[start.TabLabel] = nextOf(round)
		return open(ctx, start, earlier)
	}

	round.Run(t.Context(), minute(11))

	require.Equal(t, "dk-6", shown["tab-dk-6"], "expected dk-6 shown while its tab opens")
}

// second is the instant that many seconds after minute 10.
func second(afterSeconds int) time.Time {
	return minute(10).Add(time.Duration(afterSeconds) * time.Second)
}

func TestRound_retries_first_the_run_whose_load_failed_longest_ago(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 3
	round.Run(t.Context(), second(0))
	loads.end("tab-dk-6", errors.New("broken"))
	round.Run(t.Context(), second(1))
	loads.end("tab-dk-5", errors.New("broken too"))
	round.Run(t.Context(), second(2))
	m.done()

	round.UnsetSlots = 2
	round.Run(t.Context(), second(3600))

	require.Equal(t, []string{"loading tab-dk-6"}, m.done(), "expected dk-6 retried, as it failed first")
}

// failLoadOf has the load of dk-5 under way fail, found by a round at the second.
func failLoadOf(t *testing.T, round *scheduler.Round, loads *madeLoads, atSeconds int) {
	t.Helper()
	loads.end("tab-dk-5", errors.New("broken"))
	round.Run(t.Context(), second(atSeconds))
}

func TestRound_retries_a_failed_load_after_a_delay_that_doubles_up_to_15_minutes(t *testing.T) {
	for _, tc := range []struct {
		name string
		// waitedSeconds are the delays waited out before the one looked at.
		waitedSeconds []int
		delaySeconds  int
	}{
		{name: "after the first failure", delaySeconds: 30},
		{name: "after the second", waitedSeconds: []int{30}, delaySeconds: 60},
		{name: "after the fifth", waitedSeconds: []int{30, 60, 120, 240}, delaySeconds: 480},
		{name: "after the sixth", waitedSeconds: []int{30, 60, 120, 240, 480}, delaySeconds: 900},
		{name: "after the seventh", waitedSeconds: []int{30, 60, 120, 240, 480, 900}, delaySeconds: 900},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round, loads := m.loadingRound("dk-5")
			round.Run(t.Context(), second(0))
			failedSeconds := failEach(t, round, loads, tc.waitedSeconds)
			failLoadOf(t, round, loads, failedSeconds)
			m.done()

			round.Run(t.Context(), second(failedSeconds+tc.delaySeconds-1))
			early := m.done()
			round.Run(t.Context(), second(failedSeconds+tc.delaySeconds))

			require.Empty(t, early, "expected no load before the delay is over")
			require.Equal(t, []string{"loading tab-dk-5"}, m.done(), "expected a load once it is")
		})
	}
}

// failEach has the load of dk-5 under way fail and retried after each of the
// delays, and returns the second at which the last retry began.
func failEach(t *testing.T, round *scheduler.Round, loads *madeLoads, delaysSeconds []int) (atSeconds int) {
	t.Helper()
	for _, delaySeconds := range delaysSeconds {
		failLoadOf(t, round, loads, atSeconds)
		atSeconds += delaySeconds
		round.Run(t.Context(), second(atSeconds))
	}
	return atSeconds
}

func TestRound_RunAsked_retries_a_failed_load_at_once(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Run(t.Context(), second(0))
	failLoadOf(t, round, loads, 1)
	m.done()

	round.RunAsked(t.Context(), second(2))

	require.Equal(t, []string{"loading tab-dk-5"}, m.done(), "expected a load with no delay waited out")
}

func TestRound_the_delay_begins_anew_once_a_load_of_the_run_succeeds(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Run(t.Context(), second(0))
	failLoadOf(t, round, loads, 0)
	round.Run(t.Context(), second(30))
	// It loads, and may not start by then.
	loads.end("tab-dk-5", nil)
	round.UnsetSlots = 1
	round.Run(t.Context(), second(31))
	round.UnsetSlots = 3
	round.Run(t.Context(), second(32))
	failLoadOf(t, round, loads, 40)
	m.done()

	round.Run(t.Context(), second(70))

	require.Equal(t, []string{"loading tab-dk-5"}, m.done(), "expected a load after 30 s again")
}

func TestRound_says_nothing_of_a_load_that_docket_stop_ended(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Run(t.Context(), minute(10))

	loads.end("tab-dk-5", errStopping)
	round.Run(t.Context(), minute(11))

	require.Empty(t, m.stderr.String(), "expected nothing on stderr")
}

func TestRound_ShownNext_is_the_first_bead_that_loads(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6", "dk-7")
	round.UnsetSlots = 3

	round.Run(t.Context(), minute(10))
	loading := nextOf(round)
	loads.end("tab-dk-5", nil)
	round.Run(t.Context(), minute(11))

	require.Equal(t, "dk-5", loading, "expected the first bead that loads shown")
	require.Equal(t, "dk-6", nextOf(round), "expected the other that loads once dk-5 is open")
}

func TestRound_a_load_that_failed_while_the_scheduler_was_off_goes_after_the_others(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.UnsetSlots = 2
	round.Run(t.Context(), minute(10))
	require.NoError(t, m.set.Apply(switched(50, "false")), "expected the scheduler to be switched off")
	loads.end("tab-dk-5", errors.New("broken"))
	round.Run(t.Context(), minute(11))
	require.NoError(t, m.set.Apply(switched(51, "true")), "expected the scheduler to be switched on")
	m.done()

	round.RunAsked(t.Context(), minute(12))

	require.Equal(t, []string{"loading tab-dk-6"}, m.done(), "expected dk-6 loaded ahead of dk-5")
	require.Equal(t, "scheduler cannot start dk-5: broken\n", m.stderr.String(), "expected the failure on stderr once")
}

func TestRound_drops_a_load_that_ends_when_its_run_may_not_start(t *testing.T) {
	tests := []struct {
		name string
		// spoil makes the run one not to start, and mend undoes that.
		spoil, mend func(m *madeUp, round *scheduler.Round)
	}{
		{"the scheduler is off",
			func(m *madeUp, _ *scheduler.Round) {
				require.NoError(m.t, m.set.Apply(switched(50, "false")), "expected the scheduler to be switched off")
			},
			func(m *madeUp, _ *scheduler.Round) {
				require.NoError(m.t, m.set.Apply(switched(51, "true")), "expected the scheduler to be switched on")
			}},
		{"no slot is free",
			func(_ *madeUp, round *scheduler.Round) { round.UnsetSlots = 1 },
			func(_ *madeUp, round *scheduler.Round) { round.UnsetSlots = 3 }},
		{"the bead is no longer one to start",
			func(m *madeUp, _ *scheduler.Round) { m.taken = []string{"dk-5"} },
			func(m *madeUp, _ *scheduler.Round) { m.taken = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			round, loads := m.loadingRound("dk-5")
			round.Run(t.Context(), minute(10))
			loads.end("tab-dk-5", nil)
			tt.spoil(m, round)
			round.Run(t.Context(), minute(11))
			spoiled := m.done()

			tt.mend(m, round)
			round.Run(t.Context(), minute(12))

			require.Equal(t, []string{"loading tab-dk-5"}, spoiled, "expected the first load and no tab")
			require.Equal(t, []string{"loading tab-dk-5"}, m.done(), "expected a new load later")
		})
	}
}
