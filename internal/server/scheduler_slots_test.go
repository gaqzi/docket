// How many runs the scheduler has unfinished at once, and the owner setting that
// number with POST /api/scheduler/slots. Black-box: a higher number starting work
// at once, and a number docket cannot take. The rest here is what a running
// server shows: the board, a change sent twice, a new log file and a restart, and
// the count of a server given none. A pass that fills the free slots in priority
// order, and then one test for each rule of a pass: which runs hold a slot, a
// start rex refuses, a start that fails with its tab open, a start rex does not
// answer in time, tabs that cannot be listed after a failed start, a start logged
// late, a start that cannot be logged, a switch off during a pass, and the runs
// over a new log file and a restart. A lower number, 0, a number lowered during a
// pass, which numbers are taken, what holds for a number on the machine's cores
// and the count for its CPUs are rules of backlog/scheduler. schedEnv is that of
// scheduler_test.go.

package server_test

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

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

// slotsRequest is the page p1 posting the body as the number of slots, under a
// change id of its own.
func (e *schedEnv) slotsRequest(body string) request {
	e.sets++
	return changed("p1:n"+strconv.Itoa(e.sets), pageRequest("/api/scheduler/slots", body))
}

func (e *schedEnv) setSlots(n int) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(e.slotsRequest(`{"slots":`+strconv.Itoa(n)+`}`)), 200)
}

// slotsLines is the log's scheduler.slots lines.
func (e *schedEnv) slotsLines() []loggedLine {
	e.t.Helper()
	return slices.DeleteFunc(e.lines(), func(l loggedLine) bool { return l.Action != "scheduler.slots" })
}

// slotsShown is the slots of the board's scheduler, as decoded.
func slotsShown(of, cores float64) map[string]any {
	return map[string]any{"of": of, "cores": cores, "taken": 0.0}
}

// ofAndCores is the decoded slots without what is taken and held, which follow
// the passes.
func ofAndCores(slots any) map[string]any {
	shown, _ := slots.(map[string]any)
	return map[string]any{"of": shown["of"], "cores": shown["cores"]}
}

// threeStarted is a scheduler on 16 cores, set to 3 slots, that has started
// al-a, al-b and al-c, all unfinished, with al-d ready and never started.
func threeStarted(t *testing.T, change ...func(*rexSetup)) *schedEnv {
	t.Helper()
	e := newScheduler(t, "linux", change...)
	e.beads(e.alpha, runA, runB, runC)
	e.knowProjects("al")
	e.switchOn()
	e.setSlots(3)
	e.awaitStarts(3)
	e.beads(e.alpha, runA, runB, runC, runD)
	return e
}

func TestScheduler_set_to_a_higher_number_of_slots_starts_work_at_once(t *testing.T) {
	t.Parallel()
	e := threeStarted(t)

	e.setSlots(4)
	// No pass is sent, so the tab is one the change itself asked for.
	e.awaitStarts(4)

	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b", "al-c", "al-d"}), e.openings(), "expected one tab, for al-d")
	require.Equal(t, []loggedLine{
		{"p1", "scheduler.slots", map[string]any{"slots": 3.0, "change": "p1:n1"}},
		{"p1", "scheduler.slots", map[string]any{"slots": 4.0, "change": "p1:n2"}},
	}, e.slotsLines(), "expected one line for each number, tagged with the page's id")
	require.Equal(t, ofAndCores(slotsShown(4, 16)), ofAndCores(e.schedulerShown()["slots"]), "expected the board to show 4 slots of 16 cores")
}

func TestScheduler_refuses_a_number_of_slots_it_cannot_take_and_keeps_the_one_that_holds(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.setSlots(3)

	got := e.exec(e.slotsRequest(`{"slots":17}`))

	e.requireJSON(`{"error":"a whole number from 0 to 16"}`, got, 400)
	require.Len(t, e.slotsLines(), 1, "expected no line for the refused number")
	require.Equal(t, ofAndCores(slotsShown(3, 16)), ofAndCores(e.schedulerShown()["slots"]), "expected 3 to hold still")
}

func TestScheduler_number_of_slots_sent_twice_with_one_change_id_is_logged_once(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	r := e.slotsRequest(`{"slots":3}`)

	first := e.exec(r)
	second := e.exec(r)

	require.Equal(t, []reply{{200, "{}"}, {200, "{}"}}, []reply{first, second}, "expected both answered as done")
	require.Len(t, e.slotsLines(), 1, "expected one line")
}

func TestScheduler_shows_the_slots_on_the_board_in_every_reply(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, path string
	}{
		{"the whole board", "/api/snapshot"},
		{"the changes since the last line, which are none", "/api/snapshot?since=1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, "linux")
			e.setSlots(3)

			got := e.do("GET", tt.path, "", "")

			require.Equal(t, 200, got.status, "expected the board, got %s", got.body)
			require.Equal(t, map[string]any{"on": false, "runs": []any{}, "slots": slotsShown(3, 16)}, decodeMap(t, got.body)["scheduler"], "expected the slots in the reply")
		})
	}
}

func TestScheduler_keeps_the_number_of_slots_over_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := threeStarted(t, dailyLog)
	e.settle()
	e.startNewFile()
	e.reboot()

	e.settle()

	require.Equal(t, ofAndCores(slotsShown(3, 16)), ofAndCores(e.schedulerShown()["slots"]), "expected the number set still to hold")
	require.Equal(t, dispatchedIn(e.alpha, []string{"al-a", "al-b", "al-c"}), e.openings(), "expected no tab, as no slot is free")
}

func TestScheduler_given_no_number_has_half_as_many_slots_as_cores(t *testing.T) {
	t.Parallel()
	beads, ids := readyEpics(9)

	e := switchedOn(t, 0, beads)

	require.Equal(t, dispatchedIn(e.alpha, ids[:8]), e.openings(), "expected 8 tabs on 16 cores and no more")
	require.Equal(t, ofAndCores(slotsShown(8, 16)), ofAndCores(e.schedulerShown()["slots"]), "expected the board to show them")
	require.Empty(t, e.slotsLines(), "expected no line for a number nobody set")
}
