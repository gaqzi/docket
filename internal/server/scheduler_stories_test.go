// Black-box budget: a phase with no stories that the scheduler starts for them,
// a phase that waits for another, which it leaves alone, and the session that
// replaces that of such a run. Which beads are started for their stories, the
// order with the builds, that each is started once, the open tab whose start was
// not logged, a restart and the state file of before are rules of
// internal/backlog/scheduler. schedEnv is that of scheduler_test.go.

package server_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// awaiting is b waiting for its stories to be written, in place of waiting to be
// built.
func awaiting(b readyBead) readyBead {
	b.Labels = []string{"ready:define"}
	return b
}

func storyPromptFor(id string) string {
	return "/bjornstack:story-definition " + id + "\n\nI am not here while you work. Put what only I can decide on the docket, and the calls I might want changed on the feed. Write the stories only: build nothing and land nothing. Do not claim " + id + ": docket builds it only while its status is open."
}

func TestScheduler_has_the_stories_of_a_phase_with_none_written(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha,
		ofType("epic", unlabelled(epic("al-e", "Phone app", 0))),
		childOf("al-e", ofType("epic", awaiting(epic("al-e.1", "Install it", 1)))))
	e.knowProjects("al")

	e.switchOn()
	e.settle()

	asked := e.windowsAsked()
	require.Len(t, asked, 1, "expected rex asked for one tab")
	tabLabel := after(asked[0], "docket")
	require.Equal(t, []opening{{Dir: e.alpha, Mode: "bypassPermissions", Prompt: storyPromptFor("al-e.1")}}, e.openings(), "expected the tab of al-e.1's stories")
	require.Equal(t, loggedLine{"scheduler", "scheduler.started", map[string]any{"epic": "al-e.1", "title": "Install it", "project": e.alpha, "token": tabLabel, "window": "window:w1", "for": "stories"}},
		e.startLines()[1], "expected the start logged as one for the stories")
	require.Equal(t, []string{"session.started", "scheduler.started"}, e.startActions(), "expected one start logged")
}

func TestScheduler_tells_the_successor_of_a_story_run_to_write_the_stories_only(t *testing.T) {
	t.Parallel()
	var logDir string
	e := newScheduler(t, "linux", func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	e.beads(e.alpha, ofType("epic", awaiting(epic("al-e.1", "Install it", 1))))
	e.knowProjects("al")
	e.switchOn()
	e.awaitStarts(1)
	e.requireOK(e.reportIn("claude-7", after(e.windowsAsked()[0], "docket")))
	e.landed("claude-7")

	e.restartFrom(logDir, "claude-7", "carry on with al-e.1")

	require.Equal(t, "/bjornstack:story-definition carry on with al-e.1\n\nI am not here while you work. This is still only to write the stories of al-e.1: build nothing and land nothing. Do not claim al-e.1: docket builds it only while its status is open.",
		e.newTabPrompt(), "the new tab's first prompt")
}

func TestScheduler_leaves_a_phase_that_waits_for_another_alone(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux", atOnce(2))
	first := childOf("al-e", ofType("epic", awaiting(epic("al-e.1", "Install it", 2))))
	e.beads(e.alpha, first, childOf("al-e", ofType("epic", awaiting(epic("al-e.2", "Use it", 1)))))
	e.put(filepath.Join(e.alpha, ".ready.json"), mustJSONString([]readyBead{first}))
	e.knowProjects("al")

	e.switchOn()
	e.settle()

	require.Equal(t, []opening{{Dir: e.alpha, Mode: "bypassPermissions", Prompt: storyPromptFor("al-e.1")}}, e.openings(), "expected the only tab to be for al-e.1")
}

// definedLines is the log's scheduler.defined lines.
func (e *schedEnv) definedLines() []loggedLine {
	e.t.Helper()
	return slices.DeleteFunc(append([]loggedLine{}, e.lines()...), func(l loggedLine) bool { return l.Action != "scheduler.defined" })
}

// blocking makes the beads what alpha's bd lists, of which it says that all but
// the last are ready.
func (e *schedEnv) blocking(beads ...readyBead) {
	e.t.Helper()
	e.beads(e.alpha, beads...)
	e.put(filepath.Join(e.alpha, ".ready.json"), mustJSONString(beads[:len(beads)-1]))
}

func TestScheduler_writes_and_builds_the_phases_of_a_feature_one_after_the_other(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	phase := func(id string) readyBead { return childOf("al-e", ofType("epic", epic(id, "A phase", 1))) }
	story := func(parent string) readyBead {
		return childOf(parent, ofType("story", unlabelled(epic(parent+".1", "A story", 1))))
	}
	e.blocking(awaiting(phase("al-e.1")), awaiting(phase("al-e.2")))
	e.knowProjects("al")
	e.switchOn()
	e.settle()
	e.requireOK(e.reportIn("claude-7", after(e.windowsAsked()[0], "docket")))
	seq := mustJSONString(e.onBoard("seq"))

	e.blocking(phase("al-e.1"), story("al-e.1"), awaiting(phase("al-e.2")))
	e.settle()
	changes := e.do("GET", "/api/snapshot?since="+seq, "", "")
	e.record(e.alpha, "al-e.1", landed)
	e.logStatus("al-e.1", "landed")
	e.beads(e.alpha, awaiting(phase("al-e.2")))
	e.settle()
	e.beads(e.alpha, phase("al-e.2"), story("al-e.2"))
	e.settle()

	require.Equal(t, []opening{
		{Dir: e.alpha, Mode: "bypassPermissions", Prompt: storyPromptFor("al-e.1")},
		dispatched(e.alpha, "al-e.1"),
		{Dir: e.alpha, Mode: "bypassPermissions", Prompt: storyPromptFor("al-e.2")},
		dispatched(e.alpha, "al-e.2"),
	}, e.openings(), "expected each phase's stories and then its build")
	require.Equal(t, []loggedLine{
		{"scheduler", "scheduler.defined", map[string]any{"epic": "al-e.1"}},
		{"scheduler", "scheduler.defined", map[string]any{"epic": "al-e.2"}},
	}, e.definedLines(), "expected a line as each phase's stories were written")
	require.Equal(t, 200, changes.status, "expected the changes, got %s", changes.body)
	require.Equal(t, []any{map[string]any{"session": "claude-7", "project": e.alpha, "cards": []any{}, "firstPrompt": storyPromptFor("al-e.1")}},
		decodeMap(t, changes.body)["sessions"], "expected the session that wrote the stories changed, and no longer marked")
}

func TestScheduler_takes_a_story_run_as_unfinished_while_the_beads_of_its_project_cannot_be_read(t *testing.T) {
	t.Parallel()
	e := newScheduler(t, "linux")
	e.beads(e.alpha, ofType("epic", awaiting(epic("al-e.1", "Install it", 1))))
	beta := e.project(filepath.Join(e.workspace, "beta"), "be")
	e.beads(beta)
	e.knowProjects("al", "be")
	e.switchOn()
	e.settle()
	e.beads(beta, ofType("story", epic("be-9", "Beta", 1)))
	e.beads(e.alpha, ofType("epic", epic("al-e.1", "Install it", 1)))
	e.put(filepath.Join(e.alpha, ".listfail"), lockedDB)

	e.settle()

	require.Empty(t, e.definedLines(), "expected no finish logged")
	require.Len(t, e.openings(), 1, "expected no tab beside that of al-e.1's stories")
}
