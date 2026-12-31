package backlog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog"
)

// marked is al-1, a marked task with no parent, that the beads named block.
func marked(blockers ...string) backlog.Listed {
	return labelled(task("al-1", blockers...), "ready:dispatch")
}

func nothing(*backlog.Section)         {}
func startedBefore(s *backlog.Section) { s.StartedBefore = map[string]bool{"al-1": true} }
func refused(s *backlog.Section)       { s.Refused = map[string]string{"al-1": "no space left"} }
func off(s *backlog.Section)           { s.SchedulerOff = true }
func readyFailed(s *backlog.Section)   { s.ReadyError = "bd could not tell which beads are ready" }

func both(first, second func(*backlog.Section)) func(*backlog.Section) {
	return func(s *backlog.Section) {
		first(s)
		second(s)
	}
}

func TestHolding_says_what_the_scheduler_does_with_a_marked_bead(t *testing.T) {
	const running = "running: in progress"
	going := func(s *backlog.Section) { s.Going = map[string]bool{"al-1": true} }
	worked := func(s *backlog.Section) { s.Units = map[string]backlog.Unit{"al-1": {}} }
	noStarts := func(s *backlog.Section) { s.StartAs = "" }
	unlisted := func(s *backlog.Section) { s.StartsUnlisted = true }
	unready := func(s *backlog.Section) {
		for i := range s.Beads {
			s.Beads[i].Ready = s.Beads[i].ID != "al-1"
		}
	}
	for _, tc := range []struct {
		name  string
		bead  backlog.Listed
		knows func(*backlog.Section)
		want  string
	}{
		{name: "a run of it is going", bead: marked(), knows: going, want: running},
		{name: "a run of it is going, though it is in a loop", bead: marked("al-2"), knows: going, want: running},
		{name: "a unit that has not landed works on it", bead: marked(), knows: worked, want: running},
		{name: "a unit that has not landed works on it, though it is in a loop", bead: marked("al-2"), knows: worked, want: running},
		{name: "in a project docket cannot start sessions in", bead: marked(),
			knows: noStarts, want: "stuck: sessions cannot be started in its project"},
		{name: "in a project docket cannot tell it can start sessions in", bead: marked(),
			knows: both(noStarts, unlisted), want: ""},
		{name: "started before, in a project docket cannot start sessions in", bead: marked(),
			knows: both(startedBefore, noStarts), want: "stuck: sessions cannot be started in its project"},
		{name: "started before and not in bd ready", bead: marked(), knows: both(startedBefore, unready),
			want: "stuck: was started before"},
		{name: "refused and not in bd ready", bead: marked(), knows: both(refused, unready),
			want: "waiting: bd does not call it ready"},
		{name: "started before", bead: marked(), knows: startedBefore, want: "stuck: was started before"},
		{name: "refused", bead: marked(), knows: refused, want: "stuck: could not be started: no space left"},
		{name: "started before and refused", bead: marked(), knows: both(startedBefore, refused), want: "stuck: was started before"},
		{name: "refused, with the scheduler off", bead: marked(), knows: both(refused, off),
			want: "stuck: could not be started: no space left"},
		{name: "the scheduler off", bead: marked(), knows: off, want: "waiting: the scheduler is off"},
		{name: "with nothing against it", bead: marked(), knows: nothing, want: "waiting: for a slot"},
		{name: "bd ready failed", bead: marked(), knows: readyFailed, want: ""},
		{name: "bd ready failed, with the scheduler off", bead: marked(), knows: both(readyFailed, off),
			want: "waiting: the scheduler is off"},
		{name: "a marked feedback bead, which the scheduler never sees", bead: labelled(marked(), "feedback"), knows: nothing,
			want: "stuck: docket never starts it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sections := shop(task("al-0"), tc.bead, task("al-2", "al-1"))
			tc.knows(&sections[0])

			got := backlog.Holding(sections, false)

			require.Equal(t, tc.want, lines(got)["al-1"], "expected the line of al-1")
		})
	}
}

func TestHolding_the_stories_of_a_marked_epic_started_before_wait_for_it(t *testing.T) {
	sections := shop(markedEpic("open"), story("al-e.1"), story("al-e.2"))
	sections[0].StartedBefore = map[string]bool{"al-e": true}

	got := backlog.Holding(sections, false)

	want := entry("al-e", under("al-e.1", "al-e"), under("al-e.2", "al-e"))
	want.Standing = backlog.Standing{State: "stuck", Reason: "was started before"}
	require.Equal(t, []backlog.Entry{want}, got, "expected the stories behind their epic")
}
