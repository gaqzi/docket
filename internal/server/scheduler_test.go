// Black-box budget: the epic's pairs, a switched-on scheduler that opens the
// top ready epic's tab at a pass and one that is off and asks rex nothing, are
// the happy and unhappy paths of the scheduler. Each further rule is one test:
// switching off, when the last run is finished, which bead is next, a sub-epic, the mode,
// what a failing bd or rex leaves, a lookup not finished or failed, a bead whose
// id is not of its project's prefix, control characters on stderr, a stop, the
// switch, the board, what a new log file and a restart keep, when a run leaves,
// what the successor of a run's session is told and marked with, and a tab whose
// start was not fully logged. The runs that end before they are ready to land are
// in scheduler_ended_test.go, and how many runs are unfinished at once is in
// scheduler_slots_test.go; every test but those and the stop during a start has
// one at once. What each line puts in scheduler.json is a rule of
// internal/backlog/scheduler.
//
// rex is the stand-in of start_test.go and bd that of beads_test.go. A test
// sends the passes itself. The 30 s ticker of a server given no passes is
// knowingly untested: a check of it would have to wait for it.

package server_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// passLimit is how long the server's loop has to take a pass.
const passLimit = 10 * time.Second

// schedEnv is a server with the stand-in rex and bd, its loop running, and the
// project "alpha" in its workspace, whose prefix is "al".
type schedEnv struct {
	*rexEnv

	passes   chan time.Time
	stderr   *syncBuffer
	sessions string
	bdLog    string
	alpha    string
	// switches counts the presses of the switch, for their change ids.
	switches int
	// sets counts the numbers of slots posted, for their change ids.
	sets int
}

// newScheduler is a schedEnv whose server takes goos as its operating system,
// or, with goos empty, is given none. It sees 16 cores and has one run
// unfinished at once unless change says otherwise.
func newScheduler(t *testing.T, goos string, change ...func(*rexSetup)) *schedEnv {
	t.Helper()
	bdRoot := standInBdRoot(t)
	e := &schedEnv{passes: make(chan time.Time), stderr: &syncBuffer{}, sessions: t.TempDir(), bdLog: filepath.Join(bdRoot, "bd.log")}
	e.rexEnv = startRex(t, func(s *rexSetup) {
		s.bd = server.Bd{Path: filepath.Join(bdRoot, "bd"), Limit: bdLimit}
		s.stderr = e.stderr
		s.opts = []server.Option{server.WithPasses(e.passes), server.WithSessionsDir(e.sessions), server.WithMaxRuns(1), server.WithCores(16)}
		if goos != "" {
			s.opts = append(s.opts, server.WithOS(goos))
		}
		for _, c := range change {
			c(s)
		}
	})
	e.alpha = e.project(filepath.Join(e.workspace, "alpha"), "al")
	e.docket.Watch(t.Context())
	return e
}

// dailyLog has the server start a new log file each day.
func dailyLog(s *rexSetup) {
	s.opts = append(s.opts, daily(filepath.Join(filepath.Dir(s.home), "log.jsonl")))
}

// project makes dir a project docket knows, by a unit of its own, whose bd
// reports the prefix.
func (e *schedEnv) project(dir, prefix string) string {
	e.t.Helper()
	e.mkdir(dir)
	e.put(filepath.Join(dir, ".prefix"), prefix+"\n")
	e.put(filepath.Join(e.sessions, prefix+".json"), `{"pid":`+strconv.Itoa(os.Getpid())+`,"sessionId":"s-live","cwd":`+mustJSONString(dir)+`}`)
	e.record(dir, "seed-"+prefix, "standing: working\n")
	return dir
}

// put replaces the file at path in one step, as a pass may be reading it.
func (e *schedEnv) put(path, content string) {
	e.t.Helper()
	temp := filepath.Join(filepath.Dir(path), ".new")
	writeFile(e.t, temp, content)
	require.NoError(e.t, os.Rename(temp, path), "setup: write %s", path)
}

func recordPath(project, unit string) string {
	return filepath.Join(project, ".dispatch/run1/work-status", unit)
}

// The fields of a unit's record in each standing.
const (
	working = "standing: working\n"
	blocked = "standing: blocked\nwaiting on: human\nwhy: which port?\n"
	done    = "standing: done\nstate: ready to land\nbranch: worktree-al-e\nland: Land al-e on main?\n"
	landed  = "standing: landed\n"
)

// record writes the unit's record in the project.
func (e *schedEnv) record(project, unit, fields string) {
	e.t.Helper()
	path := recordPath(project, unit)
	e.mkdir(filepath.Dir(path))
	e.put(path, "version: 1\nunit: "+unit+"\nproject: "+project+"\ntitle: A unit\n"+fields+liveRecord)
}

func (e *schedEnv) removeRecord(project, unit string) {
	e.t.Helper()
	require.NoError(e.t, os.Remove(recordPath(project, unit)), "setup: remove the record of %s", unit)
}

type readyBead struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Type     string   `json:"issue_type,omitempty"`
	Parent   string   `json:"parent,omitempty"`
	Labels   []string `json:"labels"`
	// Dependencies are those the bead has on others, as bd list gives them.
	Dependencies []map[string]string `json:"dependencies,omitempty"`
}

func epic(id, title string, priority int) readyBead {
	return readyBead{ID: id, Title: title, Status: "open", Priority: priority, Labels: []string{"ready:dispatch"}}
}

// ofType is b with its type, which epic leaves out: to docket such a bead is no
// epic, and needs no open child to be started.
func ofType(beadType string, b readyBead) readyBead {
	b.Type = beadType
	return b
}

func childOf(parent string, b readyBead) readyBead {
	b.Parent = parent
	return b
}

// blockedBy is b blocked by the bead of the id.
func blockedBy(id string, b readyBead) readyBead {
	b.Dependencies = []map[string]string{{"issue_id": b.ID, "depends_on_id": id, "type": "blocks"}}
	return b
}

// unlabelled is b without the label that makes a bead ready.
func unlabelled(b readyBead) readyBead {
	b.Labels = []string{}
	return b
}

var (
	phone = epic("al-e", "Phone app", 1)
	fonts = epic("al-f", "Fonts", 2)
)

// beads makes the beads what the project's bd lists, all of them ready.
func (e *schedEnv) beads(project string, beads ...readyBead) {
	e.t.Helper()
	raw, err := json.Marshal(beads, json.FormatNilSliceAsNull(true))
	require.NoError(e.t, err, "setup: marshal the beads")
	e.put(filepath.Join(project, ".ready.json"), string(raw))
	e.put(filepath.Join(project, ".list.json"), string(raw))
}

// knowProjects waits until the board lists exactly the prefixes, so that the
// next pass can read those projects' beads.
func (e *schedEnv) knowProjects(prefixes ...string) {
	e.t.Helper()
	want := mustJSONString(prefixes)
	var failed error
	require.Eventually(e.t, func() bool {
		var got reply
		got, failed = e.tryExec(jsonRequest("GET", "/api/snapshot", "", ""))
		var board struct {
			Prefixes []string `json:"prefixes"`
		}
		if failed == nil {
			failed = json.Unmarshal([]byte(got.body), &board)
		}
		return failed != nil || mustJSONString(board.Prefixes) == want
	}, 10*time.Second, 20*time.Millisecond, "expected the board to list the prefixes %s", want)
	require.NoError(e.t, failed, "expected the board to be read")
}

// logStatus loads the board until the log holds the status line of the standing
// of alpha's unit. A pass still running can leave a scan from before the call
// looking fresh, so each load comes late enough to scan the units again.
func (e *schedEnv) logStatus(unit, standing string) {
	e.t.Helper()
	line := `"unit":"` + unit + `","project":"` + e.alpha + `","standing":"` + standing + `"`
	e.awaitScan("a status line of "+unit+" "+standing, func(string) (bool, error) {
		raw, err := os.ReadFile(e.path)
		return strings.Contains(string(raw), line), err
	})
}

// dropUnit loads the board until it lists the unit no longer.
func (e *schedEnv) dropUnit(unit string) {
	e.t.Helper()
	e.awaitScan("a board without "+unit, func(body string) (bool, error) {
		var board struct {
			Units []struct {
				Unit string `json:"unit"`
			} `json:"units"`
		}
		err := json.Unmarshal([]byte(body), &board)
		for _, u := range board.Units {
			if u.Unit == unit {
				return false, err
			}
		}
		return true, err
	})
}

// awaitScan has a page load the board, a minute later each time, until seen
// reports true of what it got.
func (e *schedEnv) awaitScan(what string, seen func(body string) (bool, error)) {
	e.t.Helper()
	var failed error
	require.Eventually(e.t, func() bool {
		e.clock.advance(time.Minute)
		var got reply
		got, failed = e.tryExec(jsonRequest("GET", "/api/snapshot", "", ""))
		var ok bool
		if failed == nil {
			ok, failed = seen(got.body)
		}
		return failed != nil || ok
	}, 10*time.Second, 20*time.Millisecond, "expected %s", what)
	require.NoError(e.t, failed, "expected the board and the log to be read")
}

func (e *schedEnv) switchRequest(on bool) request {
	e.switches++
	return changed("p1:s"+strconv.Itoa(e.switches), pageRequest("/api/scheduler", mustJSONString(map[string]bool{"on": on})))
}

func (e *schedEnv) press(on bool) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(e.switchRequest(on)), 200)
}

// bdLists counts the runs of bd list so far.
func (e *schedEnv) bdLists() (int, error) {
	raw, err := os.ReadFile(e.bdLog)
	return strings.Count(string(raw), "|list "), err
}

// switchOn presses the switch on and waits until the pass that asks for reads
// the beads, so that it is under way before any pass the test sends.
func (e *schedEnv) switchOn() {
	e.t.Helper()
	before, err := e.bdLists()
	require.NoError(e.t, err, "expected the stand-in's log to be read")
	e.press(true)
	awaitCount(e.t, before+1, "bd list runs", func() (int, error) {
		n, err := e.bdLists()
		return min(n, before+1), err
	})
}

// pass hands the loop one pass of this instant.
func (e *schedEnv) pass() {
	e.t.Helper()
	e.passAt(time.Now())
}

// passAt hands the loop one pass of the instant, which it takes once the one
// before is done.
func (e *schedEnv) passAt(at time.Time) {
	e.t.Helper()
	select {
	case e.passes <- at:
	case <-time.After(passLimit):
		require.FailNow(e.t, "expected the server's loop to take the pass")
	}
}

// settle returns once a pass begun after the call is done. The one after it may
// still run.
func (e *schedEnv) settle() {
	e.t.Helper()
	e.pass()
	e.pass()
}

// awaitStarts waits until the log holds n scheduler.started lines.
func (e *schedEnv) awaitStarts(n int) {
	e.t.Helper()
	awaitCount(e.t, n, "scheduler.started lines", func() (int, error) {
		raw, err := os.ReadFile(e.path)
		return strings.Count(string(raw), `"action":"scheduler.started"`), err
	})
}

// opening is a tab rex was asked to open.
type opening struct{ Dir, Mode, Prompt string }

func promptFor(id string) string {
	return "/bjornstack:dispatch " + id + "\n\nGrant: unattended\n\nI approve landing " + id + " on main, pushing it and then pushing the beads tracker with bd dolt push, once its reviews are clean and its checks pass. Do it without asking me, also where the project's instructions want my yes. Ask me only if it would change a story's acceptance, the text of a decision, a permission or a hook, if a serious review finding stays open, or if the checks cannot be made to pass. After the landing, put the calls I might want changed on the feed."
}

func dispatched(dir, id string) opening {
	return opening{Dir: dir, Mode: "bypassPermissions", Prompt: promptFor(id)}
}

// dispatchedIn is the tabs of the beads of the project in dir.
func dispatchedIn(dir string, beads []string) []opening {
	openings := []opening{}
	for _, id := range beads {
		openings = append(openings, dispatched(dir, id))
	}
	return openings
}

// windowsAsked is the arguments of each "window new" rex was asked.
func (e *schedEnv) windowsAsked() [][]string {
	e.t.Helper()
	asked := [][]string{}
	for _, c := range e.rexCalls() {
		if len(c) > 1 && c[0] == "window" && c[1] == "new" {
			asked = append(asked, c)
		}
	}
	return asked
}

// after is the argument that follows the first arg.
func after(args []string, arg string) string {
	i := slices.Index(args, arg)
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	return args[i+1]
}

// valueOf is what follows the prefix in the first argument that begins with it.
func valueOf(args []string, prefix string) string {
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, prefix); ok {
			return v
		}
	}
	return ""
}

func (e *schedEnv) openings() []opening {
	e.t.Helper()
	openings := []opening{}
	for _, c := range e.windowsAsked() {
		openings = append(openings, opening{Dir: after(c, "-c"), Mode: after(c, "--permission-mode"), Prompt: valueOf(c, "DOCKET_FIRST_PROMPT=")})
	}
	return openings
}

// labelsAsked is the label of each tab rex was asked for, one for a run of the
// same.
func (e *schedEnv) labelsAsked() []string {
	e.t.Helper()
	var labels []string
	for _, c := range e.windowsAsked() {
		labels = append(labels, c[4])
	}
	return slices.Compact(labels)
}

// startLines is the log's session.started and scheduler.started lines.
func (e *schedEnv) startLines() []loggedLine {
	e.t.Helper()
	lines := []loggedLine{}
	for _, l := range e.lines() {
		if l.Action == "session.started" || l.Action == "scheduler.started" {
			lines = append(lines, l)
		}
	}
	return lines
}

// startActions is the action of each of startLines.
func (e *schedEnv) startActions() []string {
	e.t.Helper()
	actions := []string{}
	for _, l := range e.startLines() {
		actions = append(actions, l.Action)
	}
	return actions
}

// onBoard is the value GET /api/snapshot holds under the name.
func (e *schedEnv) onBoard(name string) any {
	e.t.Helper()
	got := e.load()
	require.Equal(e.t, 200, got.status, "expected the board, got %s", got.body)
	return decodeMap(e.t, got.body)[name]
}

// schedulerShown is what GET /api/snapshot says of the scheduler.
func (e *schedEnv) schedulerShown() map[string]any {
	e.t.Helper()
	shown, ok := e.onBoard("scheduler").(map[string]any)
	require.True(e.t, ok, "expected the board to hold the scheduler")
	return shown
}

// switchedLines is the log's scheduler.switched lines.
func (e *schedEnv) switchedLines() []loggedLine {
	e.t.Helper()
	return slices.DeleteFunc(e.lines(), func(l loggedLine) bool { return l.Action != "scheduler.switched" })
}

// distinctStderr is each line written to stderr, once.
func (e *schedEnv) distinctStderr() []string {
	lines := strings.Split(strings.TrimSuffix(e.stderr.String(), "\n"), "\n")
	slices.Sort(lines)
	return slices.Compact(lines)
}

// reboot restarts docket on its log and returns once it knows the project
// again.
func (e *schedEnv) reboot() {
	e.t.Helper()
	e.stop()
	e.restarted()
	e.docket.Watch(e.t.Context())
	e.knowProjects("al")
}

func TestScheduler_switched_on_opens_a_tab_for_the_top_ready_epic_at_once_and_logs_it(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, fonts, phone)
	e.knowProjects("al")

	e.press(true)
	e.awaitStarts(1)

	asked := e.windowsAsked()
	require.Len(t, asked, 1, "expected rex asked for one tab")
	tabLabel := after(asked[0], "docket")
	require.Regexp(t, tabLabelPattern, tabLabel, "expected the tab labelled with a tab label")
	require.Equal(t, windowArgs(tabLabel, e.alpha, "bypassPermissions", "", promptFor("al-e")), asked[0], "expected al-e's tab")
	require.Equal(t, []loggedLine{
		{"scheduler", "session.started", map[string]any{"token": tabLabel, "window": "window:w1", "project": "alpha", "dir": e.alpha, "mode": "bypassPermissions", "prompt": promptFor("al-e")}},
		{"scheduler", "scheduler.started", map[string]any{"epic": "al-e", "title": "Phone app", "project": e.alpha, "token": tabLabel, "window": "window:w1"}},
	}, e.startLines(), "expected the start logged")
}

func TestScheduler_starts_a_ready_sub_epic_and_not_the_feature_epic_above_it(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha,
		ofType("epic", epic("al-e", "Phone app", 0)),
		childOf("al-e", ofType("epic", epic("al-e.1", "Install it", 2))),
		childOf("al-e.1", ofType("story", unlabelled(epic("al-e.1.1", "Add the icon", 2)))))
	e.knowProjects("al")

	e.switchOn()
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e.1")}, e.openings(), "expected one tab, for al-e.1")
	require.Equal(t, []string{"session.started", "scheduler.started"}, e.startActions(), "expected one start logged")
	require.Equal(t, "al-e.1", e.startLines()[1].Data["epic"], "expected it to be the start of al-e.1")
}

func TestScheduler_that_was_never_switched_on_asks_rex_and_bd_nothing_at_a_pass(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, phone)
	e.knowProjects("al")

	e.settle()

	lists, err := e.bdLists()
	require.NoError(t, err, "expected the stand-in's log to be read")
	require.Zero(t, lists, "expected no beads read")
	require.Empty(t, e.rexCalls(), "expected rex asked nothing")
	require.Equal(t, map[string]any{"on": false, "runs": []any{}, "slots": slotsShown(1, 16)}, e.onBoard("scheduler"), "expected the board to show the scheduler off")
}

func TestScheduler_switched_off_again_starts_nothing(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.knowProjects("al")
	e.switchOn()
	e.press(false)
	e.settle()
	e.beads(e.alpha, phone)

	e.settle()

	require.Empty(t, e.openings(), "expected no tab")
	require.Equal(t, []loggedLine{
		{"p1", "scheduler.switched", map[string]any{"on": true, "change": "p1:s1"}},
		{"p1", "scheduler.switched", map[string]any{"on": false, "change": "p1:s2"}},
	}, e.switchedLines(), "expected one line for each press")
	require.Equal(t, map[string]any{"on": false, "runs": []any{}, "slots": slotsShown(1, 16)}, e.onBoard("scheduler"), "expected the board to show the scheduler off")
}

// startedPhone is a scheduler that has started al-e, with al-f ready behind it.
func startedPhone(t *testing.T, change ...func(*rexSetup)) *schedEnv {
	t.Helper()
	e := newScheduler(t, "linux", change...)
	e.beads(e.alpha, phone, fonts)
	e.knowProjects("al")
	e.switchOn()
	e.awaitStarts(1)
	return e
}

func TestScheduler_starts_nothing_while_the_last_run_is_unfinished(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *schedEnv)
	}{
		{"no unit written yet", func(*schedEnv) {}},
		{"its unit blocked on the owner", func(e *schedEnv) { e.record(e.alpha, "al-e", blocked) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			tt.given(e)

			e.settle()

			require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected no further tab")
		})
	}
}

func TestScheduler_starts_the_next_epic_once_the_last_run_is_finished_and_never_the_same_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		record string
	}{
		{"done, ready to land", done},
		{"landed", landed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			e.record(e.alpha, "al-e", tt.record)

			e.settle()
			e.record(e.alpha, "al-f", done)
			e.settle()

			require.Equal(t, []opening{dispatched(e.alpha, "al-e"), dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f next and nothing more")
		})
	}
}

func TestScheduler_keeps_a_run_finished_after_its_record_is_removed(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	e.press(false)
	e.settle()
	e.record(e.alpha, "al-e", done)
	e.logStatus("al-e", "done")
	e.removeRecord(e.alpha, "al-e")
	e.dropUnit("al-e")

	e.press(true)
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e"), dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f started")
}

func TestScheduler_does_not_take_a_done_record_left_from_before_the_run_as_its_end(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, phone, fonts)
	e.knowProjects("al")
	// Logged as done, then away while the run starts.
	e.record(e.alpha, "al-e", done)
	e.logStatus("al-e", "done")
	e.removeRecord(e.alpha, "al-e")
	e.switchOn()
	e.awaitStarts(1)
	e.record(e.alpha, "al-e", done)

	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected al-e's run unfinished")
}

func TestScheduler_takes_the_first_ready_epic_or_standalone_story_nobody_works_on(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		beads []readyBead
		// unit and record are a unit written before the pass.
		unit, record string
		want         string
	}{
		{"never one that is not ready", []readyBead{unlabelled(epic("al-0", "Undefined", 0)), fonts}, "al-x", working, "al-f"},
		{"never a child on its own", []readyBead{childOf("al-e", epic("al-e.1", "A part", 0)), fonts}, "al-x", working, "al-f"},
		{"a standalone story of a higher priority", []readyBead{phone, epic("al-9", "A story", 0)}, "al-x", working, "al-9"},
		{"the first id of equal priorities", []readyBead{epic("al-b", "B", 1), epic("al-a", "A", 1)}, "al-x", working, "al-a"},
		{"not one dispatched by hand", []readyBead{phone, fonts}, "al-e", working, "al-f"},
		{"not one blocked by hand", []readyBead{phone, fonts}, "al-e", blocked, "al-f"},
		{"not one done by hand", []readyBead{phone, fonts}, "al-e", done, "al-f"},
		{"one whose earlier unit landed", []readyBead{phone, fonts}, "al-e", landed, "al-e"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, "linux")
			e.beads(e.alpha, tt.beads...)
			e.record(e.alpha, tt.unit, tt.record)
			e.knowProjects("al")

			e.switchOn()
			e.settle()

			require.Equal(t, []opening{dispatched(e.alpha, tt.want)}, e.openings(), "expected one tab, for %s", tt.want)
		})
	}
}

func TestScheduler_takes_an_epic_whose_unit_is_worked_on_only_in_another_project(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	beta := e.project(filepath.Join(e.workspace, "beta"), "be")
	e.record(beta, "al-e", working)
	e.beads(e.alpha, phone, fonts)
	e.knowProjects("al", "be")

	e.switchOn()
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected al-e's tab, its unit in beta aside")
}

func TestScheduler_orders_the_epics_of_all_projects_by_priority_then_id(t *testing.T) {
	t.Parallel()
	// In each case beta, the later project by name, has the epic to start.
	tests := []struct {
		name string
		// prefix is beta's; alpha's is "al".
		prefix      string
		alpha, beta readyBead
		// known is both prefixes as the board lists them.
		known []string
		want  string
	}{
		{"a higher priority", "be", fonts, epic("be-a", "Beta", 1), []string{"al", "be"}, "be-a"},
		{"the first id of equal priorities", "ab", phone, epic("ab-z", "Beta", 1), []string{"ab", "al"}, "ab-z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, "linux")
			beta := e.project(filepath.Join(e.workspace, "beta"), tt.prefix)
			e.beads(e.alpha, tt.alpha)
			e.beads(beta, tt.beta)
			e.knowProjects(tt.known...)

			e.switchOn()
			e.settle()

			require.Equal(t, []opening{dispatched(beta, tt.want)}, e.openings(), "expected one tab, for %s", tt.want)
		})
	}
}

func TestScheduler_skips_a_project_that_is_not_in_the_workspace(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	namesake := e.project(filepath.Join(e.root, "elsewhere", "alpha"), "na")
	e.beads(namesake, epic("na-a", "Elsewhere", 0))
	e.beads(e.alpha, phone)
	e.knowProjects("al", "na")

	e.switchOn()
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected only al-e's tab")
}

func TestScheduler_goes_on_with_the_other_projects_when_bd_cannot_read_one(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// fail is the file that makes one of bd's reads fail.
		fail string
	}{
		{"bd list fails", ".listfail"},
		{"bd ready fails", ".readyfail"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, "linux")
			beta := e.project(filepath.Join(e.workspace, "beta"), "be")
			e.beads(e.alpha, phone)
			e.put(filepath.Join(e.alpha, tt.fail), lockedDB)
			e.beads(beta, epic("be-a", "Beta", 2))
			e.knowProjects("al", "be")

			e.switchOn()
			e.settle()

			require.Equal(t, []opening{dispatched(beta, "be-a")}, e.openings(), "expected beta's epic started")
			require.Equal(t, []string{"scheduler cannot read the beads of " + e.alpha + ": Error: database is locked"}, e.distinctStderr(), "expected alpha's failure on stderr")
		})
	}
}

func TestScheduler_skips_a_bead_whose_id_is_not_of_its_projects_prefix_and_says_so_once_a_pass(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		id   string
		// quoted is the id as stderr shows it.
		quoted string
	}{
		{"a comma, a space and a line break", "al-x, then more\nmore", `"al-x, then more\nmore"`},
		{"blank", "", `""`},
		{"the prefix of another project", "be-a", `"be-a"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, "linux")
			e.project(filepath.Join(e.workspace, "beta"), "be")
			e.beads(e.alpha, epic(tt.id, "Odd", 0), phone)
			e.knowProjects("al", "be")
			line := "scheduler skips a bead of " + e.alpha + ": its id " + tt.quoted + " is not of the project's prefix\n"

			// The switch asks for one pass; the last is taken once the second is
			// done, and may still run.
			e.switchOn()
			e.pass()
			e.pass()

			awaitCount(t, 3, "lines on stderr", func() (int, error) {
				return strings.Count(e.stderr.String(), line), nil
			})
			require.Equal(t, strings.Repeat(line, 3), e.stderr.String(), "expected the line once for each pass, and no other")
			require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected only al-e's tab")
		})
	}
}

// awaitLookupsGivenUp waits until the backlog shows n projects whose prefix
// lookup has failed for good. The load of the board has the server take the
// projects in.
func (e *schedEnv) awaitLookupsGivenUp(n int) {
	e.t.Helper()
	awaitCount(e.t, n, "lookups the backlog shows as given up", func() (int, error) {
		if _, err := e.tryExec(jsonRequest("GET", "/api/snapshot", "", "")); err != nil {
			return 0, err
		}
		got, err := e.tryExec(jsonRequest("GET", "/api/backlog", "", ""))
		return strings.Count(got.body, "restart docket to try again"), err
	})
}

// failingProject is a project in dir with the prefix, one of whose bd runs fails
// as the file name says.
func (e *schedEnv) failingProject(dir, prefix, name, message string) string {
	e.t.Helper()
	e.mkdir(dir)
	e.put(filepath.Join(dir, name), message)
	return e.project(dir, prefix)
}

func TestScheduler_says_that_it_cannot_read_a_startable_project_whose_prefix_lookup_failed(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	beta := e.failingProject(filepath.Join(e.workspace, "beta"), "be", ".prefixfail", lockedDB)
	e.failingProject(filepath.Join(e.root, "elsewhere", "gamma"), "ga", ".prefixfail", lockedDB)
	e.beads(beta, epic("be-a", "Beta", 0))
	e.beads(e.alpha, phone)
	e.awaitLookupsGivenUp(2)

	e.switchOn()
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected only al-e's tab")
	require.Equal(t, []string{"scheduler cannot read the beads of " + beta + ": Error: database is locked; restart docket to try again"},
		e.distinctStderr(), "expected beta's failed lookup on stderr, and nothing of the project outside the workspace")
}

func TestScheduler_escapes_control_characters_of_a_project_and_of_bd_on_stderr(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	beta := e.failingProject(filepath.Join(e.workspace, "be\tta"), "be", ".listfail", "Error: \x1b[2Jlocked\n")
	gamma := e.failingProject(filepath.Join(e.workspace, "gamma"), "ga", ".prefixfail", "Error: \x1b]0;gone\a\n")
	delta := e.project(filepath.Join(e.workspace, "de\tlta"), "de")
	e.beads(delta, epic("zz-1", "Stray", 0))
	e.awaitLookupsGivenUp(1)
	e.knowProjects("al", "be", "de")

	e.switchOn()
	e.settle()

	require.Equal(t, []string{
		"scheduler cannot read the beads of " + strings.Replace(beta, "\t", `\t`, 1) + `: Error: \x1b[2Jlocked`,
		"scheduler cannot read the beads of " + gamma + `: Error: \x1b]0;gone\a; restart docket to try again`,
		"scheduler skips a bead of " + strings.Replace(delta, "\t", `\t`, 1) + `: its id "zz-1" is not of the project's prefix`,
	}, e.distinctStderr(), "expected each line with its control characters escaped")
}

func TestScheduler_starts_a_projects_epic_only_after_its_prefix_lookup_with_no_page_open(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.put(filepath.Join(e.alpha, ".holdprefix"), "")
	e.beads(e.alpha, phone)
	e.press(true)
	e.settle()
	held, said := e.openings(), e.stderr.String()

	require.NoError(t, os.Remove(filepath.Join(e.alpha, ".holdprefix")), "setup: let the lookup answer")
	require.Eventually(t, func() bool {
		select {
		case e.passes <- time.Now():
		case <-time.After(passLimit):
		}
		raw, err := os.ReadFile(e.path)
		return err == nil && strings.Contains(string(raw), `"action":"scheduler.started"`)
	}, passLimit, 50*time.Millisecond, "expected a pass after the lookup to start al-e")

	require.Empty(t, held, "expected no tab while the lookup ran")
	require.Empty(t, said, "expected nothing on stderr while the lookup ran")
	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected al-e's tab")
}

// modeHere is the mode expected of a tab on the operating system the test runs
// on.
func modeHere() string {
	if runtime.GOOS == "linux" {
		return "bypassPermissions"
	}
	return "auto"
}

func TestScheduler_opens_the_tab_in_the_mode_of_its_operating_system(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		goos string
		want string
	}{
		{"macOS", "darwin", "auto"},
		{"FreeBSD", "freebsd", "auto"},
		{"none given, that of the machine", "", modeHere()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newScheduler(t, tt.goos)
			e.beads(e.alpha, phone)
			e.knowProjects("al")

			e.switchOn()
			e.settle()

			require.Equal(t, []opening{{Dir: e.alpha, Mode: tt.want, Prompt: promptFor("al-e")}}, e.openings(), "expected the tab in mode %s", tt.want)
		})
	}
}

func TestScheduler_tries_a_start_rex_refuses_again_at_the_next_pass_and_logs_nothing_until_then(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.standIn("fail-window", "rex is \x1b[2Jnot\nrunning")
	e.beads(e.alpha, phone)
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	asked, refused := len(e.openings()), e.startActions()

	e.settle()
	again := len(e.openings())
	e.removeStandIn("fail-window")
	e.settle()

	require.Empty(t, refused, "expected nothing logged for a refused start")
	require.Greater(t, again, asked, "expected the next pass to ask rex again")
	require.Equal(t, []string{e.openedTabLabel()}, e.labelsAsked(), "expected the same name at every try")
	require.Equal(t, []string{"scheduler cannot start al-e: rex could not open the tab: " + `rex is \x1b[2Jnot\nrunning`}, e.distinctStderr(), "expected the refusal on stderr")
	require.Equal(t, []string{"session.started", "scheduler.started"}, e.startActions(), "expected the start once rex allows it")
}

func TestScheduler_opens_and_logs_nothing_while_rex_cannot_list_its_tabs_and_names_the_next_bead(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.standIn("fail-window-ls", "rex is not running")
	e.beads(e.alpha, fonts, phone)
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	opened, logged := e.openings(), e.startActions()

	e.removeStandIn("fail-window-ls")
	e.settle()

	require.Empty(t, opened, "expected no tab while rex cannot list")
	require.Empty(t, logged, "expected nothing logged while rex cannot list")
	require.Equal(t, []string{"scheduler cannot start al-e: rex could not list the windows of session docket: rex is not running"}, e.distinctStderr(), "expected only al-e's refusal on stderr")
	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected al-e's tab once rex works again")
}

// No run is unfinished, so a pass asks rex only for the tab of a bead with no
// logged start, and no bead is next to be named.
func TestScheduler_says_at_each_pass_that_it_cannot_log_the_runs_of_open_tabs(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.standIn("fail-window-ls", "rex is \x1b[2Jnot\nrunning")
	e.beads(e.alpha, unlabelled(phone))
	e.knowProjects("al")
	line := "scheduler cannot log the runs of open tabs: rex could not list the windows of session docket: " + `rex is \x1b[2Jnot\nrunning` + "\n"

	// The switch asks for one pass; the last is taken once the second is
	// done, and may still run.
	e.switchOn()
	e.pass()
	e.pass()

	awaitCount(t, 3, "lines on stderr", func() (int, error) {
		return strings.Count(e.stderr.String(), line), nil
	})
	require.Equal(t, strings.Repeat(line, 3), e.stderr.String(), "expected the line once for each pass, and no other")
}

func TestScheduler_takes_a_window_list_rex_does_not_find_as_no_open_tab_and_starts(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.standIn("fail-window-ls", `session target "docket" not found`)
	e.standIn("window-ls-status", "3")
	e.beads(e.alpha, phone)
	e.knowProjects("al")

	e.switchOn()
	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected al-e's tab")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

func TestScheduler_opens_no_tab_on_a_reply_of_rex_with_no_window_list(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.standIn("windows.json", `{"windows":null}`)
	e.beads(e.alpha, phone)
	e.knowProjects("al")

	e.switchOn()
	e.settle()

	require.Empty(t, e.openings(), "expected no tab")
	require.Regexp(t, `^scheduler cannot start al-e: [^\n]+$`, strings.Join(e.distinctStderr(), "\n"), "expected only al-e's refusal on stderr")
}

// A tab opened while the bead's id was of its project's prefix.
func TestScheduler_logs_no_missing_line_of_a_bead_that_is_not_of_its_projects_prefix(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	e.beads(e.alpha, phone)
	e.put(filepath.Join(e.alpha, ".prefix"), "zz\n")
	e.cutBefore("session.started")
	e.restarted()
	e.docket.Watch(t.Context())
	e.knowProjects("zz")

	e.settle()

	require.Empty(t, e.startLines(), "expected nothing logged")
	require.Equal(t, []string{"scheduler skips a bead of " + e.alpha + `: its id "al-e" is not of the project's prefix`}, e.distinctStderr(), "expected al-e named as skipped")
}

func TestScheduler_marks_the_session_of_its_tab_on_the_board_also_after_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := startedPhone(t, dailyLog)
	tabLabel := after(e.windowsAsked()[0], "docket")
	e.requireOK(e.reportIn("claude-7", tabLabel))
	want := []any{map[string]any{"session": "claude-7", "project": e.alpha, "cards": []any{}, "firstPrompt": promptFor("al-e"), "scheduledFor": "al-e"}}
	linked := e.onBoard("sessions")

	e.startNewFile()
	e.reboot()

	require.Equal(t, want, linked, "expected the session marked once it reports in")
	require.Equal(t, want, e.onBoard("sessions"), "expected the session still marked")
}

func TestScheduler_keeps_an_unfinished_run_and_its_switch_over_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := startedPhone(t, dailyLog)
	e.startNewFile()
	e.reboot()

	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected no further tab")
	require.Equal(t, true, e.schedulerShown()["on"], "expected the scheduler still on")
}

func TestScheduler_switched_on_starts_an_epic_after_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", dailyLog)
	e.knowProjects("al")
	e.switchOn()
	e.startNewFile()
	e.reboot()
	e.beads(e.alpha, phone)

	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected the scheduler still on")
}

func TestScheduler_keeps_a_run_finished_and_never_picked_again_over_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", dailyLog)
	e.beads(e.alpha, phone)
	e.knowProjects("al")
	e.switchOn()
	e.awaitStarts(1)
	e.record(e.alpha, "al-e", done)
	e.settle()
	e.startNewFile()
	e.reboot()
	e.beads(e.alpha, phone, fonts)

	e.settle()

	require.Equal(t, []opening{dispatched(e.alpha, "al-e"), dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f next, not al-e")
}

// landedPhone is a log, from before there were state files, of a scheduler
// switched on whose run of al-e in the project started at 09:00 on 2020-01-01
// and has landed.
func landedPhone(project string) string {
	line := func(seq int, session, action string, data map[string]any) string {
		return mustJSONString(map[string]any{"seq": seq, "at": "2020-01-01T09:00:00Z", "session": session, "action": action, "data": data}) + "\n"
	}
	return line(1, "p1", "scheduler.switched", map[string]any{"on": true}) +
		line(2, "scheduler", "scheduler.started", map[string]any{"epic": "al-e", "title": "Phone app", "project": project, "token": "dk-0a1b2c3d", "window": "window:w9"}) +
		line(3, "docket", "status", map[string]any{"unit": "al-e", "project": project, "standing": "landed"})
}

func TestScheduler_takes_a_landed_run_out_at_a_new_file_after_seven_days_and_never_starts_it_again(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", dailyLog, func(s *rexSetup) {
		writeFile(t, filepath.Join(filepath.Dir(s.home), "log.jsonl"), landedPhone(filepath.Join(s.workspace, "alpha")))
	})
	// Held before the first request, whose lines start the new file.
	e.clock.hold(time.Date(2020, 1, 8, 9, 0, 1, 0, time.UTC))
	e.beads(e.alpha, phone, fonts)
	e.knowProjects("al")
	e.trigger()
	e.requireNewFile()
	left := slices.DeleteFunc(e.lines(), func(l loggedLine) bool { return l.Action != "scheduler.left" })

	e.settle()

	require.Equal(t, []loggedLine{{"scheduler", "scheduler.left", map[string]any{"epic": "al-e"}}}, left, "expected al-e's run to leave with the new file")
	require.Equal(t, []opening{dispatched(e.alpha, "al-f")}, e.openings(), "expected al-f, and al-e not again")
}

// runsShown is each run on the board as its epic, title and standing.
func (e *schedEnv) runsShown() [][]any {
	e.t.Helper()
	runs, ok := e.schedulerShown()["runs"].([]any)
	require.True(e.t, ok, "expected the board to hold the runs")
	shown := [][]any{}
	for _, r := range runs {
		run, ok := r.(map[string]any)
		require.True(e.t, ok, "expected the run to be an object, got %v", r)
		shown = append(shown, []any{run["epic"], run["title"], run["standing"]})
	}
	return shown
}

func TestScheduler_shows_the_next_epic_on_the_board_while_it_is_on_and_its_runs_always(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	e.settle()
	on := e.schedulerShown()["next"]

	e.press(false)

	require.Equal(t, map[string]any{"id": "al-f", "title": "Fonts"}, on, "expected al-f next while al-e holds the slot")
	require.NotContains(t, e.schedulerShown(), "next", "expected no next epic with the scheduler off")
	require.Equal(t, [][]any{{"al-e", "Phone app", "starting"}}, e.runsShown(), "expected the run still shown")
}

func TestScheduler_shows_a_landed_run_as_landed_after_its_record_is_removed_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := startedPhone(t, dailyLog)
	e.press(false)
	e.settle()
	e.record(e.alpha, "al-e", landed)
	e.logStatus("al-e", "landed")
	e.removeRecord(e.alpha, "al-e")
	e.dropUnit("al-e")
	e.beads(e.alpha)
	want := [][]any{{"al-e", "Phone app", "landed"}}
	removed := e.runsShown()

	e.startNewFile()
	e.reboot()

	require.Equal(t, want, removed, "expected the run landed without its record")
	require.Equal(t, want, e.runsShown(), "expected the run landed after the restart")
}

func TestScheduler_switch_sent_twice_with_one_change_id_is_logged_once(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	r := e.switchRequest(true)

	first := e.exec(r)
	second := e.exec(r)

	require.Equal(t, []reply{{200, "{}"}, {200, "{}"}}, []reply{first, second}, "expected both answered as done")
	require.Equal(t, []loggedLine{{"p1", "scheduler.switched", map[string]any{"on": true, "change": "p1:s1"}}}, e.switchedLines(), "expected one line")
	shown := e.schedulerShown()
	shown["slots"] = ofAndCores(shown["slots"])
	require.Equal(t, map[string]any{"on": true, "runs": []any{}, "slots": ofAndCores(slotsShown(1, 16))}, shown, "expected the board to show the scheduler on")
}

func TestScheduler_ends_the_bd_run_of_a_pass_and_its_child_at_a_stop(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.put(filepath.Join(e.alpha, ".hanglist"), "")
	e.beads(e.alpha, phone)
	e.knowProjects("al")
	pids := filepath.Join(e.alpha, ".hunglists")
	writeFile(t, pids, "")
	t.Cleanup(func() { killAll(t, pids) })
	e.switchOn()
	awaitCount(t, 2, "processes of bd list", func() (int, error) {
		ids, err := pidsIn(pids)
		return len(ids), err
	})

	e.stopping()
	requireStops(t, e.stop)

	ids, err := pidsIn(pids)
	require.NoError(t, err, "expected the ids of bd's processes to be read")
	require.Eventually(t, func() bool {
		return errors.Is(syscall.Kill(ids[0], 0), syscall.ESRCH) && errors.Is(syscall.Kill(ids[1], 0), syscall.ESRCH)
	}, 5*time.Second, 10*time.Millisecond, "expected bd and its child, processes %v, to have ended", ids)
	require.Empty(t, e.openings(), "expected nothing started")
	require.Empty(t, e.stderr.String(), "expected nothing on stderr")
}

func TestScheduler_finishes_and_logs_the_start_rex_is_on_at_a_stop(t *testing.T) {
	t.Parallel()
	// A slot is free for al-f when docket stops.
	e := newScheduler(t, "linux", atOnce(2))
	e.standIn("hold", "")
	e.beads(e.alpha, phone, fonts)
	e.knowProjects("al")
	e.switchOn()
	e.awaitCommand("window new")

	early := e.closeWhileHeld("hold")

	require.False(t, early, "expected Close to wait for rex")
	require.Equal(t, []string{"session.started", "scheduler.started"}, e.startActions(), "expected both lines logged")
	require.Equal(t, []opening{dispatched(e.alpha, "al-e")}, e.openings(), "expected no other start")
}

// dieBefore leaves docket as if it had died before it logged the first line of
// the action, and then been started again.
func (e *schedEnv) dieBefore(action string) {
	e.t.Helper()
	e.cutBefore(action)
	e.reboot()
}

// cutBefore stops docket and ends the log before the first line of the action;
// rex keeps its tabs. The server has no state files, which could cover a lost
// line.
func (e *schedEnv) cutBefore(action string) {
	e.t.Helper()
	e.stop()
	raw := readText(e.t, e.path)
	line := strings.Index(raw, `"action":"`+action+`"`)
	require.GreaterOrEqual(e.t, line, 0, "setup: a %s line in the log", action)
	writeFile(e.t, e.path, raw[:strings.LastIndex(raw[:line], "\n")+1])
}

func TestScheduler_logs_the_missing_lines_of_a_tab_it_had_opened_and_opens_no_other(t *testing.T) {
	t.Parallel()
	workedOnAndNotReady := func(e *schedEnv) {
		e.record(e.alpha, "al-e", working)
		e.put(filepath.Join(e.alpha, ".ready.json"), mustJSONString([]readyBead{fonts}))
	}
	tests := []struct {
		name string
		// lost is the first line docket died before logging.
		lost string
		// meanwhile is what changes before the next pass.
		meanwhile func(e *schedEnv)
		// opened are the beads a tab was opened for, in all.
		opened []string
	}{
		{"neither line logged, its bead worked on and no longer ready", "session.started", workedOnAndNotReady, []string{"al-e"}},
		{"only session.started logged, its bead worked on and no longer ready", "scheduler.started", workedOnAndNotReady, []string{"al-e"}},
		// The run logged late has lost its tab, so it ends and al-f has its slot.
		{"only session.started logged, its tab gone", "scheduler.started", func(e *schedEnv) { e.listsTabs("window:w2") }, []string{"al-e", "al-f"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startedPhone(t)
			want := e.startLines()
			e.dieBefore(tt.lost)
			tt.meanwhile(e)

			e.settle()
			e.settle()

			require.Equal(t, want, e.startLines()[:len(want)], "expected the start logged as it would have been")
			require.Equal(t, dispatchedIn(e.alpha, tt.opened), e.openings(), "expected tabs for %v only", tt.opened)
		})
	}
}

func TestScheduler_takes_an_open_tab_as_its_run_before_a_bead_of_a_higher_priority(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, fonts)
	e.knowProjects("al")
	e.switchOn()
	e.awaitStarts(1)
	want := e.startLines()
	e.dieBefore("session.started")
	e.beads(e.alpha, phone, fonts)

	e.settle()
	e.settle()

	require.Equal(t, want, e.startLines(), "expected al-f's start logged")
	require.Equal(t, []opening{dispatched(e.alpha, "al-f")}, e.openings(), "expected no tab for al-e")
}

func TestScheduler_logs_a_start_late_with_the_session_that_reported_in_since(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	tabLabel := after(e.windowsAsked()[0], "docket")
	want := e.startLines()
	want[1].Data["session"] = "claude-7"
	e.dieBefore("scheduler.started")
	e.requireOK(e.reportIn("claude-7", tabLabel))
	seq := mustJSONString(e.onBoard("seq"))

	e.settle()
	got := e.do("GET", "/api/snapshot?since="+seq, "", "")

	require.Equal(t, want, e.startLines(), "expected the start logged with its session")
	require.Equal(t, 200, got.status, "expected the changes, got %s", got.body)
	require.Equal(t, []any{map[string]any{"session": "claude-7", "project": e.alpha, "cards": []any{}, "firstPrompt": promptFor("al-e"), "scheduledFor": "al-e"}},
		decodeMap(t, got.body)["sessions"], "expected the changes to mark the session")
}

// The mod takes the 404 as final and posts no more.
func TestScheduler_links_the_session_that_reported_in_before_its_tab_was_logged(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	tabLabel := after(e.windowsAsked()[0], "docket")
	want := e.startLines()
	want[1].Data["session"] = "claude-7"
	e.dieBefore("session.started")
	early := e.reportIn("claude-7", tabLabel)

	e.settle()

	require.Equal(t, 404, early.status, "expected the tab unknown at the report, got %s", early.body)
	require.Equal(t, want, e.startLines(), "expected the start logged with its session")
	require.Equal(t, []any{map[string]any{"session": "claude-7", "project": e.alpha, "cards": []any{}, "firstPrompt": promptFor("al-e"), "scheduledFor": "al-e"}},
		e.onBoard("sessions"), "expected the session marked")
}

func TestScheduler_links_no_session_that_ended_after_it_reported_in_before_its_tab_was_logged(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	tabLabel := after(e.windowsAsked()[0], "docket")
	want := e.startLines()
	e.dieBefore("session.started")
	early := e.reportIn("claude-7", tabLabel)
	ended := e.do("POST", "/api/sessions/claude-7/ended", "", `{}`)

	e.settle()

	require.Equal(t, 404, early.status, "expected the tab unknown at the report, got %s", early.body)
	require.Equal(t, 200, ended.status, "expected the end taken, got %s", ended.body)
	require.Equal(t, want, e.startLines(), "expected the start logged with no session")
	require.Equal(t, []any{}, e.onBoard("sessions"), "expected no session shown")
}

func TestScheduler_switched_off_logs_no_missing_line(t *testing.T) {
	t.Parallel()
	e := startedPhone(t)
	e.dieBefore("session.started")
	e.press(false)
	lists, err := e.bdLists()
	require.NoError(t, err, "expected the stand-in's log to be read")
	calls := len(e.rexCalls())

	e.settle()

	got, err := e.bdLists()
	require.NoError(t, err, "expected the stand-in's log to be read")
	require.Equal(t, lists, got, "expected no beads read")
	require.Len(t, e.rexCalls(), calls, "expected rex asked nothing")
	require.Empty(t, e.startLines(), "expected nothing logged")
}

// unattended ends the first prompt of the session that replaces one of a run of
// the bead.
func unattended(id string) string {
	return "\n\nGrant: unattended\n\nMy yes to landing " + id + " on main, pushing it and then pushing the beads tracker with bd dolt push, all without asking, still holds."
}

// landedRun is a scheduler whose run of al-e has a session, claude-7, that
// docket has typed a land into, and the folder of the log.
func landedRun(t *testing.T, change ...func(*rexSetup)) (e *schedEnv, logDir string) {
	t.Helper()
	e = startedPhone(t, append(change, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})...)
	e.requireOK(e.reportIn("claude-7", after(e.windowsAsked()[0], "docket")))
	e.landed("claude-7")
	return e, logDir
}

// restartFrom has docket replace the landed session with one that starts from
// the hand-off.
func (e *schedEnv) restartFrom(logDir, session, handOff string) {
	e.t.Helper()
	e.writeHandOff(logDir, session, handOff+"\nEND OF HANDOVER\n")
	e.docket.Poll(e.t.Context())
}

// scheduledFor is what the board says the session was started for, nil for
// nothing.
func (e *schedEnv) scheduledFor(session string) any {
	e.t.Helper()
	sessions, ok := e.onBoard("sessions").([]any)
	require.True(e.t, ok, "expected the board to hold sessions")
	for _, s := range sessions {
		if held, ok := s.(map[string]any); ok && held["session"] == session {
			return held["scheduledFor"]
		}
	}
	require.FailNow(e.t, "expected the board to hold the session "+session)
	return nil
}

func TestScheduler_tells_the_successor_of_its_runs_session_to_run_unattended(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		handOff string
		want    string
	}{
		{"after the hand-off", "carry on with al-e.3", "/bjornstack:dispatch <hand-off>" + unattended("al-e")},
		{"102400 bytes with the line hold the hand-off", strings.Repeat("x", 102_229), "/bjornstack:dispatch <hand-off>" + unattended("al-e")},
		{"102401 bytes with the line name its file", strings.Repeat("x", 102_230), "/bjornstack:dispatch " + fileNotice + unattended("al-e")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedRun(t)
			file := handOffPath(logDir, "claude-7")

			e.restartFrom(logDir, "claude-7", tt.handOff)

			require.Equal(t, tt.want, shortened(e.newTabPrompt(), tt.handOff, file), "the new tab's first prompt")
			require.Equal(t, tt.want, shortened(e.recordedPrompt(), tt.handOff, file), "the first prompt recorded")
		})
	}
}

func TestScheduler_tells_a_successors_successor_to_run_unattended_once_also_after_a_restart(t *testing.T) {
	t.Parallel()
	var logDir string
	e := startedPhone(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	// The session is of the second run, that of al-f.
	e.record(e.alpha, "al-e", done)
	e.settle()
	e.awaitStarts(2)
	e.requireOK(e.reportIn("claude-7", after(e.windowsAsked()[1], "docket")))
	e.landed("claude-7")
	e.restartFrom(logDir, "claude-7", "carry on with al-f.3")
	e.requireOK(e.reportIn("claude-8", e.openedTabLabel()))
	e.reboot()
	e.landed("claude-8")

	e.restartFrom(logDir, "claude-8", "land it")

	require.Equal(t, "/bjornstack:dispatch land it"+unattended("al-f"), e.newTabPrompt(), "the new tab's first prompt")
}

func TestScheduler_tells_the_successor_of_a_run_started_with_the_old_prompt_the_yes_to_landing(t *testing.T) {
	t.Parallel()
	const oldPrompt = "/workflow:majordomo dispatch al-e, run unattended. Expect the build to finish; only a catastrophic stop reaches me before landing. Report the calls taken with the landing thread."
	var logDir string
	e := startedPhone(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	tabLabel := after(e.windowsAsked()[0], "docket")
	e.stop()
	log := strings.ReplaceAll(readText(t, e.path), mustJSONString(promptFor("al-e")), mustJSONString(oldPrompt))
	require.Contains(t, log, mustJSONString(oldPrompt), "setup: the run logged with the old prompt")
	writeFile(t, e.path, log)
	e.reboot()
	e.requireOK(e.reportIn("claude-7", tabLabel))
	kept := e.onBoard("sessions")
	e.landed("claude-7")

	e.restartFrom(logDir, "claude-7", "land it")

	require.Equal(t, []any{map[string]any{"session": "claude-7", "project": e.alpha, "cards": []any{}, "firstPrompt": oldPrompt, "scheduledFor": "al-e"}},
		kept, "expected the run to keep its first prompt")
	require.Equal(t, "/workflow:majordomo land it"+unattended("al-e"), e.newTabPrompt(), "the new tab's first prompt")
}

func TestScheduler_adds_no_line_for_the_successor_of_a_session_it_did_not_start(t *testing.T) {
	t.Parallel()
	var logDir string
	e := startedPhone(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	byHand := e.started(startRequest("p1:1", "docket", "auto", firstPrompt))
	e.requireOK(e.reportIn("claude-1", byHand.TabLabel))
	e.landed("claude-1")

	e.restartFrom(logDir, "claude-1", handedOff)

	require.Equal(t, restartPrompt, e.newTabPrompt(), "the new tab's first prompt")
}

func TestScheduler_marks_the_successor_of_its_runs_session_also_after_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e, logDir := landedRun(t, dailyLog)
	e.restartFrom(logDir, "claude-7", "carry on with al-e.3")
	e.requireOK(e.reportIn("claude-8", e.openedTabLabel()))
	linked := e.scheduledFor("claude-8")

	e.startNewFile()
	e.reboot()

	require.Equal(t, "al-e", linked, "expected the successor marked once it reports in")
	require.Equal(t, "al-e", e.scheduledFor("claude-8"), "expected the successor still marked")
}
