// What the list of what holds the backlog back says of a bead by what the
// scheduler knows of it, after its passes: the story's examples. Which reason
// comes first is in internal/backlog, and what the scheduler hands it in
// internal/backlog/scheduler.

package server_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// al1 is a story with no parent, marked ready, that al-2 waits for.
var (
	al1 = ofType("story", readyStory("al-1"))
	al2 = blockedBy("al-1", unlabelled(ofType("story", readyStory("al-2"))))
)

// backlogLines returns, by id, what the line of each entry of the list says of
// its standing.
func (e *env) backlogLines() map[string]string {
	e.t.Helper()
	got := e.exec(jsonRequest("GET", "/api/backlog", "", ""))
	var reply struct {
		Holding []struct {
			ID     string `json:"id"`
			State  string `json:"state"`
			Reason string `json:"reason"`
		} `json:"holding"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &reply), "expected the list of %s", got.body)
	lines := map[string]string{}
	for _, entry := range reply.Holding {
		lines[entry.ID] = entry.State + ": " + entry.Reason
	}
	return lines
}

// noSlotFree is a scheduler with 0 slots, switched on with al-1 and al-2, whose
// first pass is done.
func noSlotFree(t *testing.T) *schedEnv {
	t.Helper()
	e := newScheduler(t, "linux")
	e.setSlots(0)
	e.beads(e.alpha, al1, al2)
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	return e
}

// linesOfAl1 is the list of al-1 alone, saying that.
func linesOfAl1(line string) map[string]string { return map[string]string{"al-1": line} }

func TestBacklog_a_marked_bead_with_no_free_slot_waits_for_one(t *testing.T) {
	t.Parallel()
	e := noSlotFree(t)

	got := e.backlogLines()

	require.Equal(t, linesOfAl1("waiting: for a slot"), got, "expected al-1 waiting for a slot")
}

func TestBacklog_a_marked_bead_waits_while_the_scheduler_is_off(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, al1, al2)
	e.knowProjects("al")

	got := e.backlogLines()

	require.Equal(t, linesOfAl1("waiting: the scheduler is off"), got, "expected al-1 waiting for the switch")
}

func TestBacklog_a_refused_start_is_said_also_after_a_pass_that_does_not_try_it(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.standIn("fail-window", "no space left")
	e.beads(e.alpha, al1, al2)
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	refused := e.backlogLines()
	e.setSlots(0)

	e.settle()

	want := linesOfAl1("stuck: could not be started: no space left")
	require.Equal(t, want, refused, "expected why the start was refused")
	require.Equal(t, want, e.backlogLines(), "expected it kept with no slot free")
}

func TestBacklog_a_bead_the_scheduler_started_is_running_until_its_run_is_over(t *testing.T) {
	t.Parallel()
	e := switchedOn(t, 1, []readyBead{al1, al2})
	e.awaitStarts(1)
	going := e.backlogLines()
	e.record(e.alpha, "al-1", landed)

	e.logStatus("al-1", "landed")

	require.Equal(t, linesOfAl1("running: in progress"), going, "expected al-1 running")
	require.Equal(t, linesOfAl1("stuck: was started before"), e.backlogLines(), "expected al-1 not to be started again")
}

func TestBacklog_a_marked_bead_of_a_project_docket_cannot_start_sessions_in_is_stuck(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	gamma := e.project(filepath.Join(e.root, "elsewhere", "gamma"), "ga")
	e.beads(gamma, ofType("story", readyStory("ga-1")))
	e.knowProjects("al", "ga")

	got := e.backlogLines()

	require.Equal(t, map[string]string{"ga-1": "stuck: sessions cannot be started in its project"}, got, "expected ga-1 stuck")
}

func TestBacklog_says_nothing_of_where_sessions_can_start_while_the_workspace_cannot_be_listed(t *testing.T) {
	t.Parallel()
	e := noSlotFree(t)
	// Its folders can still be entered, so only the listing fails.
	require.NoError(t, os.Chmod(e.workspace, 0o100), "setup: make the workspace unlistable")
	t.Cleanup(func() { require.NoError(t, os.Chmod(e.workspace, 0o700), "cleanup: the workspace listable again") })

	got := e.backlogLines()

	require.Equal(t, linesOfAl1(": "), got, "expected al-1 listed with no state or reason")
}

func TestBacklog_a_marked_bead_without_the_projects_prefix_is_never_started(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, ofType("story", readyStory("zz-1")))
	e.knowProjects("al")

	got := e.backlogLines()

	require.Equal(t, map[string]string{"zz-1": "stuck: docket never starts it"}, got, "expected zz-1 stuck")
}

// A log write that hangs holds the server's lock, as a units scan does.
func TestBacklog_says_the_standing_of_a_marked_bead_without_waiting_for_the_servers_lock(t *testing.T) {
	t.Parallel()
	e := noSlotFree(t)
	held, free := make(chan struct{}), make(chan struct{})
	e.log.fail = true
	e.log.onFail = sync.OnceFunc(func() {
		close(held)
		<-free
	})
	var asking sync.WaitGroup
	asking.Go(func() {
		// It is let go as the test ends, which may end its request too: only that
		// it holds the lock matters.
		if _, err := e.tryExec(asksRequest(okCall(okAsk("Which disk?")))); err != nil {
			t.Log(err)
		}
	})
	t.Cleanup(func() {
		close(free)
		asking.Wait()
	})
	requireClosed(t, held, "expected the ask to reach the log")

	got := e.backlogLines()

	require.Equal(t, linesOfAl1("waiting: for a slot"), got, "expected al-1 answered while the lock is held")
}

// The ask has the log name alpha, so that the backlog shows it by its own
// reads: no pass runs after the restart, and nothing asks for the board, which
// scans.
func TestBacklog_after_a_restart_says_what_the_log_holds_of_the_scheduler_before_any_scan(t *testing.T) {
	t.Parallel()
	e := noSlotFree(t)
	e.asks("s1")

	e.restarted()

	require.Eventually(t, func() bool {
		got, err := e.tryExec(jsonRequest("GET", "/api/backlog", "", ""))
		return err == nil && strings.Contains(got.body, `"id":"al-1"`)
	}, passLimit, 20*time.Millisecond, "expected al-1 to be listed")
	require.Equal(t, linesOfAl1("waiting: for a slot"), e.backlogLines(), "expected the switch of the log")
}

func TestBacklog_after_a_restart_says_that_a_bead_was_started_before_only_once_the_units_are_read(t *testing.T) {
	t.Parallel()
	e := switchedOn(t, 1, []readyBead{al1, al2})
	e.awaitStarts(1)
	e.record(e.alpha, "al-1", landed)
	e.logStatus("al-1", "landed")
	e.asks("s1")

	e.restarted()

	require.Eventually(t, func() bool {
		got, err := e.tryExec(jsonRequest("GET", "/api/backlog", "", ""))
		return err == nil && strings.Contains(got.body, `"id":"al-1"`)
	}, passLimit, 20*time.Millisecond, "expected al-1 to be listed")
	unread := e.backlogLines()
	e.knowProjects("al")
	require.Equal(t, linesOfAl1(": "), unread, "expected no state before the units are read")
	require.Equal(t, linesOfAl1("stuck: was started before"), e.backlogLines(), "expected it once they are")
}

func TestBacklog_after_a_restart_a_bead_started_before_is_said_to_have_been(t *testing.T) {
	t.Parallel()
	e := switchedOn(t, 1, []readyBead{al1, al2})
	e.awaitStarts(1)
	e.record(e.alpha, "al-1", landed)
	e.logStatus("al-1", "landed")

	e.restarted()
	e.knowProjects("al")

	require.Equal(t, linesOfAl1("stuck: was started before"), e.backlogLines(), "expected what the log holds of the run")
}
