// What the list of what holds the backlog back says of a bead someone has
// started on: the story's examples, each by what the server hands over of its
// runs, sessions, threads and units. Which reason comes first is in
// internal/backlog.

package server_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	inProgress = "running: in progress"
	ranOut     = "stuck: its run ended unfinished"
	asksYou    = "stuck: waits for your answer"
)

// al1InProgress is al1 as bd lists it once its run has taken it up.
func al1InProgress() readyBead {
	b := al1
	b.Status = "in_progress"
	return b
}

// al1Run is a scheduler that has started al-1, which is in progress since, with
// s-live reported in from the run's tab. s-live is a running session.
func al1Run(t *testing.T) *schedEnv {
	t.Helper()
	e := switchedOn(t, 1, []readyBead{al1, al2})
	e.awaitStarts(1)
	e.requireOK(e.reportIn("s-live", after(e.windowsAsked()[0], "docket")))
	e.beads(e.alpha, al1InProgress(), al2)
	return e
}

// unitOf writes the record of alpha's unit as that of the session.
func (e *schedEnv) unitOf(session, unit, fields string) {
	e.t.Helper()
	path := recordPath(e.alpha, unit)
	e.mkdir(filepath.Dir(path))
	e.put(path, "version: 1\nunit: "+unit+"\nproject: "+e.alpha+"\ntitle: A unit\n"+fields+"session: "+session+"\n")
}

// asks has the session post an ask of alpha.
func (e *schedEnv) asks(session string) {
	e.t.Helper()
	got := e.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project = session, e.alpha }))
	require.Equal(e.t, 200, got.status, "expected the ask to be taken, got %q", got.body)
}

// endedAsTabGone has the pass find the tab of the run gone.
func (e *schedEnv) endedAsTabGone() {
	e.t.Helper()
	e.listsTabs()
	e.settle()
}

// A pass scans the units, so the tests settle after they write a record.
func TestBacklog_a_bead_a_session_started_by_hand_works_on_is_running(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, al1, al2)
	e.knowProjects("al")
	e.record(e.alpha, "al-1", working)

	e.settle()

	require.Equal(t, linesOfAl1(inProgress), e.backlogLines(), "expected al-1 running")
}

func TestBacklog_a_bead_whose_run_lost_its_tab_is_stuck_though_nothing_waits_for_it(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.beads(e.alpha, al1InProgress())

	e.endedAsTabGone()

	require.Equal(t, linesOfAl1(ranOut), e.backlogLines(), "expected al-1 stuck")
}

func TestBacklog_a_failed_run_is_stuck_until_its_own_session_carries_on(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.unitOf("s-live", "al-1", failed)
	e.settle()
	stopped := e.backlogLines()
	e.unitOf("s-live", "al-1", working)

	e.settle()

	require.Equal(t, linesOfAl1(ranOut), stopped, "expected al-1 stuck once its unit failed")
	require.Equal(t, linesOfAl1(inProgress), e.backlogLines(), "expected al-1 running again")
}

func TestBacklog_an_ended_run_that_another_running_session_took_over_is_running(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.endedAsTabGone()
	e.put(filepath.Join(e.sessions, "mine.json"), `{"pid":`+strconv.Itoa(os.Getpid())+`,"sessionId":"s-mine","cwd":`+mustJSONString(e.alpha)+`}`)
	e.unitOf("s-mine", "al-1", working)

	e.settle()

	require.Equal(t, linesOfAl1(inProgress), e.backlogLines(), "expected al-1 running")
}

func TestBacklog_a_run_whose_session_asked_waits_for_you_once_it_stops_until_it_is_answered(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.says("s-live", busy)
	e.asks("s-live")
	working := e.backlogLines()
	e.says("s-live", idle)
	stopped := e.backlogLines()
	e.requireOK(e.answer("c1", "a"))
	picked := e.backlogLines()

	e.requireOK(e.send("s-live"))

	require.Equal(t, linesOfAl1(inProgress), working, "expected al-1 running while its session works")
	require.Equal(t, linesOfAl1(asksYou), stopped, "expected al-1 waiting once its session is idle")
	require.Equal(t, linesOfAl1(asksYou), picked, "expected al-1 waiting while the answer is not sent")
	require.Equal(t, linesOfAl1(inProgress), e.backlogLines(), "expected al-1 running once answered")
}

func TestBacklog_a_run_that_parked_its_ask_waits_for_you_though_nothing_waits_for_the_bead(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.beads(e.alpha, al1InProgress())
	e.asks("s-live")
	e.says("s-live", idle)

	e.requireOK(e.later("c1"))

	require.Equal(t, linesOfAl1(asksYou), e.backlogLines(), "expected al-1 waiting while its thread is parked")
}

func TestBacklog_a_run_whose_session_waits_in_its_tab_waits_for_you(t *testing.T) {
	t.Parallel()
	e := al1Run(t)

	e.says("s-live", waitingOn("permission prompt"))

	require.Equal(t, linesOfAl1(asksYou), e.backlogLines(), "expected al-1 waiting")
}

func TestBacklog_a_run_waits_for_you_only_while_its_unit_is_blocked_on_you(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.unitOf("s-live", "al-1", "standing: blocked\nwaiting on: dk-9\nwhy: its blocker\n")
	e.settle()
	onBead := e.backlogLines()
	e.unitOf("s-live", "al-1", blocked)

	e.settle()

	require.Equal(t, linesOfAl1(inProgress), onBead, "expected al-1 running while blocked on a bead")
	require.Equal(t, linesOfAl1(asksYou), e.backlogLines(), "expected al-1 waiting once blocked on the owner")
}

func TestBacklog_a_run_flagged_as_idle_after_its_nudge_is_stuck(t *testing.T) {
	t.Parallel()
	e := startedRun(t, nil)
	e.idleAt(tenOClock)
	e.logged.hold(twentyPast)
	e.settleAt(twentyPast)

	// One pass alone, as no line says that the flag was raised.
	e.passAt(fortyPast)

	want := `"state":"stuck","reason":"its run is idle"`
	require.Eventually(t, func() bool {
		got, err := e.tryExec(jsonRequest("GET", "/api/backlog", "", ""))
		return err == nil && strings.Contains(got.body, want)
	}, passLimit, 20*time.Millisecond, "expected al-e stuck")
}

// A record that is gone is in no line, so the scan alone tells of it. No pass
// runs here.
func TestBacklog_a_bead_is_no_longer_running_once_the_record_of_its_unit_is_gone(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, al1, al2)
	e.knowProjects("al")
	e.record(e.alpha, "al-1", working)
	e.logStatus("al-1", "working")
	worked := e.backlogLines()
	e.removeRecord(e.alpha, "al-1")

	e.dropUnit("al-1")

	require.Equal(t, linesOfAl1(inProgress), worked, "expected al-1 running while its unit is there")
	require.Equal(t, linesOfAl1("waiting: the scheduler is off"), e.backlogLines(), "expected al-1 waiting again")
}

func TestBacklog_a_failed_run_carries_on_in_its_session_under_a_later_id(t *testing.T) {
	t.Parallel()
	e := al1Run(t)
	e.unitOf("s-live", "al-1", failed)
	e.settle()
	e.put(filepath.Join(e.sessions, "al.json"), `{"pid":`+strconv.Itoa(os.Getpid())+`,"sessionId":"s-new",`+
		`"formerNames":[{"sessionId":"s-live","name":"","until":1}],"cwd":`+mustJSONString(e.alpha)+`}`)
	e.unitOf("s-live", "al-1", working)

	e.settle()

	require.Equal(t, linesOfAl1(inProgress), e.backlogLines(), "expected al-1 running")
}
