// Black-box budget: a run that posted idle is typed "continue" into at a pass
// 20 minutes on is the happy path, and rex refusing to type, a row of the
// replies of rex that cannot be typed with, the unhappy one. Each further rule
// is a test or a few: the scheduler switched off, what the live scan says of the
// run's unit, a card posted before any scan, what holds the typing back, a land
// being typed and a tab that is gone, a stop, a line that cannot be written, the
// flag and when it goes, and a restart. Which runs are stalled, and when each is
// nudged and flagged, are rules of internal/backlog/scheduler. schedEnv is
// that of scheduler_test.go.
//
// The log's clock is the test's, and each pass is sent the instant it is of.
// A log dated so cannot start a new file, so the tests that do date their lines
// by the time of day and send passes of an instant ahead of it.

package server_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
)

var (
	tenOClock    = time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	twentyPast   = time.Date(2020, 1, 1, 10, 20, 0, 0, time.UTC)
	twentyOne    = time.Date(2020, 1, 1, 10, 21, 0, 0, time.UTC)
	nearlyDue    = time.Date(2020, 1, 1, 10, 40, 59, 0, time.UTC)
	fortyPast    = time.Date(2020, 1, 1, 10, 40, 0, 0, time.UTC)
	fortyOne     = time.Date(2020, 1, 1, 10, 41, 0, 0, time.UTC)
	nudgeTyping  = typingCalls("block:b1", "continue")[1:]
	nudgePasted  = nudgeTyping[:1]
	nudgeEntered = nudgeTyping[1:]
)

// runEnv is a scheduler that has started al-e, with claude-7 reported in from
// the run's tab.
type runEnv struct {
	*schedEnv

	// logged dates the log's lines, nil where the time of day does.
	logged   *testClock
	tabLabel string
}

// runOn is a runEnv. before, unless nil, runs before the run starts.
func runOn(t *testing.T, before func(*schedEnv), change ...func(*rexSetup)) *runEnv {
	t.Helper()
	e := newScheduler(t, "linux", append([]func(*rexSetup){func(s *rexSetup) { s.logDir = filepath.Dir(s.home) }}, change...)...)
	e.beads(e.alpha, phone)
	e.knowProjects("al")
	if before != nil {
		before(e)
	}
	e.switchOn()
	e.awaitStarts(1)
	runningFile(t, e.sessions, "claude-7")
	tabLabel := after(e.windowsAsked()[0], "docket")
	e.requireOK(e.reportIn("claude-7", tabLabel))
	return &runEnv{schedEnv: e, tabLabel: tabLabel}
}

// startedRun is runOn with the log dated by the test, at ten o'clock.
func startedRun(t *testing.T, before func(*schedEnv)) *runEnv {
	t.Helper()
	logged := &testClock{held: tenOClock}
	e := runOn(t, func(e *schedEnv) {
		// So that the pass the switch asks for is of ten o'clock too.
		e.clock.hold(tenOClock)
		if before != nil {
			before(e)
		}
	}, func(s *rexSetup) { s.logNow = logged.Now })
	e.logged = logged
	return e
}

// anHourOn is an instant at which what was logged by now is long past due.
func anHourOn() time.Time { return time.Now().Add(time.Hour) }

// idleAt has claude-7 say at the time that it is idle.
func (e *runEnv) idleAt(at time.Time) {
	e.t.Helper()
	e.logged.hold(at)
	e.says("claude-7", idle)
}

// settleAt returns once a pass of the instant, begun after the call, is done.
// The one after it may still run.
func (e *runEnv) settleAt(at time.Time) {
	e.t.Helper()
	e.passAt(at)
	e.passAt(at)
}

// typedAfter is the calls of rex after the first n that type into a tab.
func (e *runEnv) typedAfter(n int) [][]string {
	e.t.Helper()
	return slices.DeleteFunc(e.rexCallsAfter(n), func(c []string) bool { return c[0] != "send" && c[0] != "send-key" })
}

// nudgeLines is the log's scheduler.pasted and scheduler.nudged lines.
func (e *runEnv) nudgeLines() []loggedLine {
	e.t.Helper()
	return slices.DeleteFunc(append([]loggedLine{}, e.lines()...), func(l loggedLine) bool {
		return l.Action != "scheduler.pasted" && l.Action != "scheduler.nudged"
	})
}

func (e *runEnv) nudgedLine() loggedLine {
	return loggedLine{"scheduler", "scheduler.nudged", map[string]any{"epic": "al-e", "token": e.tabLabel}}
}

func pasteLine() loggedLine {
	return loggedLine{"scheduler", "scheduler.pasted", map[string]any{"epic": "al-e", "block": "block:b1", "text": "continue"}}
}

// flag is the flag of the board's only run, nil when it has none.
func (e *runEnv) flag() any {
	e.t.Helper()
	runs, ok := e.schedulerShown()["runs"].([]any)
	require.True(e.t, ok && len(runs) == 1, "expected the board to hold one run, got %v", runs)
	run, ok := runs[0].(map[string]any)
	require.True(e.t, ok, "expected the run to be an object, got %v", runs[0])
	return run["flag"]
}

func stalledFlag(at string) map[string]any {
	return map[string]any{"kind": "idle after nudge", "at": at}
}

// nudgedAt is the time of the log's scheduler.nudged line as a flag says it.
func (e *runEnv) nudgedAt() string {
	e.t.Helper()
	raw, err := os.ReadFile(e.path)
	require.NoError(e.t, err, "expected the log to be read")
	for text := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var l log.Line
		require.NoError(e.t, json.Unmarshal([]byte(text), &l), "expected a JSON line, got %q", text)
		if l.Action == "scheduler.nudged" {
			return l.At.UTC().Format(time.RFC3339)
		}
	}
	require.Fail(e.t, "expected a scheduler.nudged line in the log")
	return ""
}

func TestScheduler_types_continue_into_a_run_that_sat_idle_for_20_minutes_and_nudges_it_once(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	calls := len(e.rexCalls())
	e.logged.hold(twentyPast)

	e.settleAt(twentyPast)
	e.settleAt(fortyPast)

	require.Equal(t, nudgeTyping, e.typedAfter(calls), "expected continue typed into the run's tab, once")
	require.Equal(t, []loggedLine{e.nudgedLine()}, e.nudgeLines(), "expected the nudge logged")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

func TestScheduler_says_that_it_cannot_type_the_nudge_and_tries_again_at_the_next_pass(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// file of the stand-in rex, and what it holds.
		file, content string
		// refused is what rex is asked to type in three passes while it cannot,
		// and mended what it is asked once it can.
		refused, mended [][]string
		// pasted is the lines of the paste, logged before rex can type.
		pasted []loggedLine
	}{
		{"rex refuses the text", "fail-send", "Error: no server\n",
			slices.Concat(nudgePasted, nudgePasted, nudgePasted), nudgeTyping, []loggedLine{}},
		{"rex refuses Enter", "fail-send-key", "Error: no server\n",
			slices.Concat(nudgePasted, nudgeEntered, nudgeEntered, nudgeEntered), nudgeEntered, []loggedLine{pasteLine()}},
		{"no window list", "windows.json", `{}`, [][]string{}, nudgeTyping, []loggedLine{}},
		{"a window with no focused block", "windows.json", `{"windows":[{"window_id":"window:w1"}]}`,
			[][]string{}, nudgeTyping, []loggedLine{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedRun(t, nil)
			// A done unit's run is no longer checked for its tab.
			e.record(e.alpha, "al-e", done)
			e.idleAt(tenOClock)
			e.standIn(tt.file, tt.content)
			line := "scheduler cannot type into " + e.tabLabel + ": "
			calls := len(e.rexCalls())

			e.settleAt(twentyPast)
			e.passAt(twentyPast)
			// A refusal is the last thing its pass does, so that with all three
			// written no pass is still typing.
			awaitCount(t, 3, "refusals on stderr", func() (int, error) {
				return min(strings.Count(e.stderr.String(), line), 3), nil
			})
			said, while, refused := e.distinctStderr(), e.nudgeLines(), e.typedAfter(calls)
			mendedFrom := len(e.rexCalls())
			e.removeStandIn(tt.file)
			e.settleAt(twentyPast)

			require.Regexp(t, "^"+line+"[^\n]+$", strings.Join(said, "\n"), "expected why on stderr, at each pass")
			require.Equal(t, tt.refused, refused, "expected rex asked this while it cannot type")
			require.Equal(t, tt.pasted, while, "expected only a paste logged while rex cannot type")
			require.Equal(t, tt.mended, e.typedAfter(mendedFrom), "expected this typed once rex can type")
			require.Equal(t, slices.Concat(tt.pasted, []loggedLine{e.nudgedLine()}), e.nudgeLines(), "expected the nudge once rex can type")
		})
	}
}

func TestScheduler_switched_off_still_nudges_and_flags(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.press(false)
	e.idleAt(tenOClock)
	e.logged.hold(twentyPast)

	e.settleAt(twentyPast)
	e.settleAt(fortyPast)

	require.Equal(t, []loggedLine{e.nudgedLine()}, e.nudgeLines(), "expected the run nudged")
	require.Equal(t, stalledFlag("2020-01-01T10:20:00Z"), e.flag(), "expected the run flagged")
}

func TestScheduler_nudges_by_what_the_scan_says_of_the_runs_unit(t *testing.T) {
	t.Parallel()
	const onATime = "standing: blocked\nwaiting on: 2020-01-01T15:00:00Z\nwhy: usage\n"
	nothing := func(*schedEnv) {}
	// Logged as done, then away while the run starts.
	loggedBefore := func(e *schedEnv) {
		e.record(e.alpha, "al-e", done)
		e.logStatus("al-e", "done")
		e.removeRecord(e.alpha, "al-e")
	}
	tests := []struct {
		name string
		// before runs before the run starts, and given after.
		before, given func(e *schedEnv)
		nudged        int
	}{
		{"blocked on a time", nothing, func(e *schedEnv) { e.record(e.alpha, "al-e", onATime) }, 0},
		{"only an unchanged record from before the run", loggedBefore, func(e *schedEnv) { e.record(e.alpha, "al-e", done) }, 0},
		{"a unit of the same name in another project alone", nothing, func(e *schedEnv) {
			e.record(e.project(filepath.Join(e.workspace, "beta"), "be"), "al-e", working)
		}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedRun(t, tt.before)
			tt.given(e.schedEnv)
			e.idleAt(tenOClock)
			calls := len(e.rexCalls())

			e.settleAt(twentyPast)

			require.Len(t, e.typedAfter(calls), len(nudgeTyping)*tt.nudged, "expected the run nudged %d times", tt.nudged)
		})
	}
}

// shownUnit is what the board says of whether a unit's session runs.
type shownUnit struct {
	Unit    string `json:"unit"`
	Stopped bool   `json:"stopped"`
}

// awaitShown returns once the board shows the unit as said.
func (e *schedEnv) awaitShown(want shownUnit) {
	e.t.Helper()
	e.awaitScan("the board to show "+mustJSONString(want), func(body string) (bool, error) {
		var board struct {
			Units []shownUnit `json:"units"`
		}
		err := json.Unmarshal([]byte(body), &board)
		return slices.Contains(board.Units, want), err
	})
}

// unitWithLiveSession records al-e as blocked on the owner, by a session that
// runs.
func unitWithLiveSession(e *schedEnv) {
	e.t.Helper()
	liveSession(e.t, e.sessions, e.alpha)
	e.record(e.alpha, "al-e", blocked)
}

// unitWithDeadSession records al-e as blocked on the owner, by a session whose
// process has ended.
func unitWithDeadSession(e *schedEnv) {
	e.t.Helper()
	path := recordPath(e.alpha, "al-e")
	e.mkdir(filepath.Dir(path))
	e.put(path, "version: 1\nunit: al-e\nproject: "+e.alpha+"\ntitle: A unit\n"+blocked+
		"session: s-dead\nsession pid: "+strconv.Itoa(deadPID(e.t))+"\n")
}

func TestScheduler_nudges_a_run_whose_unit_is_blocked_waiting_on_the_owner(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		given   func(e *schedEnv)
		stopped bool
	}{
		{"its session running", unitWithLiveSession, false},
		{"and stopped", unitWithDeadSession, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedRun(t, nil)
			tt.given(e.schedEnv)
			e.idleAt(tenOClock)
			calls := len(e.rexCalls())

			e.settleAt(twentyPast)

			require.Equal(t, nudgeTyping, e.typedAfter(calls), "expected the run nudged")
			e.awaitShown(shownUnit{Unit: "al-e", Stopped: tt.stopped})
		})
	}
}

func TestScheduler_logs_a_done_unit_before_its_sessions_card_and_does_not_nudge_after_it(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.record(e.alpha, "al-e", done)
	lines := len(e.lines())

	e.requireOK(e.postCall(okCall(okAsk("Land al-e on main?")).with(func(c *call) { c.Session, c.Project = "claude-7", e.alpha })))
	logged := slices.DeleteFunc(e.newActions(lines), func(a string) bool { return a != "status" && a != "asks.posted" })
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("claude-7"))
	e.requireOK(e.claim("claude-7"))
	e.idleAt(tenOClock)
	calls := len(e.rexCalls())
	e.settleAt(twentyPast)

	require.Equal(t, []string{"status", "asks.posted"}, logged, "expected the status of the unit logged before the card")
	require.Empty(t, e.typedAfter(calls), "expected nothing typed")
	require.Nil(t, e.flag(), "expected no flag")
}

// waits and turnsDocketOff are what holds typing back.
func waits(e *runEnv) {
	e.t.Helper()
	e.says("claude-7", prompted)
}

func turnsDocketOff(e *runEnv) {
	e.t.Helper()
	e.turnsOff("claude-7")
}

func TestScheduler_types_and_logs_nothing_when_the_nudge_is_held_back_before_the_paste(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		hold func(e *runEnv)
	}{
		{"the session waits in its terminal", waits},
		{"docket is turned off in the session", turnsDocketOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedRun(t, nil)
			// A done unit's run is no longer checked for its tab.
			e.record(e.alpha, "al-e", done)
			e.idleAt(tenOClock)
			e.standIn("hold-window-ls", "")
			calls := len(e.rexCalls())
			e.passAt(twentyPast)
			e.awaitCalls(calls + 1)

			tt.hold(e)
			e.removeStandIn("hold-window-ls")
			e.settleAt(twentyPast)

			require.Empty(t, e.typedAfter(calls), "expected nothing typed")
			require.Empty(t, e.nudgeLines(), "expected nothing logged")
			require.Empty(t, e.stderr.String(), "expected nothing on stderr")
		})
	}
}

// pasteHeldBack has the pass of the instant, at which the nudge is due, paste
// the text, and hold run before its Enter.
func (e *runEnv) pasteHeldBack(due time.Time, hold func(e *runEnv)) {
	e.t.Helper()
	e.standIn("hold-send", "")
	e.passAt(due)
	e.awaitCommand("send -s")
	hold(e)
	e.removeStandIn("hold-send")
	e.settleAt(due)
}

func TestScheduler_presses_only_Enter_for_a_held_back_nudge_once_it_is_due_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		hold func(e *runEnv)
	}{
		{"the session waited in its terminal", waits},
		{"docket was turned off in the session", turnsDocketOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedRun(t, nil)
			e.idleAt(tenOClock)
			calls := len(e.rexCalls())
			e.pasteHeldBack(twentyPast, tt.hold)
			held, heldLines := e.typedAfter(calls), e.nudgeLines()

			e.idleAt(twentyOne)
			e.settleAt(nearlyDue)
			early := e.typedAfter(calls)
			e.settleAt(fortyOne)

			require.Equal(t, nudgePasted, held, "expected the text pasted and no Enter")
			require.Equal(t, []loggedLine{pasteLine()}, heldLines, "expected the paste logged")
			require.Equal(t, nudgePasted, early, "expected nothing typed before the nudge is due")
			require.Equal(t, nudgeTyping, e.typedAfter(calls), "expected pasted once, then Enter alone")
			require.Equal(t, []loggedLine{pasteLine(), e.nudgedLine()}, e.nudgeLines(), "expected the nudge logged")
			require.Empty(t, e.stderr.String(), "expected nothing on stderr")
		})
	}
}

func TestScheduler_presses_no_Enter_for_a_nudge_whose_session_ended_after_the_paste(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	calls := len(e.rexCalls())

	e.pasteHeldBack(twentyPast, func(e *runEnv) { e.ends("claude-7") })

	require.Equal(t, nudgePasted, e.typedAfter(calls), "expected the text pasted and no Enter")
	require.Equal(t, []loggedLine{pasteLine()}, e.nudgeLines(), "expected the paste logged and no nudge")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

// restartOnNewFile starts a new log file and restarts docket on it.
func (e *runEnv) restartOnNewFile() {
	e.t.Helper()
	e.startNewFile()
	e.reboot()
}

func TestScheduler_presses_only_Enter_for_a_nudge_pasted_before_a_restart_on_a_new_log_file(t *testing.T) {
	t.Parallel()
	e := runOn(t, nil, dailyLog)
	e.says("claude-7", idle)
	e.pasteHeldBack(anHourOn(), waits)
	e.restartOnNewFile()
	e.says("claude-7", idle)
	calls := len(e.rexCalls())

	e.settleAt(anHourOn())

	require.Equal(t, nudgeEntered, e.typedAfter(calls), "expected Enter alone")
	require.Equal(t, []loggedLine{e.nudgedLine()}, e.nudgeLines(), "expected the nudge logged in the new file")
}

func TestScheduler_after_a_restart_on_a_new_log_file_does_not_nudge_again_and_flags_the_run(t *testing.T) {
	t.Parallel()
	e := runOn(t, nil, dailyLog)
	e.says("claude-7", idle)
	e.settleAt(anHourOn())
	before, nudgedAt := e.nudgeLines(), e.nudgedAt()
	e.restartOnNewFile()
	calls := len(e.rexCalls())

	e.settleAt(anHourOn())

	require.Equal(t, []loggedLine{e.nudgedLine()}, before, "expected the run nudged")
	require.Empty(t, e.typedAfter(calls), "expected nothing typed")
	require.Equal(t, stalledFlag(nudgedAt), e.flag(), "expected the run flagged from its nudge")
}

func TestScheduler_after_a_restart_on_a_new_log_file_does_not_nudge_or_flag_a_done_unit_whose_card_was_answered(t *testing.T) {
	t.Parallel()
	e := runOn(t, nil, dailyLog)
	e.record(e.alpha, "al-e", done)
	e.requireOK(e.postCall(okCall(okAsk("Land al-e on main?")).with(func(c *call) { c.Session, c.Project = "claude-7", e.alpha })))
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("claude-7"))
	e.requireOK(e.claim("claude-7"))
	e.says("claude-7", idle)
	e.restartOnNewFile()
	calls := len(e.rexCalls())

	e.settleAt(anHourOn())

	require.Empty(t, e.typedAfter(calls), "expected nothing typed")
	require.Nil(t, e.flag(), "expected no flag")
}

func TestScheduler_types_nothing_while_a_land_is_being_typed(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	e.standIn("hold-send", "")
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-7/land", `{}`))
	e.awaitCommand("send -s")
	calls := len(e.rexCalls())

	e.settleAt(twentyPast)
	during := e.typedAfter(calls)
	e.removeStandIn("hold-send")
	got := e.received(land)

	require.Empty(t, during, "expected nothing typed beside the land")
	e.requireJSON(`{}`, got, 200)
}

func TestScheduler_types_nothing_into_a_tab_that_is_gone(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	e.listsTabs()
	calls := len(e.rexCalls())

	e.settleAt(twentyPast)

	require.Empty(t, e.typedAfter(calls), "expected nothing typed")
	require.Equal(t, []loggedLine{endedRun("al-e", tabGoneWhy)}, e.endings(), "expected the run ended")
}

func TestScheduler_finishes_and_logs_the_nudge_rex_is_on_at_a_stop(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, hold, asked string
	}{
		{"in the paste", "hold-send", "send -s"},
		{"in the Enter", "hold-send-key", "send-key -s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedRun(t, nil)
			e.idleAt(tenOClock)
			e.standIn(tt.hold, "")
			calls := len(e.rexCalls())
			e.passAt(twentyPast)
			e.awaitCommand(tt.asked)

			early := e.closeWhileHeld(tt.hold)

			require.False(t, early, "expected Close to wait for rex")
			require.Equal(t, nudgeTyping, e.typedAfter(calls), "expected the typing finished")
			require.Equal(t, []loggedLine{e.nudgedLine()}, e.nudgeLines(), "expected the nudge logged")
		})
	}
}

func TestScheduler_begins_no_nudge_once_the_server_is_stopping(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.record(e.alpha, "al-e", done)
	e.idleAt(tenOClock)
	calls := len(e.rexCalls())
	e.stopping()

	e.settleAt(twentyPast)

	require.Empty(t, e.typedAfter(calls), "expected nothing typed")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

func TestScheduler_does_not_type_again_a_nudge_it_cannot_log(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	calls := len(e.rexCalls())
	e.log.fail = true

	e.settleAt(twentyPast)
	e.settleAt(twentyPast)

	require.Equal(t, nudgeTyping, e.typedAfter(calls), "expected the nudge typed once")
	require.NotEmpty(t, e.stderr.String(), "expected the failure on stderr")
}

func TestScheduler_presses_only_Enter_for_a_held_back_nudge_whose_paste_it_could_not_log(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	calls := len(e.rexCalls())
	e.pasteHeldBack(twentyPast, func(e *runEnv) {
		waits(e)
		e.log.fail = true
	})
	e.log.fail = false

	e.idleAt(twentyOne)
	e.settleAt(fortyOne)

	require.Equal(t, nudgeTyping, e.typedAfter(calls), "expected pasted once, then Enter alone")
	require.Equal(t, []loggedLine{e.nudgedLine()}, e.nudgeLines(), "expected only the nudge logged")
}

// flaggedRun is a run nudged at twenty past that stayed idle, flagged by the
// pass of twenty minutes later.
func flaggedRun(t *testing.T) *runEnv {
	t.Helper()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	e.logged.hold(twentyPast)
	e.settleAt(twentyPast)
	e.settleAt(fortyPast)
	return e
}

func TestScheduler_flags_a_run_idle_again_20_minutes_after_its_nudge_and_types_nothing(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	e.logged.hold(twentyPast)
	e.settleAt(twentyPast)
	calls := len(e.rexCalls())
	e.says("claude-7", busy)
	e.idleAt(twentyPast)

	e.settleAt(fortyPast)

	require.Empty(t, e.typedAfter(calls), "expected nothing typed")
	shown := e.schedulerShown()
	shown["slots"] = ofAndCores(shown["slots"])
	require.Equal(t, map[string]any{"on": true, "runs": []any{map[string]any{
		"epic": "al-e", "title": "Phone app", "project": e.alpha, "token": e.tabLabel, "startedAt": "2020-01-01T10:00:00Z",
		"standing": "starting", "flag": stalledFlag("2020-01-01T10:20:00Z"),
	}}, "slots": ofAndCores(slotsShown(1, 16))}, shown, "expected the run flagged on the board")
}

func TestScheduler_leaves_the_flag_out_of_the_board_as_soon_as_its_cause_is_gone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		act  func(e *runEnv)
	}{
		{"busy", func(e *runEnv) { e.says("claude-7", busy) }},
		{"idle again, from another time", func(e *runEnv) {
			e.says("claude-7", busy)
			e.idleAt(fortyOne)
		}},
		{"a card posted", func(e *runEnv) {
			e.requireOK(e.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project = "claude-7", e.alpha })))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := flaggedRun(t)
			before := e.flag()

			tt.act(e)

			require.Equal(t, stalledFlag("2020-01-01T10:20:00Z"), before, "expected the run flagged")
			require.Nil(t, e.flag(), "expected no flag, with no pass in between")
		})
	}
}

func TestScheduler_flags_a_run_while_rex_cannot_list_its_windows(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	e.logged.hold(twentyPast)
	e.settleAt(twentyPast)
	e.standIn("fail-window-ls", "Error: no server\n")

	e.settleAt(fortyPast)

	require.Equal(t, stalledFlag("2020-01-01T10:20:00Z"), e.flag(), "expected the run flagged")
}
