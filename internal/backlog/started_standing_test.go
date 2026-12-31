package backlog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
)

// started is al-1, a marked task of the status that al-2 waits for, in the shop
// that knows of the run and, unless nil, of a unit of it that has not landed.
func started(beadStatus string, run backlog.Run, unit *backlog.Unit) []backlog.Section {
	sections := shop(status(marked(), beadStatus), task("al-2", "al-1"))
	sections[0].Runs = map[string]backlog.Run{"al-1": run}
	if unit != nil {
		sections[0].Units = map[string]backlog.Unit{"al-1": *unit}
	}
	return sections
}

func TestHolding_says_whether_an_ended_run_leaves_its_bead_unfinished(t *testing.T) {
	const (
		ended   = "stuck: its run ended unfinished"
		running = "running: in progress"
	)
	run := backlog.Run{Ended: true, Sessions: []string{"s1", "s2"}}
	for _, tc := range []struct {
		name   string
		status string
		run    backlog.Run
		unit   *backlog.Unit
		want   string
	}{
		{name: "no unit", status: "in_progress", run: run, want: ended},
		{name: "a unit of another session that runs", status: "in_progress", run: run,
			unit: &backlog.Unit{Session: "s3", Running: true}, want: running},
		{name: "a unit of another session that has stopped", status: "in_progress", run: run,
			unit: &backlog.Unit{Session: "s3"}, want: ended},
		{name: "its own unit, in a running session", status: "in_progress", run: run,
			unit: &backlog.Unit{Session: "s2", Running: true}, want: running},
		{name: "its own unit, failed", status: "in_progress", run: run,
			unit: &backlog.Unit{Session: "s2", Running: true, Failed: true}, want: ended},
		{name: "its own unit, in a session that has stopped", status: "in_progress", run: run,
			unit: &backlog.Unit{Session: "s2"}, want: ended},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := started(tc.status, tc.run, tc.unit)

			got := backlog.Holding(sections, false)

			require.Equal(t, tc.want, lines(got)["al-1"], "expected the line of al-1")
		})
	}
}

func TestHolding_ignores_an_ended_run_that_wrote_stories_once_the_bead_is_marked_to_be_built(t *testing.T) {
	const ended = "stuck: its run ended unfinished"
	run := backlog.Run{Ended: true, ForStories: true, Sessions: []string{"s1"}}
	// The run writes stories, so the unit its session works on is not its own.
	unit := &backlog.Unit{Session: "s1", Running: true}
	for _, tc := range []struct {
		name   string
		labels []string
		status string
		unit   *backlog.Unit
		// knows is what else the scheduler hands of the bead.
		knows func(*backlog.Section)
		want  string
	}{
		{name: "still marked for its stories", labels: []string{"ready:define"}, status: "in_progress", unit: unit,
			knows: startedBefore, want: ended},
		{name: "marked to be built", labels: []string{"ready:dispatch"}, status: "open", knows: nothing, want: "waiting: for a slot"},
		// The scheduler takes it for its stories only, and so does not build it.
		{name: "marked both ways", labels: []string{"ready:define", "ready:dispatch"}, status: "open",
			knows: startedBefore, want: ended},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := started(tc.status, run, tc.unit)
			bead := sections[0].Listed["al-1"]
			bead.Labels = tc.labels
			sections[0].Listed["al-1"] = bead
			tc.knows(&sections[0])

			got := backlog.Holding(sections, false)

			require.Equal(t, tc.want, lines(got)["al-1"], "expected the line of al-1")
		})
	}
}

func TestHolding_says_that_an_ended_run_of_a_bead_that_awaits_use_awaits_use(t *testing.T) {
	sections := started("open", backlog.Run{Ended: true}, nil)
	bead := sections[0].Listed["al-1"]
	sections[0].Listed["al-1"] = labelled(bead, "awaiting-use")

	got := backlog.Holding(sections, false)

	require.Equal(t, "stuck: awaits your use", lines(got)["al-1"], "expected the line of al-1")
}

// Until the first scan after a restart docket knows of no unit, so it cannot
// tell that nobody works on a bead.
func TestHolding_says_nothing_of_a_bead_it_would_call_left_while_the_units_are_unread(t *testing.T) {
	for _, tc := range []struct {
		name  string
		knows func(*backlog.Section)
		want  string
	}{
		{name: "its run ended", knows: func(s *backlog.Section) { s.Runs = map[string]backlog.Run{"al-1": {Ended: true}} }},
		{name: "started before", knows: startedBefore},
		{name: "refused", knows: refused, want: "stuck: could not be started: no space left"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := shop(marked(), task("al-2", "al-1"))
			sections[0].UnitsUnread = true
			tc.knows(&sections[0])

			got := backlog.Holding(sections, false)

			require.Equal(t, tc.want, lines(got)["al-1"], "expected the line of al-1")
		})
	}
}

func TestHolding_leaves_out_a_bead_none_waits_for_whose_run_ended_while_the_units_are_unread(t *testing.T) {
	sections := shop(marked())
	sections[0].UnitsUnread = true
	sections[0].Runs = map[string]backlog.Run{"al-1": {Ended: true}}

	got := backlog.Holding(sections, false)

	require.NotContains(t, lines(got), "al-1", "expected al-1 not in the list")
}

// A run of sessions s1 and then s2, as after a hand-off.
func TestHolding_says_whether_a_going_run_waits_for_the_owners_answer(t *testing.T) {
	const (
		waits   = "stuck: waits for your answer"
		running = "running: in progress"
		idle    = "stuck: its run is idle"
	)
	run := backlog.Run{Sessions: []string{"s1", "s2"}}
	asks := backlog.Said{Idle: true, OpenThread: true}
	for _, tc := range []struct {
		name string
		run  backlog.Run
		said map[string]backlog.Said
		unit *backlog.Unit
		want string
	}{
		{name: "its last session is waiting in its tab", run: run, said: map[string]backlog.Said{"s2": {Waiting: true}}, want: waits},
		{name: "its last session is idle with a thread", run: run, said: map[string]backlog.Said{"s2": asks}, want: waits},
		{name: "its last session is idle with no thread", run: run, said: map[string]backlog.Said{"s2": {Idle: true}}, want: running},
		{name: "its last session works with a thread", run: run, said: map[string]backlog.Said{"s2": {OpenThread: true}}, want: running},
		{name: "an earlier session of it asked", run: run, said: map[string]backlog.Said{"s1": asks}, want: running},
		{name: "no session of it has reported in", want: running},
		{name: "its unit is blocked on the owner", run: run, unit: &backlog.Unit{AwaitsOwner: true}, want: waits},
		{name: "a run that writes stories has no unit of its own", run: backlog.Run{ForStories: true},
			unit: &backlog.Unit{AwaitsOwner: true}, want: running},
		{name: "its run is flagged as idle after its nudge", run: backlog.Run{Flagged: true}, want: idle},
		{name: "a flagged run whose unit is blocked on the owner", run: backlog.Run{Flagged: true},
			unit: &backlog.Unit{AwaitsOwner: true}, want: waits},
		{name: "an ended run that another session took over", run: backlog.Run{Ended: true, Sessions: []string{"s1"}},
			said: map[string]backlog.Said{"s1": asks}, unit: &backlog.Unit{Session: "s3", Running: true, AwaitsOwner: true},
			want: running},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := started("in_progress", tc.run, tc.unit)
			sections[0].Said = tc.said

			got := backlog.Holding(sections, false)

			require.Equal(t, tc.want, lines(got)["al-1"], "expected the line of al-1")
		})
	}
}
