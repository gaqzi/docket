// Which beads are started to have their stories written, and what a round does
// with them, with made-up Rex and beads.

package scheduler_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/log"
	"docket/internal/logline"
)

// stillLabelled is b with the label that asks for its stories.
func stillLabelled(b scheduler.Bead) scheduler.Bead {
	b.Bead.Labels = []string{"ready:define"}
	return b
}

// awaiting is b, awaiting its stories and of the priority.
func awaiting(priority int, b scheduler.Bead) scheduler.Bead {
	b = stillLabelled(b)
	b.Bead.AwaitsStories = true
	b.Bead.Priority = priority
	return b
}

// forStories is b as a candidate to have its stories written.
func forStories(b scheduler.Bead) scheduler.Bead {
	b.ForStories = true
	return b
}

func TestCandidates_takes_a_bead_that_awaits_its_stories(t *testing.T) {
	phase := awaiting(0, under("al-e", "al-e.1", "epic", "open"))
	lone := awaiting(0, under("", "al-9", "story", "open"))
	child := awaiting(0, under("al-e", "al-e.3", "story", "open"))
	story := under("al-e.1", "al-e.1.1", "story", "open")
	subEpic := under("al-e.1", "al-e.1.2", "epic", "open")
	tests := []struct {
		name  string
		beads []scheduler.Bead
		want  []scheduler.Bead
	}{
		{"an epic with no child, whatever its parent", []scheduler.Bead{phase}, []scheduler.Bead{forStories(phase)}},
		{"an epic with an open story", []scheduler.Bead{phase, story}, []scheduler.Bead{forStories(phase)}},
		{"an epic with an open epic under it", []scheduler.Bead{phase, subEpic}, nil},
		{"a story with no parent", []scheduler.Bead{lone}, []scheduler.Bead{forStories(lone)}},
		{"a story under an epic", []scheduler.Bead{child}, nil},
		{"an epic with no child that is ready to be built too", []scheduler.Bead{ready(0, phase)}, []scheduler.Bead{forStories(ready(0, phase))}},
		{"an epic with an open story that is ready to be built too", []scheduler.Bead{ready(0, phase), story}, []scheduler.Bead{forStories(ready(0, phase))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scheduler.Candidates(tt.beads)

			require.Equal(t, tt.want, got, "expected these candidates")
		})
	}
}

// storiesStarted is the start of the run that writes the stories of the bead in
// /work/shop, under session.
func storiesStarted(seq int, bead, tabLabel, session string) log.Line {
	l := line(seq, "scheduler", logline.ActionSchedulerStarted,
		`{"epic":"`+bead+`","title":"Phone app","project":"/work/shop","token":"`+tabLabel+`","window":"window:w1","session":"`+session+`","for":"stories"}`)
	l.At = minute(seq)
	return l
}

func TestRuns_Next_starts_a_bead_once_for_its_stories_and_once_to_build_it(t *testing.T) {
	build := readyBead("dk-6")
	stories := forStories(readyBead("dk-6"))
	written := []log.Line{storiesStarted(1, "dk-6", "dk-30", "s9"), runEnded(2, "dk-6", "tab gone")}
	built := []log.Line{runStarted(1, "dk-6", "dk-30", "s9"), runEnded(2, "dk-6", "tab gone")}
	tests := []struct {
		name   string
		lines  []log.Line
		bead   scheduler.Bead
		want   scheduler.Bead
		wantOK bool
	}{
		{"no stories twice", written, stories, scheduler.Bead{}, false},
		{"a build after the stories", written, build, build, true},
		{"no stories after a build", built, stories, scheduler.Bead{}, false},
		{"no build after stories and a build", append(written[:2:2], runStarted(3, "dk-6", "dk-31", "s1"), runEnded(4, "dk-6", "tab gone")), build, scheduler.Bead{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)
			worked := func(string, string) bool { return false }

			got, _, ok := rs.Next([]scheduler.Bead{tt.bead}, 1, worked)

			require.Equal(t, tt.wantOK, ok, "expected this ok from Next()")
			require.Equal(t, tt.want, got, "expected this next bead from Next()")
		})
	}
}

// storyRound is startingRound of the beads with logged, the tab labels the log
// has a tab of.
func (m *madeUp) storyRound(open map[string]string, logged []string, beads ...scheduler.Bead) *scheduler.Round {
	round := m.startingRound(nil, open, nil)
	round.Beads = reads(beads...)
	look := round.Look
	round.Look = func(f func(scheduler.Held)) {
		look(func(held scheduler.Held) {
			held.StartedTab = func(label string) (logline.Started, bool) {
				return logline.Started{TabLabel: label, Tab: "window:w2"}, slices.Contains(logged, label)
			}
			f(held)
		})
	}
	return round
}

// tabLabels is tabLabelsOf the runs.
func (m *madeUp) tabLabels() []string { return tabLabelsOf(m.runs) }

// tabLabelsOf is the tab label of each run held.
func tabLabelsOf(rs *scheduler.Runs) []string {
	labels := []string{}
	for _, r := range rs.List() {
		labels = append(labels, r.TabLabel)
	}
	return labels
}

func TestRound_Run_logs_the_start_of_a_story_tab_nobody_wrote_down_only_before_any_run_of_its_bead(t *testing.T) {
	phase := under("al-e", "al-e.1", "epic", "open")
	stories := map[string]string{"stories-al-e.1": "window:w2"}
	both := map[string]string{"stories-al-e.1": "window:w2", "tab-al-e.1": "window:w1"}
	tests := []struct {
		name   string
		lines  []log.Line
		open   map[string]string
		logged []string
		bead   scheduler.Bead
		want   []string
		writes int
	}{
		{"of a bead that awaits them", nil, stories, nil, awaiting(0, phase), []string{"dk-30", "stories-al-e.1"}, 1},
		{"of a bead with no label", nil, stories, nil, phase, []string{"dk-30", "stories-al-e.1"}, 1},
		{"before that of the build tab", nil, both, nil, phase, []string{"dk-30", "tab-al-e.1"}, 2},
		{"not after the build tab the log has", nil, stories, []string{"tab-al-e.1"}, phase, []string{"dk-30", "tab-al-e.1"}, 1},
		{"not once the stories were started", []log.Line{storiesStarted(3, "al-e.1", "dk-31", "s2")}, stories, nil, phase, []string{"dk-30", "dk-31"}, 0},
		{"not once the build was started", []log.Line{runStarted(3, "al-e.1", "dk-31", "s2")}, stories, nil, phase, []string{"dk-30", "dk-31"}, 0},
		{"and the build tab once the stories were started", []log.Line{storiesStarted(3, "al-e.1", "dk-31", "s2"), runEnded(4, "al-e.1", "tab gone")}, both, nil, phase, []string{"dk-30", "tab-al-e.1"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.apply(tt.lines...)
			round := m.storyRound(tt.open, tt.logged, tt.bead)
			round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }

			round.Run(t.Context(), minute(3))

			require.Equal(t, tt.want, m.tabLabels(), "expected these runs held")
			require.Empty(t, m.opened(), "expected no tab opened")
			require.Len(t, m.wrote("wrote scheduler.started"), tt.writes, "expected this many starts logged")
		})
	}
}

// wrote is each of did that is what.
func (m *madeUp) wrote(what string) []string {
	return slices.DeleteFunc(slices.Clone(m.did), func(did string) bool { return did != what })
}

func TestRound_Run_ends_a_story_run_whose_tab_is_gone_once_and_starts_no_other(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	m.apply(storiesStarted(3, "al-e.1", "stories-al-e.1", "s2"))
	round := m.startingRound(nil, nil, nil)
	round.Beads = reads(awaiting(1, under("al-e", "al-e.1", "epic", "open")))
	round.Tabs = func(context.Context) ([]string, error) { return nil, nil }

	round.Run(t.Context(), minute(5))
	round.Run(t.Context(), minute(6))

	require.Equal(t, []string{`{"epic":"dk-2","why":"tab gone"}`, `{"epic":"al-e.1","why":"tab gone"}`}, m.endings,
		"expected one end of each run whose tab is gone")
	require.Empty(t, m.opened(), "expected no tab opened")
}

func TestRuns_takes_the_earlier_run_of_a_bead_out_at_the_start_of_another(t *testing.T) {
	rs, _ := apply(t,
		storiesStarted(1, "dk-6", "dk-30", "s9"),
		line(2, "s4", logline.ActionLinked, `{"tab":"dk-30"}`),
		runStarted(3, "dk-8", "dk-31", "s2"),
		runStarted(4, "dk-6", "dk-32", "s1"))

	got := tabLabelsOf(rs)

	require.Equal(t, []string{"dk-31", "dk-32"}, got, "expected the story run of dk-6 taken out")
	require.Equal(t, []bool{true, true, false}, []bool{rs.MarkedAfter("s9", 3), rs.MarkedAfter("s4", 3), rs.MarkedAfter("s2", 3)},
		"expected the sessions of the run taken out to be changed by the line, and no other")
	require.False(t, rs.MarkedAfter("s9", 4), "expected no change of the session after the line that took its run out")
	require.Empty(t, rs.ScheduledFor("dk-30"), "expected the tab of the run taken out to be of no run")
}

// buildOfPhaseStarted is the lines of the story run of al-e.1 taken out by the
// build of its bead, followed by more.
func buildOfPhaseStarted(more ...log.Line) []log.Line {
	return append([]log.Line{storiesStarted(1, "al-e.1", "stories-al-e.1", "s2"), runStarted(2, "al-e.1", "build-al-e.1", "s3")}, more...)
}

// Each tab is one of the run that writes the stories of al-e.1.
func TestRuns_SuccessorEnding_of_a_tab_of_a_story_run_is_that_of_the_stories(t *testing.T) {
	tests := []struct {
		name     string
		lines    []log.Line
		tabLabel string
	}{
		{"finished, with no build yet", []log.Line{storyRunOfPhase(), written(4, "al-e.1")}, "stories-al-e.1"},
		{"taken out by the build", buildOfPhaseStarted(), "stories-al-e.1"},
		{"and the build has left the runs held", buildOfPhaseStarted(line(3, "scheduler", logline.ActionSchedulerLeft, `{"epic":"al-e.1"}`)), "stories-al-e.1"},
		{"the successor of a successor, both opened after the build started", buildOfPhaseStarted(
			line(3, "s2", logline.ActionStarted, `{"token":"stories-next"}`),
			line(4, "s5", logline.ActionLinked, `{"tab":"stories-next"}`),
			line(5, "s5", logline.ActionStarted, `{"token":"stories-third"}`)), "stories-third"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)

			got := rs.SuccessorEnding(tt.tabLabel)

			require.Equal(t, "\n\nI am not here while you work. This is still only to write the stories of al-e.1: build nothing and land nothing. "+
				"Do not claim al-e.1: docket builds it only while its status is open.", got, "expected the story ending, with no grant")
		})
	}
}

// The run of dk-2, a build, is of the same made-up idle session as the story run
// of al-e.1.
func TestRuns_Stuck_judges_a_story_run_without_the_unit_of_its_bead(t *testing.T) {
	m := newMadeUp(t)
	m.apply(storiesStarted(3, "al-e.1", "stories-al-e.1", "s2"))
	recorded := func(string, string) scheduler.LiveUnit { return scheduler.LiveUnit{Found: true} }

	got := m.runs.Stuck(recorded)

	require.Equal(t, []scheduler.StuckRun{{Bead: "al-e.1", Session: "s1", TabLabel: "stories-al-e.1", Tab: "window:w1", Since: minute(2)}},
		got, "expected the story run stuck, and the build not, as its unit is under way")
}

func TestLoad_takes_the_scheduler_file_of_a_log_with_two_builds_of_one_bead(t *testing.T) {
	_, before := apply(t, runStarted(1, "al-e.1", "dk-30", "s9"), runStarted(2, "al-e.1", "dk-31", "s1"))
	_, set := newSet()

	_, damaged, err := set.Load(map[string][]byte{"scheduler": texts(t, before)["scheduler"]}, 0, 2)

	require.NoError(t, err, "expected the file to be read")
	require.Empty(t, damaged, "expected the file docket wrote to be whole")
}

func TestLoad_takes_the_beads_started_for_their_stories_from_a_scheduler_file(t *testing.T) {
	_, written := apply(t, storiesStarted(1, "al-e.1", "dk-30", "s9"), runEnded(2, "al-e.1", "tab gone"))
	const builtBefore = `{"format":3,"seq":1,"state":{"On":true,"Started":["al-f"],"Runs":null}}`
	phase, built := forStories(readyBead("al-e.1")), forStories(readyBead("al-f"))
	require.Contains(t, string(texts(t, written)["scheduler"]), `"format":4,`, "expected a format that an earlier docket does not take")
	tests := []struct {
		name string
		file []byte
		want []scheduler.Bead
	}{
		{"one docket wrote", texts(t, written)["scheduler"], []scheduler.Bead{built}},
		{"one of format 3, which holds none", []byte(builtBefore), []scheduler.Bead{phase}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, set := newSet()

			_, damaged, err := set.Load(map[string][]byte{"scheduler": tt.file}, 0, 2)

			require.NoError(t, err, "expected the file to be read")
			require.Empty(t, damaged, "expected the file to be whole")
			require.Equal(t, tt.want, mayStart(rs, phase, built), "expected these still to be started")
		})
	}
}

// mayStart is which of the beads the runs may still start.
func mayStart(rs *scheduler.Runs, beads ...scheduler.Bead) []scheduler.Bead {
	var may []scheduler.Bead
	for _, b := range beads {
		if next, _, ok := rs.Next([]scheduler.Bead{b}, 8, func(string, string) bool { return false }); ok {
			may = append(may, next)
		}
	}
	return may
}

func TestRuns_takes_no_status_line_for_a_run_that_writes_stories(t *testing.T) {
	for _, status := range []string{`"standing":"done"`, `"standing":"landed"`, `"standing":"working","state":"failed","why":"tests fail"`} {
		t.Run(status, func(t *testing.T) {
			rs, _ := apply(t, storiesStarted(1, "dk-6", "dk-30", "s9"),
				line(2, "s9", logline.ActionStatus, `{"project":"/work/shop","unit":"dk-6",`+status+`}`))

			got := rs.Unfinished()

			require.Equal(t, []scheduler.UnfinishedRun{{Bead: "dk-6", Tab: "window:w1"}}, got, "expected the run as it was")
			require.Equal(t, "writing stories", rs.List()[0].Standing, "expected the run as it was")
		})
	}
}

// Beside the run of dk-2, which holds one slot.
func TestRound_Run_starts_stories_and_builds_in_one_order_and_each_bead_once(t *testing.T) {
	phase := under("al-e", "al-e.1", "epic", "open")
	story := func(priority int) scheduler.Bead { return ready(priority, under("", "al-9", "story", "open")) }
	built := []log.Line{runStarted(3, "al-e.1", "tab-al-e.1", "s2")}
	tests := []struct {
		name   string
		lines  []log.Line
		slots  int
		beads  []scheduler.Bead
		opened []string
		held   []string
	}{
		{"a story to build before a phase of a later priority", nil, 2, []scheduler.Bead{awaiting(2, phase), story(1)},
			[]string{"opened tab-al-9"}, []string{"dk-30", "tab-al-9"}},
		{"a phase to write stories for before a story of a later priority", nil, 2, []scheduler.Bead{awaiting(1, phase), story(2)},
			[]string{"opened stories-al-e.1"}, []string{"dk-30", "stories-al-e.1"}},
		{"a story run keeps its slot", []log.Line{storiesStarted(3, "al-e.1", "stories-al-e.1", "s2")}, 2, []scheduler.Bead{story(1)},
			[]string{}, []string{"dk-30", "stories-al-e.1"}},
		{"no stories while the build is unfinished", built, 3, []scheduler.Bead{awaiting(1, phase)},
			[]string{}, []string{"dk-30", "tab-al-e.1"}},
		{"no stories once the build has landed", append(built[:1:1], landedRun(4, "al-e.1")), 3, []scheduler.Bead{awaiting(1, phase)},
			[]string{}, []string{"dk-30", "tab-al-e.1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			m.apply(tt.lines...)
			round := m.startingRound(nil, nil, nil)
			round.Beads = reads(tt.beads...)
			round.UnsetSlots = tt.slots
			round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }

			round.Run(t.Context(), minute(5))
			round.Run(t.Context(), minute(6))

			require.Equal(t, tt.opened, append([]string{}, m.opened()...), "expected these tabs opened")
			require.Equal(t, tt.held, m.tabLabels(), "expected these runs held")
		})
	}
}

// writtenPhase is the epic al-e.1 once its stories are written, ready to be
// built, and its one story.
func writtenPhase() []scheduler.Bead {
	return []scheduler.Bead{ready(0, under("al-e", "al-e.1", "epic", "open")), under("al-e.1", "al-e.1.1", "story", "open")}
}

// roundOf is a round of a scheduler that is on, told the lines, which reads the
// beads and has two slots, one of which the run of dk-2 holds.
func (m *madeUp) roundOf(lines []log.Line, beads ...scheduler.Bead) *scheduler.Round {
	m.t.Helper()
	m.switchOn()
	m.apply(lines...)
	round := m.startingRound(nil, nil, nil)
	round.Beads = reads(beads...)
	round.UnsetSlots = 2
	round.Tabs = func(context.Context) ([]string, error) { return []string{"window:w1", "window:w2"}, nil }
	return round
}

// storyRunOfPhase is the start of the run that writes the stories of al-e.1.
func storyRunOfPhase() log.Line { return storiesStarted(3, "al-e.1", "stories-al-e.1", "s2") }

func TestRound_Run_starts_the_build_in_the_slot_of_a_story_run_that_has_finished(t *testing.T) {
	m := newMadeUp(t)
	round := m.roundOf([]log.Line{storyRunOfPhase()}, writtenPhase()...)

	round.Run(t.Context(), minute(5))
	round.Run(t.Context(), minute(6))

	require.Len(t, m.wrote("wrote scheduler.defined"), 1, "expected the finish logged once")
	require.Equal(t, []string{"opened tab-al-e.1"}, m.opened(), "expected the build opened")
	require.Equal(t, []string{"dk-30", "tab-al-e.1"}, m.tabLabels(), "expected the build in place of the story run")
}

// elsewhere is b in another project.
func elsewhere(b scheduler.Bead) scheduler.Bead {
	b.Project = "/work/other"
	return b
}

// Each leaves the run of al-e.1 writing its stories.
func TestRound_Run_finishes_no_story_run(t *testing.T) {
	phase := under("al-e", "al-e.1", "epic", "open")
	tests := []struct {
		name  string
		beads []scheduler.Bead
	}{
		{"while its bead has the label, also when bd ready does not list it", []scheduler.Bead{stillLabelled(phase)}},
		{"while only another project's bead of the same id lacks it", []scheduler.Bead{elsewhere(phase)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			round := m.roundOf([]log.Line{storyRunOfPhase()}, tt.beads...)

			round.Run(t.Context(), minute(5))

			require.Empty(t, m.wrote("wrote scheduler.defined"), "expected no finish logged")
		})
	}
}

// written is the line that says the stories of the bead are written.
func written(seq int, bead string) log.Line {
	return line(seq, "scheduler", logline.ActionSchedulerDefined, `{"epic":"`+bead+`"}`)
}

// The run of dk-2 is of the same made-up idle session as the story run of
// al-e.1.
func TestRuns_takes_a_finished_story_run_as_over(t *testing.T) {
	m := newMadeUp(t)
	m.apply(storyRunOfPhase(), written(4, "al-e.1"))
	noUnit := func(string, string) scheduler.LiveUnit { return scheduler.LiveUnit{} }
	weekOn := minute(3).Add(7*24*time.Hour + time.Second)

	stuck := m.runs.Stuck(noUnit)
	unfinished := m.runs.Unfinished()
	leaving := m.runs.LongOver(weekOn, func(string) bool { return false })

	require.Equal(t, []string{"dk-2"}, []string{stuck[0].Bead}, "expected no nudge or flag for al-e.1")
	require.Len(t, stuck, 1, "expected dk-2 alone to be stuck")
	require.Equal(t, []scheduler.UnfinishedRun{{Bead: "dk-2", Tab: "window:w1"}}, unfinished, "expected al-e.1 to take no slot")
	require.Equal(t, []log.Entry{{Session: "scheduler", Action: logline.ActionSchedulerLeft, Data: logline.SchedulerLeft{Bead: "al-e.1"}}}, leaving, "expected al-e.1 to leave a week after its start")
}

// refusingFinishes has each scheduler.defined line of round fail with refusal
// while it is set.
func (m *madeUp) refusingFinishes(round *scheduler.Round, refusal *error) {
	look := round.Look
	round.Look = func(f func(scheduler.Held)) {
		look(func(held scheduler.Held) {
			held.RecordBegun = func(session, kind string, data any) error {
				if kind == logline.ActionSchedulerDefined && *refusal != nil {
					return *refusal
				}
				return m.write(session, kind, data)
			}
			f(held)
		})
	}
}

func TestRound_Run_holds_the_build_back_until_the_finish_of_the_story_run_is_logged(t *testing.T) {
	m := newMadeUp(t)
	round := m.roundOf([]log.Line{storyRunOfPhase()}, writtenPhase()...)
	round.UnsetSlots = 3
	refusal := errors.New("disk full")
	m.refusingFinishes(round, &refusal)

	round.Run(t.Context(), minute(5))
	openedUnlogged, said := m.opened(), m.stderr.String()
	refusal = nil
	round.Run(t.Context(), minute(6))

	require.Empty(t, openedUnlogged, "expected no build before the finish is logged")
	require.Equal(t, "scheduler cannot log that the stories of al-e.1 are written: disk full\n", said, "expected the failure on stderr")
	require.Len(t, m.wrote("wrote scheduler.defined"), 1, "expected the finish logged by the next round")
	require.Equal(t, []string{"opened tab-al-e.1"}, m.opened(), "expected the build opened once it is")
}

func TestRound_Run_logs_no_finish_of_a_story_run_that_has_ended_and_builds_its_bead(t *testing.T) {
	m := newMadeUp(t)
	round := m.roundOf([]log.Line{storyRunOfPhase()}, writtenPhase()...)
	round.Tabs = func(context.Context) ([]string, error) { return nil, nil }

	round.Run(t.Context(), minute(5))

	require.Equal(t, []string{`{"epic":"dk-2","why":"tab gone"}`, `{"epic":"al-e.1","why":"tab gone"}`}, m.endings,
		"expected one end of each run whose tab is gone")
	require.Empty(t, m.wrote("wrote scheduler.defined"), "expected no finish logged")
	require.Equal(t, []string{"opened tab-al-e.1"}, m.opened(), "expected the build opened")
}

func TestLoad_takes_a_finished_story_run_from_a_scheduler_file_as_finished(t *testing.T) {
	_, before := apply(t, storyRunOfPhase(), written(4, "al-e.1"))
	rs, set := newSet()

	_, damaged, err := set.Load(map[string][]byte{"scheduler": texts(t, before)["scheduler"]}, 0, 5)

	require.NoError(t, err, "expected the file to be read")
	require.Empty(t, damaged, "expected the file to be whole")
	require.Empty(t, rs.Unfinished(), "expected the run finished still")
}

func TestRound_Run_finishes_the_story_run_of_a_bead_that_is_not_to_be_built(t *testing.T) {
	m := newMadeUp(t)
	phase := under("al-e", "al-e.1", "epic", "open")
	round := m.roundOf([]log.Line{storyRunOfPhase()}, phase, ready(0, under("", "al-9", "story", "open")))

	round.Run(t.Context(), minute(5))

	require.Len(t, m.wrote("wrote scheduler.defined"), 1, "expected the finish logged")
	require.Equal(t, []string{"opened tab-al-9"}, m.opened(), "expected al-9 alone started, in the freed slot")
}

func TestRuns_List_says_which_step_a_story_run_is_at(t *testing.T) {
	tests := []struct {
		name  string
		lines []log.Line
		want  string
	}{
		{"from its start", []log.Line{storyRunOfPhase()}, "writing stories"},
		{"once it is finished", []log.Line{storyRunOfPhase(), written(4, "al-e.1")}, "stories written"},
		{"when it ended before that", []log.Line{storyRunOfPhase(), runEnded(4, "al-e.1", "tab gone")}, "ended"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)

			got := rs.List()[0].Standing

			require.Equal(t, tt.want, got, "expected this standing")
		})
	}
}
