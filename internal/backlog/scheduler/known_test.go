// What the scheduler hands the backlog of each bead, for its standing.

package scheduler_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/log"
	"docket/internal/logline"
)

// shopSection is the section of /work/shop with a bead of each id, each with the
// labels.
func shopSection(labels []string, ids ...string) []backlog.Section {
	section := backlog.Section{Project: "/work/shop"}
	for _, id := range ids {
		section.Beads = append(section.Beads, backlog.Bead{ID: id, Status: "open", Type: "task", Labels: labels})
	}
	return []backlog.Section{section}
}

func unitFailed(seq int, bead string) log.Line {
	return line(seq, "s1", logline.ActionStatus, `{"project":"/work/shop","unit":"`+bead+`","standing":"working","state":"failed"}`)
}

// runStartedElsewhere is runStarted of a run of /work/zoo.
func runStartedElsewhere(seq int, bead string) log.Line {
	return line(seq, "scheduler", logline.ActionSchedulerStarted,
		`{"epic":"`+bead+`","project":"/work/zoo","token":"zoo-`+bead+`","window":"window:w1"}`)
}

// storyRunStarted is runStarted of a run that writes the stories of the bead.
func storyRunStarted(seq int, bead string) log.Line {
	return line(seq, "scheduler", logline.ActionSchedulerStarted,
		`{"epic":"`+bead+`","project":"/work/shop","token":"stories-`+bead+`","window":"window:w1","for":"stories"}`)
}

func statusOf(seq int, bead, standing string) log.Line {
	return line(seq, "s1", logline.ActionStatus, `{"project":"/work/shop","unit":"`+bead+`","standing":"`+standing+`"}`)
}

func TestKnown_Fill_names_the_beads_of_which_a_run_is_going(t *testing.T) {
	t.Parallel()
	started := runStarted(1, "dk-2", "dk-30", "s1")
	stories := storyRunStarted(1, "dk-2")
	going := map[string]bool{"dk-2": true}
	for _, tt := range []struct {
		name  string
		lines []log.Line
		want  map[string]bool
	}{
		{"no run", nil, map[string]bool{}},
		{"a run", []log.Line{started}, going},
		{"a run of another project", []log.Line{runStartedElsewhere(1, "dk-2")}, map[string]bool{}},
		{"a run ready to land", []log.Line{started, statusOf(2, "dk-2", "done")}, going},
		{"a landed run", []log.Line{started, statusOf(2, "dk-2", "landed")}, map[string]bool{}},
		{"an ended run", []log.Line{started, runEnded(2, "dk-2", "tab gone")}, map[string]bool{}},
		{"a run writing stories", []log.Line{stories}, going},
		{"a run whose stories are written", []log.Line{stories, line(2, "scheduler", logline.ActionSchedulerDefined, `{"epic":"dk-2"}`)},
			map[string]bool{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)
			sections := shopSection(nil, "dk-2", "dk-3")

			rs.Known().Fill(sections, scheduler.Tries{})

			require.Equal(t, tt.want, sections[0].Going, "expected the going runs")
		})
	}
}

func TestKnown_Fill_gives_each_run_that_is_going_or_ended_unfinished(t *testing.T) {
	t.Parallel()
	started := runStarted(1, "dk-2", "dk-30", "s1")
	stories := storyRunStarted(1, "dk-2")
	ended := runEnded(2, "dk-2", "tab gone")
	sessions := []string{"s1"}
	of := func(run backlog.Run) map[string]backlog.Run { return map[string]backlog.Run{"dk-2": run} }
	for _, tt := range []struct {
		name  string
		lines []log.Line
		want  map[string]backlog.Run
	}{
		{"no run", nil, map[string]backlog.Run{}},
		{"a run", []log.Line{started}, of(backlog.Run{Sessions: sessions})},
		{"a run writing stories", []log.Line{stories}, of(backlog.Run{ForStories: true})},
		{"an ended run", []log.Line{started, ended}, of(backlog.Run{Ended: true, Sessions: sessions})},
		{"a run whose unit failed, which no pass has ended yet", []log.Line{started, unitFailed(2, "dk-2")},
			of(backlog.Run{Ended: true, Sessions: sessions})},
		{"a run of another project", []log.Line{runStartedElsewhere(1, "dk-2")}, map[string]backlog.Run{}},
		{"an ended run whose unit landed since", []log.Line{started, ended, statusOf(3, "dk-2", "landed")}, map[string]backlog.Run{}},
		{"a landed run", []log.Line{started, statusOf(2, "dk-2", "landed")}, map[string]backlog.Run{}},
		{"a run whose stories are written", []log.Line{stories, line(2, "scheduler", logline.ActionSchedulerDefined, `{"epic":"dk-2"}`)},
			map[string]backlog.Run{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)
			sections := shopSection(nil, "dk-2", "dk-3")

			rs.Known().Fill(sections, scheduler.Tries{})

			require.Equal(t, tt.want, sections[0].Runs, "expected the runs")
		})
	}
}

func TestKnown_Fill_names_the_beads_started_before_and_says_whether_the_scheduler_is_off(t *testing.T) {
	t.Parallel()
	const ready, define = "ready:dispatch", "ready:define"
	built := runStarted(1, "dk-2", "dk-30", "s1")
	written := storyRunStarted(1, "dk-2")
	before := map[string]bool{"dk-2": true}
	for _, tt := range []struct {
		name   string
		lines  []log.Line
		label  string
		before map[string]bool
		off    bool
	}{
		{"never started, and never switched on", nil, ready, map[string]bool{}, true},
		{"built before", []log.Line{built, switched(2, "true")}, ready, before, false},
		{"built before, now to have its stories written", []log.Line{built, switched(2, "false")}, define, before, true},
		{"its stories written before", []log.Line{written}, define, before, true},
		{"its stories written before, now to be built", []log.Line{written}, ready, map[string]bool{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)
			sections := shopSection([]string{tt.label}, "dk-2", "dk-3")

			rs.Known().Fill(sections, scheduler.Tries{})

			require.Equal(t, tt.before, sections[0].StartedBefore, "expected the beads started before")
			require.Equal(t, tt.off, sections[0].SchedulerOff, "expected whether the scheduler is off")
		})
	}
}

// handed is what the round hands the backlog of the marked beads of /work/shop.
func handed(round *scheduler.Round, ids ...string) backlog.Section {
	sections := shopSection([]string{"ready:dispatch"}, ids...)
	tries := round.Tries()
	var known scheduler.Known
	round.Look(func(held scheduler.Held) { known = held.Runs.Known() })
	known.Fill(sections, tries)
	return sections[0]
}

func TestRound_keeps_why_each_start_was_refused_over_rounds_that_do_not_try_it(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round := m.startingRound([]string{"dk-5", "dk-6"}, nil,
		map[string]error{"tab-dk-5": errors.New("no room"), "tab-dk-6": errors.New("no space")})
	round.Run(t.Context(), minute(10))
	round.UnsetSlots = 0

	round.Run(t.Context(), minute(11))

	require.Equal(t, map[string]string{"dk-5": "rex wrote no room", "dk-6": "rex wrote no space"},
		handed(round, "dk-5", "dk-6").Refused, "expected both refusals kept")
}

func TestRound_drops_the_refusal_of_a_bead_once_its_run_is_written_down(t *testing.T) {
	refused := errors.New("no room")
	for _, tt := range []struct {
		name string
		then func(round *scheduler.Round, failures map[string]error)
	}{
		{"by a later try that starts it", func(_ *scheduler.Round, failures map[string]error) { delete(failures, "tab-dk-5") }},
		{"by a look that finds the tab of the refused try open", func(round *scheduler.Round, _ map[string]error) { opensAndFails(round) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.switchOn()
			failures := map[string]error{"tab-dk-5": refused}
			round := m.startingRound([]string{"dk-5"}, nil, failures)
			round.Run(t.Context(), minute(10))
			tt.then(round, failures)

			round.Run(t.Context(), minute(11))

			require.Empty(t, handed(round, "dk-5").Refused, "expected no refusal")
		})
	}
}

func TestRound_a_bead_that_loads_is_going_unless_its_last_load_failed(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5")
	round.Run(t.Context(), second(0))
	first := handed(round, "dk-5")
	loads.end("tab-dk-5", errors.New("broken"))
	round.Run(t.Context(), second(1))
	failed := handed(round, "dk-5")
	round.Run(t.Context(), second(31))

	again := handed(round, "dk-5")

	none, going := map[string]bool{}, map[string]bool{"dk-5": true}
	why := map[string]string{"dk-5": "rex wrote broken"}
	require.Equal(t, going, first.Going, "expected it going on its first load")
	require.Equal(t, none, failed.Going, "expected it not going once the load failed")
	require.Equal(t, why, failed.Refused, "expected the failed load kept")
	require.Equal(t, none, again.Going, "expected it not going while it is loaded again")
	require.Equal(t, why, again.Refused, "expected the refusal kept while it is loaded again")
}

func TestRound_keeps_no_refusal_past_a_switch_off(t *testing.T) {
	m := newMadeUp(t)
	m.switchOn()
	round, loads := m.loadingRound("dk-5", "dk-6")
	round.Run(t.Context(), second(0))
	loads.end("tab-dk-5", errors.New("broken"))
	round.Run(t.Context(), second(1))
	require.NoError(t, m.set.Apply(switched(m.set.Seq()+1, "false")), "setup: switch the scheduler off")
	round.Look(func(scheduler.Held) { round.ForgetHoldup() })
	forgotten := handed(round, "dk-5", "dk-6")
	loads.end("tab-dk-6", errors.New("broken too"))

	round.Run(t.Context(), second(2))

	require.Empty(t, forgotten.Refused, "expected the refusal forgotten at the switch off")
	require.Empty(t, handed(round, "dk-5", "dk-6").Refused, "expected none kept of a load found failed while off")
}

func TestRound_Known_marks_the_run_flagged_as_idle_after_its_nudge(t *testing.T) {
	m := newMadeUp(t)
	m.flaggedBeside()
	round := m.recordingRound()
	round.Run(t.Context(), minute(30))
	sections := shopSection(nil, "dk-2", "dk-8")

	var known scheduler.Known
	round.Look(func(held scheduler.Held) { known = round.Known(held) })
	known.Fill(sections, scheduler.Tries{})

	want := map[string]backlog.Run{"dk-2": {Sessions: []string{"s1"}}, "dk-8": {Flagged: true, Sessions: []string{"s1"}}}
	require.Equal(t, want, sections[0].Runs, "expected the run of dk-8 flagged")
}
