// How many runs the scheduler has unfinished at once. The black-box case is a
// pass that fills the free slots in priority order; each further rule is one
// test: which runs hold a slot, a start rex refuses, a start that fails with its
// tab open, a start rex does not answer in time, tabs that cannot be listed after
// a failed start, a start logged late, a start that cannot be logged, a switch
// off during a pass, a new log file and a restart, and the count of a server
// given none. The count for a machine's CPUs is a rule of backlog/scheduler.
// schedEnv is that of scheduler_test.go.

package server_test

import (
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/server"
)

// atOnce has the scheduler have n runs unfinished at once, 0 being the server's
// own count.
func atOnce(n int) func(*rexSetup) {
	return func(s *rexSetup) {
		s.opts = append(s.opts, server.WithMaxRuns(n))
	}
}

var (
	runA = epic("al-a", "A", 0)
	runB = epic("al-b", "B", 1)
	runC = epic("al-c", "C", 2)
	runD = epic("al-d", "D", 3)
	runE = epic("al-e", "E", 4)
)

// switchedOn is a scheduler with n runs at once, switched on with the beads
// ready, whose first pass is done.
func switchedOn(t *testing.T, n int, beads []readyBead, change ...func(*rexSetup)) *schedEnv {
	t.Helper()
	e := newScheduler(t, "linux", append(change, atOnce(n))...)
	e.beads(e.alpha, beads...)
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	return e
}

func TestScheduler_fills_the_free_slots_in_priority_order_at_a_pass(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(3))
	e.beads(e.alpha, runA)
	e.knowProjects("al")
	e.switchOn()
	e.awaitStarts(1)
	e.record(e.alpha, "al-a", blocked)
	e.beads(e.alpha, runA, runD, runC, runB)

	// The one pass sent since the beads changed, so both tabs are its own.
	e.pass()
	e.awaitStarts(3)
	e.pass()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b", "al-c"}), e.openings(), "expected al-b and al-c beside al-a, and no other tab")
}

func TestScheduler_opens_a_tab_only_for_a_slot_no_unfinished_run_holds(t *testing.T) {
	t.Parallel()
	e := switchedOn(t, 2, []readyBead{runA, runB, runC, runD})

	e.settle()
	full := e.openings()
	e.record(e.alpha, "al-a", done)
	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b"}), full, "expected no tab while two runs are unfinished")
	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b", "al-c"}), e.openings(), "expected one tab for the slot al-a freed")
}

func TestScheduler_gives_the_slot_of_a_start_rex_refuses_to_the_next_bead_and_tries_it_again_once_a_slot_is_free(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(2))
	e.standIn("refuse-window", "dispatch al-b")
	e.beads(e.alpha, runB, runC, runD, runE)
	e.knowProjects("al")
	e.switchOn()
	e.settle()

	e.removeStandIn("refuse-window")
	e.settle()
	full := e.openings()
	e.record(e.alpha, "al-c", done)
	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-b", "al-c", "al-d"}), full, "expected al-c and al-d in the two slots, and al-b not asked for while they are held")
	require.Equal(t, dispatchedIn(e.alpha, []string{"al-b", "al-c", "al-d", "al-b"}), e.openings(), "expected al-b asked for again once a slot is free")
}

// startedEpics is the epic of each scheduler.started line.
func (e *schedEnv) startedEpics() []any {
	e.t.Helper()
	epics := []any{}
	for _, l := range e.startLines() {
		if l.Action == "scheduler.started" {
			epics = append(epics, l.Data["epic"])
		}
	}
	return epics
}

func TestScheduler_takes_a_start_that_fails_with_its_tab_open_as_a_run_at_the_same_pass(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// standIn and text make "window new" fail with its window open.
		standIn, text string
		count         int
		opened        []string
		logged        []any
	}{
		{"rex fails, one at once", "fail-opened", "lost the reply", 1, []string{"al-a"}, []any{"al-a"}},
		{"rex fails, two at once", "fail-opened", "lost the reply", 2, []string{"al-a", "al-b"}, []any{"al-a", "al-b"}},
		{"rex names no window, one at once", "no-window-id", "", 1, []string{"al-a"}, []any{"al-a"}},
		{"rex names no window, two at once", "no-window-id", "", 2, []string{"al-a", "al-b"}, []any{"al-a", "al-b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, "linux", atOnce(tt.count))
			e.standIn(tt.standIn, tt.text)
			e.standIn("hold", "")
			e.beads(e.alpha, runA, runB, runC)
			e.knowProjects("al")
			e.switchOn()
			e.awaitCommand("window new")
			// The passes after the one under way read no beads, so what is
			// opened and logged is that one's.
			e.put(filepath.Join(e.alpha, ".listfail"), lockedDB)

			e.removeStandIn("hold")
			e.settle()

			require.Equal(t, dispatchedIn(e.alpha, tt.opened), e.openings(), "expected no more tabs than the count")
			require.Equal(t, tt.logged, e.startedEpics(), "expected each open tab logged as a run by the pass that opened it")
		})
	}
}

// No tab is listed, but rex may still open it, so it is no refusal.
func TestScheduler_ends_a_pass_when_rex_does_not_answer_a_start_in_time(t *testing.T) {
	t.Parallel()
	// The test waits this out. It is long enough for the calls before the one
	// held.
	e := newScheduler(t, "linux", atOnce(1), func(s *rexSetup) { s.rex.Limit = time.Second })
	// Held before it opens its window.
	e.standIn("hold", "")
	e.beads(e.alpha, runA, runB, runC)
	e.knowProjects("al")
	e.switchOn()
	e.awaitCommand("window new")
	// The passes after the one under way read no beads, so ask for nothing.
	e.put(filepath.Join(e.alpha, ".listfail"), lockedDB)

	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a"}), e.openings(), "expected no tab asked for after the one rex did not answer for")
}

func TestScheduler_ends_a_pass_when_it_cannot_list_the_tabs_after_a_failed_start(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(2))
	// The tabs can be listed until the first one is asked for.
	e.standIn("window-breaks-ls", "rex is not running")
	e.standIn("fail-opened", "lost the reply")
	e.beads(e.alpha, runA, runB, runC)
	e.knowProjects("al")

	e.switchOn()
	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a"}), e.openings(), "expected no tab after the one that cannot be looked for")
}

func TestScheduler_opens_no_further_tab_of_a_pass_once_switched_off_during_it(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(3))
	e.standIn("hold", "")
	e.beads(e.alpha, runA, runB, runC)
	e.knowProjects("al")
	e.switchOn()
	e.awaitCommand("window new")

	e.press(false)
	e.removeStandIn("hold")
	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a"}), e.openings(), "expected only the tab rex was on at the switch off")
}

func TestScheduler_counts_a_run_it_logs_late_before_it_fills_the_free_slots(t *testing.T) {
	t.Parallel()
	e := switchedOn(t, 2, []readyBead{runA})
	e.dieBefore("session.started")
	e.beads(e.alpha, runA, runB, runC)

	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b"}), e.openings(), "expected one slot left beside al-a's run")
}

func TestScheduler_starts_no_further_run_once_it_cannot_log_a_start(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(3))
	e.beads(e.alpha, runA, runB, runC)
	e.knowProjects("al")
	// The log takes the switch and no line after it.
	e.log.onAppend = func() { e.log.fail = true }

	e.switchOn()
	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a"}), e.openings(), "expected no tab after the one whose run cannot be logged")
}

func TestScheduler_keeps_the_slots_of_its_unfinished_runs_over_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := switchedOn(t, 2, []readyBead{runA, runB, runC}, dailyLog)
	e.startNewFile()
	e.reboot()

	e.settle()

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b"}), e.openings(), "expected both runs to hold their slots still")
}

// readyEpics is n ready epics, the first of the highest priority, and their ids.
func readyEpics(n int) (beads []readyBead, ids []string) {
	for i := range n {
		id := "al-" + strconv.Itoa(100+i)
		beads, ids = append(beads, epic(id, "An epic", 1)), append(ids, id)
	}
	return beads, ids
}

func TestScheduler_given_no_count_has_as_many_runs_at_once_as_the_machines_CPUs_give(t *testing.T) {
	t.Parallel()
	count := scheduler.MaxRuns(runtime.NumCPU())
	beads, ids := readyEpics(count + 1)

	e := switchedOn(t, 0, beads)

	require.Equal(t, dispatchedIn(e.alpha, ids[:count]), e.openings(), "expected %d tabs and no more", count)
}
