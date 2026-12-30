// Black-box budget: a phase with no stories that the scheduler starts for them,
// a phase that waits for another, which it leaves alone, and the session that
// replaces that of such a run. Which beads are started for their stories, the
// order with the builds, that each is started once, the open tab whose start was
// not logged, a restart and the state file of before are rules of
// internal/backlog/scheduler. schedEnv is that of scheduler_test.go.

package server_test

import (
	"path/filepath"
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
