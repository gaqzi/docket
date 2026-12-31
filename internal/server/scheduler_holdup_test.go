// What the board says of the slots that are taken and of what keeps the free
// ones empty: the first scenario of the owner's story as written, a refused
// start, a project that cannot be read, a workspace that cannot be listed, a
// prefix still looked up, a pass that stops early, the switch off and a slot
// freed between passes. Under which reason each bead counts, in the
// story's other scenarios too, is a rule of internal/backlog/scheduler, and the
// words of the line are the page's.

package server_test

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
	"docket/internal/testsetup"
)

// slotsOnBoard is the slots of the board's scheduler, as decoded.
func (e *schedEnv) slotsOnBoard() any {
	e.t.Helper()
	return e.schedulerShown()["slots"]
}

// heldShown is what a pass found, as decoded: the counts, 0 for those not
// given.
func heldShown(more map[string]any) map[string]any {
	held := map[string]any{"waiting": 0.0, "startedBefore": 0.0, "workedOn": 0.0, "onHold": 0.0,
		"inUnmarkedEpic": 0.0, "noMarkedSubEpic": 0.0, "storyBesideSubEpics": 0.0, "emptyEpic": 0.0,
		"startable": 0.0, "unreadable": []any{}}
	maps.Copy(held, more)
	return held
}

// eightSlots is the slots of a board with 8 of them.
func eightSlots(taken float64, held map[string]any) map[string]any {
	return map[string]any{"of": 8.0, "cores": 16.0, "taken": taken, "held": held}
}

// takenAndOf is the decoded slots' taken and of.
func takenAndOf(slots any) map[string]any {
	shown, _ := slots.(map[string]any)
	return map[string]any{"of": shown["of"], "taken": shown["taken"]}
}

// eightSlotsTaken is takenAndOf of a board with 8 slots.
func eightSlotsTaken(taken float64) map[string]any {
	return map[string]any{"of": 8.0, "taken": taken}
}

var fiveRuns = []readyBead{
	epic("al-1", "One", 0), epic("al-2", "Two", 0), epic("al-3", "Three", 0), epic("al-4", "Four", 0), epic("al-5", "Five", 0),
}

// fiveRunning is a scheduler with 8 slots, switched on, that has started the
// five runs, which are unfinished.
func fiveRunning(t *testing.T) *schedEnv {
	t.Helper()
	return switchedOn(t, 8, fiveRuns)
}

// numbered is n stories with no parent, marked ready, from al-<first>.
func numbered(first, n int) (beads []readyBead) {
	for i := range n {
		beads = append(beads, ofType("story", readyStory("al-"+strconv.Itoa(first+i))))
	}
	return beads
}

// readyStory is a marked story of priority 2.
func readyStory(id string) readyBead { return epic(id, id, 2) }

// listing makes alpha's bd list the beads beside the five runs, of which it
// says that only the ready ones are ready.
func (e *schedEnv) listing(listed, ready []readyBead) {
	e.t.Helper()
	e.beads(e.alpha, append(append([]readyBead{}, fiveRuns...), listed...)...)
	e.put(filepath.Join(e.alpha, ".ready.json"), mustJSONString(ready))
}

func TestScheduler_shows_how_many_slots_are_taken_and_why_a_free_one_starts_nothing(t *testing.T) {
	t.Parallel()
	ended := []readyBead{ofType("story", readyStory("al-6")), ofType("story", readyStory("al-7"))}
	owners := ofType("story", readyStory("al-8"))
	e := switchedOn(t, 8, append(append([]readyBead{}, fiveRuns...), ended...))
	e.record(e.alpha, "al-6", "standing: working\nstate: failed\nwhy: tests fail\n")
	e.record(e.alpha, "al-7", "standing: working\nstate: failed\nwhy: tests fail\n")
	e.settle()
	e.removeRecord(e.alpha, "al-6")
	e.removeRecord(e.alpha, "al-7")
	e.dropUnit("al-6")
	e.dropUnit("al-7")
	e.record(e.alpha, "al-8", working)
	e.logStatus("al-8", "working")
	e.listing(append(append(numbered(20, 14), ended...), owners), []readyBead{})

	e.settle()

	require.Equal(t, eightSlots(5, heldShown(map[string]any{"waiting": 14.0, "startedBefore": 2.0, "workedOn": 1.0})), e.slotsOnBoard(),
		"expected these slots on the board")
}

func TestScheduler_names_a_start_rex_refuses_on_the_board(t *testing.T) {
	t.Parallel()
	e := fiveRunning(t)
	e.standIn("fail-window", "no space left")
	refused := ofType("story", epic("al-g", "Icons", 1))
	e.listing([]readyBead{refused}, []readyBead{refused})

	e.settle()

	require.Equal(t, eightSlots(5, heldShown(map[string]any{"refused": map[string]any{"id": "al-g", "why": "no space left"}})),
		e.slotsOnBoard(), "expected al-g named")
}

func TestScheduler_names_a_run_whose_envrc_does_not_load_on_the_board_with_what_it_printed(t *testing.T) {
	t.Parallel()
	direnv := testsetup.LinkStandInDirenv(t, t.TempDir())
	e := newScheduler(t, "linux", atOnce(8), func(s *rexSetup) { s.opts = append(s.opts, server.WithDirenv(direnv)) })
	allow(t, e.alpha, "echo TOKEN is not set >&2; exit 1\n")
	e.beads(e.alpha, phone)
	e.knowProjects("al")
	e.switchOn()
	require.Eventually(t, func() bool { return strings.Contains(e.stderr.String(), "did not load") }, 10*time.Second, 10*time.Millisecond, "expected the load to fail")

	e.settle()

	require.Equal(t, eightSlots(0, heldShown(map[string]any{"refused": map[string]any{"id": "al-e", "why": "the .envrc in " + e.alpha + " did not load:\nTOKEN is not set"}})),
		e.slotsOnBoard(), "expected al-e named")
}

func TestScheduler_names_the_project_whose_beads_it_cannot_read_on_the_board(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(8))
	shop := e.project(filepath.Join(e.workspace, "shop"), "sh")
	e.put(filepath.Join(shop, ".listfail"), lockedDB)
	e.beads(e.alpha, fiveRuns...)
	e.knowProjects("al", "sh")

	e.switchOn()
	e.settle()

	require.Equal(t, eightSlots(5, heldShown(map[string]any{"unreadable": []any{"shop"}})), e.slotsOnBoard(), "expected shop named")
}

func TestScheduler_says_on_the_board_why_it_could_not_look_for_work(t *testing.T) {
	t.Parallel()
	e := fiveRunning(t)
	e.standIn("fail-window-ls", "no server running")

	e.settle()

	require.Equal(t, eightSlots(5, map[string]any{"failed": "rex could not list the windows of session docket: no server running"}),
		e.slotsOnBoard(), "expected why, and nothing else")
}

func TestScheduler_says_on_the_board_that_it_could_not_list_the_workspace(t *testing.T) {
	t.Parallel()
	e := fiveRunning(t)
	// Its folders can still be entered, so only the listing fails.
	require.NoError(t, os.Chmod(e.workspace, 0o100), "setup: make the workspace unlistable")
	t.Cleanup(func() { require.NoError(t, os.Chmod(e.workspace, 0o700), "cleanup: the workspace listable again") })

	e.settle()

	require.Equal(t, eightSlots(5, map[string]any{"failed": "cannot list the projects in " + e.workspace + ": open " + e.workspace + ": permission denied"}),
		e.slotsOnBoard(), "expected why, and nothing else")
}

func TestScheduler_gives_no_reason_on_the_board_while_a_prefix_is_looked_up(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(8))
	shop := e.failingProject(filepath.Join(e.workspace, "shop"), "sh", ".holdprefix", "")
	// Its lookup is held to the end, and the pass reads none of its beads.
	e.failingProject(filepath.Join(e.root, "elsewhere", "gamma"), "ga", ".holdprefix", "")
	e.beads(e.alpha, fiveRuns...)
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	looking := e.slotsOnBoard()
	require.NoError(t, os.Remove(filepath.Join(shop, ".holdprefix")), "setup: let the lookup end")
	e.knowProjects("al", "sh")

	e.settle()

	require.Equal(t, map[string]any{"of": 8.0, "cores": 16.0, "taken": 5.0}, looking, "expected the counts of slots only")
	require.Equal(t, eightSlots(5, heldShown(nil)), e.slotsOnBoard(), "expected what the later pass found")
}

func TestScheduler_frees_the_slot_of_a_run_ready_to_land_on_the_board_before_a_pass(t *testing.T) {
	t.Parallel()
	e := fiveRunning(t)
	e.record(e.alpha, "al-1", done)

	e.logStatus("al-1", "done")

	require.Equal(t, eightSlotsTaken(4), takenAndOf(e.slotsOnBoard()), "expected the slot free")
}

func TestScheduler_shows_no_reason_on_the_board_once_switched_off(t *testing.T) {
	t.Parallel()
	e := fiveRunning(t)
	e.settle()

	e.press(false)

	require.Equal(t, map[string]any{"of": 8.0, "cores": 16.0, "taken": 5.0}, e.slotsOnBoard(), "expected the counts of slots only")
}
