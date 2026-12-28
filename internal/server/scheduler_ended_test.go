// A run that ended before it was ready to land: the black-box case is the first
// row of the runs that end, a failed unit whose slot goes to the next epic at
// the same pass. Each further rule is one test: the other ways a run ends, the
// runs that do not, a listing rex refuses, a reply with no window list or a window with no id, a
// successor's tab, the scheduler switched off, a new log file and a restart, a
// log that holds the end, and a stop. What a scheduler.ended line puts in scheduler.json is a rule of
// internal/backlog/scheduler. schedEnv is that of scheduler_test.go.

package server_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	// failed is the record of a unit that dispatch has stopped.
	failed     = "standing: blocked\nstate: failed\nwaiting on: human\nwhy: failed: suite fails on main\n"
	failedWhy  = "failed: suite fails on main"
	tabGoneWhy = "tab gone"
)

func endedRun(bead, why string) loggedLine {
	return loggedLine{"scheduler", "scheduler.ended", map[string]any{"epic": bead, "why": why}}
}

// endings is the log's scheduler.ended lines.
func (e *schedEnv) endings() []loggedLine {
	e.t.Helper()
	return slices.DeleteFunc(append([]loggedLine{}, e.lines()...), func(l loggedLine) bool { return l.Action != "scheduler.ended" })
}

// listsTabs has rex list the windows of the ids, and no other tab of a run.
func (e *schedEnv) listsTabs(ids ...string) {
	e.t.Helper()
	windows := []map[string]string{{"window_id": "window:other"}}
	for _, id := range ids {
		windows = append(windows, map[string]string{"window_id": id})
	}
	e.put(filepath.Join(e.rex, "windows.json"), mustJSONString(map[string]any{"windows": windows}))
}

// unitSays writes the record of the unit in alpha, none when fields is "".
func (e *schedEnv) unitSays(unit, fields string) {
	e.t.Helper()
	if fields != "" {
		e.record(e.alpha, unit, fields)
	}
}

// windowLists counts the times rex was asked for its windows.
func (e *schedEnv) windowLists() int {
	e.t.Helper()
	return strings.Count(strings.Join(e.commands(), "\n"), "window ls")
}

func TestScheduler_ends_a_failed_or_lost_run_and_starts_the_next_epic_at_the_same_pass(t *testing.T) {
	t.Parallel()
	listed := func(*schedEnv) {}
	sessionMissing := func(e *schedEnv) {
		e.standIn("ls.json", `{"sessions":[]}`)
		e.standIn("fail-window-ls", `session target "docket" not found`)
		e.standIn("window-ls-status", "3")
	}
	tests := []struct {
		name string
		// record is al-e's unit's, "" for no unit.
		record string
		// tabs are the windows of the run that rex lists.
		tabs []string
		rex  func(e *schedEnv)
		why  string
	}{
		{"its unit failed", failed, []string{"window:w1"}, listed, failedWhy},
		{"its tab gone while its unit works", working, nil, listed, tabGoneWhy},
		{"its tab gone with no unit yet", "", nil, listed, tabGoneWhy},
		{"its unit failed and its tab gone", failed, nil, listed, failedWhy},
		{"rex has no session docket", working, []string{"window:w1"}, sessionMissing, tabGoneWhy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			e.unitSays("al-e", tt.record)
			e.listsTabs(tt.tabs...)
			tt.rex(e)

			e.pass()
			e.awaitStarts(2)

			require.Equal(t, []loggedLine{endedRun("al-e", tt.why)}, e.endings(), "expected al-e's run ended")
			require.Equal(t, []opening{dispatched(e.alpha, "al-e"), dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f started")
		})
	}
}

func TestScheduler_looks_no_more_for_a_run_that_is_finished_or_ended(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// records are those of al-e's unit, each seen by a pass of its own; the
		// tab is gone from the last on.
		records []string
		want    []loggedLine
	}{
		{"done, never ended", []string{done}, []loggedLine{}},
		{"done, then working again, never ended", []string{done, working}, []loggedLine{}},
		{"done, then failed, never ended", []string{done, failed}, []loggedLine{}},
		{"failed, ended once", []string{failed}, []loggedLine{endedRun("al-e", failedWhy)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			e.beads(e.alpha, phone)
			e.recordsThenLosesItsTab(tt.records)
			asked := e.windowLists()

			e.settle()
			e.settle()

			require.Equal(t, tt.want, e.endings(), "expected these runs ended")
			require.Equal(t, asked, e.windowLists(), "expected rex asked for its windows no more")
			require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected al-e not started again")
		})
	}
}

// recordsThenLosesItsTab has passes see each record of al-e's unit in turn, with
// the run's tab gone by the last.
func (e *schedEnv) recordsThenLosesItsTab(records []string) {
	e.t.Helper()
	last := len(records) - 1
	for _, r := range records[:last] {
		e.record(e.alpha, "al-e", r)
		e.settle()
	}
	e.listsTabs()
	e.record(e.alpha, "al-e", records[last])
	e.settle()
}

func TestScheduler_ends_no_run_while_rex_cannot_list_its_windows_and_says_so_once_a_pass(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status string
		// message is what rex writes, and said how stderr shows it.
		message, said string
	}{
		{"not found with exit status 1", "1", `session target "docket" not found`, `session target "docket" not found`},
		{"exit status 3 for another reason", "3", "bad session target", "bad session target"},
		{"control characters", "1", "rex is \x1b[2Jnot\nrunning", `rex is \x1b[2Jnot\nrunning`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			e.standIn("window-ls-status", tt.status)
			e.standIn("fail-window-ls", tt.message)
			e.record(e.alpha, "al-e", failed)
			line := "scheduler cannot check the tabs of its runs: rex could not list the windows of session docket: " + tt.said + "\n"

			// The third is taken once the second is done, and may still run.
			e.pass()
			e.pass()
			e.pass()
			awaitCount(t, 3, "lines on stderr", func() (int, error) {
				return strings.Count(e.stderr.String(), line), nil
			})
			said, while := e.stderr.String(), e.endings()
			e.removeStandIn("fail-window-ls")
			e.settle()

			require.Equal(t, strings.Repeat(line, 3), said, "expected the line once for each pass, and no other")
			require.Empty(t, while, "expected no run ended while rex cannot list")
			require.Equal(t, []loggedLine{endedRun("al-e", failedWhy)}, e.endings(), "expected the run ended once rex lists")
		})
	}
}

func TestScheduler_takes_only_a_window_list_of_rex_as_showing_a_tab_gone(t *testing.T) {
	t.Parallel()
	const refused = `^scheduler cannot check the tabs of its runs: [^\n]+$`
	tests := []struct {
		name  string
		reply string
		// ready are the beads at the passes.
		ready  []readyBead
		ends   []loggedLine
		stderr string
	}{
		{"no window list", `{}`, []readyBead{phone, fonts}, []loggedLine{}, refused},
		{"a window list of null", `{"windows":null}`, []readyBead{phone, fonts}, []loggedLine{}, refused},
		{"a window with its id under another name", `{"windows":[{"id":"window:w1","label":"dk-1"}]}`, []readyBead{phone, fonts}, []loggedLine{}, refused},
		{"a window of null", `{"windows":[null]}`, []readyBead{phone, fonts}, []loggedLine{}, refused},
		{"a window of nothing after a whole one", `{"windows":[{"window_id":"window:other"},{}]}`, []readyBead{phone, fonts}, []loggedLine{}, refused},
		{"an empty window list", `{"windows":[]}`, []readyBead{phone}, []loggedLine{endedRun("al-e", tabGoneWhy)}, `^$`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			e.beads(e.alpha, tt.ready...)
			e.standIn("windows.json", tt.reply)

			e.settle()

			require.Equal(t, tt.ends, e.endings(), "expected these runs ended")
			require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected no further tab")
			require.Regexp(t, tt.stderr, strings.Join(e.distinctStderr(), "\n"), "expected this on stderr")
		})
	}
}

func TestScheduler_looks_for_the_tab_of_the_last_successor_of_its_runs_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedRun(t)
	e.restartFrom(logDir, "claude-7", "carry on with al-e.3")
	e.beads(e.alpha, phone)
	e.listsTabs("window:w2")

	e.settle()
	open := e.endings()
	e.listsTabs("window:w1")
	e.settle()

	require.Empty(t, open, "expected no run ended while the successor's tab is listed")
	require.Equal(t, []loggedLine{endedRun("al-e", tabGoneWhy)}, e.endings(), "expected the run ended with that tab gone")
}

func TestScheduler_switched_off_ends_a_failed_run_and_opens_no_tab(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	e.press(false)
	e.record(e.alpha, "al-e", failed)

	e.settle()

	require.Equal(t, []loggedLine{endedRun("al-e", failedWhy)}, e.endings(), "expected al-e's run ended")
	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected no further tab")
}

func TestScheduler_keeps_the_run_of_an_ended_session_whose_tab_is_open_also_after_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := startedPhone(t, dailyLog)
	e.requireOK(e.reportIn("claude-7", after(e.windowsAsked()[0], "docket")))
	e.ends("claude-7")
	e.startNewFile()
	e.reboot()

	e.settle()
	open := e.endings()
	e.beads(e.alpha, phone)
	e.listsTabs()
	e.settle()

	require.Empty(t, open, "expected no run ended while its tab is listed")
	require.Equal(t, []loggedLine{endedRun("al-e", tabGoneWhy)}, e.endings(), "expected the run ended with its tab gone")
}

func TestScheduler_keeps_a_run_ended_and_never_picked_again_over_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := startedPhone(t, dailyLog)
	e.beads(e.alpha, phone)
	e.record(e.alpha, "al-e", failed)
	e.settle()
	before := e.endings()
	e.startNewFile()
	e.reboot()
	e.beads(e.alpha, phone, fonts)

	e.settle()

	require.Equal(t, []loggedLine{endedRun("al-e", failedWhy)}, before, "expected al-e's run ended")
	require.Empty(t, e.endings(), "expected it not ended again in the new file")
	require.Equal(t, []opening{dispatched(e.alpha, "al-e"), dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f next, not al-e")
}

// endedPhone is landedPhone with a run that ended in place of having landed.
func endedPhone(project string) string {
	lines := strings.SplitAfter(landedPhone(project), "\n")
	ended := mustJSONString(map[string]any{"seq": len(lines) - 1, "at": "2020-01-01T09:00:00Z", "session": "scheduler", "action": "scheduler.ended", "data": map[string]any{"epic": "al-e", "why": tabGoneWhy}})
	return strings.Join(lines[:len(lines)-2], "") + ended + "\n"
}

func TestScheduler_counts_a_run_as_ended_on_a_log_that_says_so(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", func(s *rexSetup) {
		writeFile(t, filepath.Join(filepath.Dir(s.home), "log.jsonl"), endedPhone(filepath.Join(s.workspace, "alpha")))
	})
	e.beads(e.alpha, phone, fonts)
	e.knowProjects("al")

	e.settle()

	require.Equal(t, []loggedLine{endedRun("al-e", tabGoneWhy)}, e.endings(), "expected only the end the log held")
	require.Equal(t, []opening{dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f, and al-e not again")
}

func TestScheduler_finishes_the_tab_check_rex_is_on_at_a_stop_and_logs_the_end(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	// With no bead left to start, a pass asks rex only about the run's tab.
	e.beads(e.alpha, phone)
	e.listsTabs()
	e.standIn("hold-window-ls", "")
	calls := len(e.rexCalls())
	e.pass()
	e.awaitCalls(calls + 1)

	early := e.closeWhileHeld("hold-window-ls")

	require.False(t, early, "expected Close to wait for rex")
	require.Equal(t, []loggedLine{endedRun("al-e", tabGoneWhy)}, e.endings(), "expected the end logged")
}

func TestScheduler_begins_no_tab_check_once_the_server_is_stopping(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	e.listsTabs()
	calls, lines := len(e.commands()), len(e.lines())
	e.stopping()

	e.settle()
	got := stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}

	require.Equal(t, stopSeen{Actions: []string{}, Commands: []string{}}, got, "expected nothing asked or logged")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}
