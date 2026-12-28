// Which runs are idle-stuck, when each is nudged and flagged, and what the
// board says of every run.

package board_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"
)

const (
	idleState = `{"status":"idle","project":"/work/shop"}`
	busyState = `{"status":"busy","project":"/work/shop"}`
)

func pasted(seq int, bead string) log.Line {
	return line(seq, "scheduler", logline.ActionSchedulerPasted, `{"epic":"`+bead+`","block":"block:b1","text":"continue"}`)
}

func nudged(seq int, bead, token string) log.Line {
	l := line(seq, "scheduler", logline.ActionSchedulerNudged, `{"epic":"`+bead+`","token":"`+token+`"}`)
	l.At = minute(seq)
	return l
}

// linkedRun is the run of dk-2 with s9 reported in from its tab, then the lines,
// which are numbered from 4 and each dated at the minute of its seq.
func linkedRun(more ...log.Line) []log.Line {
	lines := []log.Line{opened(0, "scheduler", "dk-30"), runStarted(0, "dk-2", "dk-30", ""), linked(0, "s9", "dk-30")}
	return timed(numbered(append(lines, more...)...)...)
}

func idles(session string) log.Line { return said(0, session, idleState) }

func unitStatus(standing, state string) log.Line {
	return line(0, "docket", logline.ActionStatus, `{"unit":"dk-2","project":"/work/shop","standing":"`+standing+`","state":"`+state+`"}`)
}

// idleRuns is IdleRuns where the live scan says live of the unit of dk-2, with
// its times in UTC and nil when there is none.
func idleRuns(t *testing.T, s *board.State, live board.LiveUnit) []board.IdleRun {
	t.Helper()
	runs := s.IdleRuns(func(project, epic string) board.LiveUnit {
		if project != "/work/shop" || epic != "dk-2" {
			t.Errorf("expected the unit of dk-2 in /work/shop looked up, got %s in %s", epic, project)
		}
		return live
	})
	var got []board.IdleRun
	for _, r := range runs {
		r.Since = r.Since.UTC()
		if !r.Nudged.IsZero() {
			r.Nudged = r.Nudged.UTC()
		}
		got = append(got, r)
	}
	return got
}

// stuck is the run of dk-2 in its first tab, idle since the minute.
func stuck(since int) board.IdleRun {
	return board.IdleRun{Epic: "dk-2", Session: "s9", Token: "dk-30", Window: "window:w1", Since: minute(since)}
}

func TestState_IdleRuns_lists_an_idle_run_only_with_no_dispatcher_working_and_nothing_on_the_docket(t *testing.T) {
	t.Parallel()
	const (
		none    = ""
		human   = "human"
		aTime   = "2026-12-25T15:00:00Z"
		another = "dk-9"
	)
	stuckSince := func(since int) []board.IdleRun { return []board.IdleRun{stuck(since)} }
	noUnit := board.LiveUnit{}
	unit := func(waitingOn string) board.LiveUnit { return board.LiveUnit{Found: true, WaitingOn: waitingOn} }
	card := asked(0, "s9", "c1")
	withdrawnCard := withdrawn(0, "s9", `["c1"]`)
	send := []log.Line{card, answered(0, "c1", "8080"), sentWith(0, "s9", "b1", "c1", "8080", "a")}
	after := func(first []log.Line, more ...log.Line) []log.Line {
		return linkedRun(append(append([]log.Line{}, first...), more...)...)
	}
	tests := []struct {
		name  string
		lines []log.Line
		live  board.LiveUnit
		want  []board.IdleRun
	}{
		{"no unit", linkedRun(idles("s9")), noUnit, stuckSince(4)},
		{"only a record from before the run", linkedRun(idles("s9")), unit(none), nil},
		{"a working unit", linkedRun(unitStatus("working", ""), idles("s9")), unit(none), nil},
		{"a unit blocked waiting on human", linkedRun(unitStatus("blocked", "waiting on human"), idles("s9")), unit(human), stuckSince(5)},
		{"a unit blocked on a time", linkedRun(unitStatus("blocked", ""), idles("s9")), unit(aTime), nil},
		{"a unit waiting on other work", linkedRun(unitStatus("blocked", ""), idles("s9")), unit(another), nil},
		{"a failed unit", linkedRun(unitStatus("blocked", "failed"), idles("s9")), unit(human), nil},
		{"a done unit", linkedRun(unitStatus("done", ""), idles("s9")), unit(none), stuckSince(5)},
		{"a landed unit", linkedRun(unitStatus("landed", ""), idles("s9")), unit(none), nil},
		{"a done unit, a card posted since", linkedRun(unitStatus("done", ""), card, withdrawnCard, idles("s9")), unit(none), nil},
		{"a done unit, its only card posted before", linkedRun(card, withdrawnCard, unitStatus("done", ""), idles("s9")), unit(none), stuckSince(7)},
		{"an ended run", linkedRun(runEnded(0, "dk-2", "tab gone"), idles("s9")), noUnit, nil},
		{"an idle state after the session ended, its unit done", linkedRun(unitStatus("done", ""), ended(0, "s9"), idles("s9")), unit(none), nil},
		{"an idle state after the session ended", linkedRun(ended(0, "s9"), idles("s9")), noUnit, nil},
		{"an idle state after the session was removed", linkedRun(idles("s9"), removed(0, "s9"), idles("s9")), noUnit, nil},
		{"an open card", linkedRun(card, idles("s9")), noUnit, nil},
		{"landing", linkedRun(requested(0, "s9"), typed(0, "s9"), idles("s9")), noUnit, nil},
		{"docket turned off", linkedRun(idles("s9"), turnedOff(0, "s9")), noUnit, nil},
		{"docket off and on again", linkedRun(idles("s9"), turnedOff(0, "s9"), idles("s9")), noUnit, stuckSince(6)},
		{"busy", linkedRun(idles("s9"), said(0, "s9", busyState)), noUnit, nil},
		{"a second idle state", linkedRun(idles("s9"), idles("s9")), noUnit, stuckSince(4)},
		{"an answer not picked up", after(send, idles("s9")), noUnit, nil},
		{"an answer picked up, nothing said since", after(send, idles("s9"), claimed(0, "s9", "b1")), noUnit, nil},
		{"an answer picked up, idle said since", after(send, idles("s9"), claimed(0, "s9", "b1"), idles("s9")), noUnit, stuckSince(7)},
		{"a message not picked up", linkedRun(idles("s9"), messaged(0, "s9", "b1", "go on")), noUnit, nil},
		{"a message picked up, nothing said since", linkedRun(idles("s9"), messaged(0, "s9", "b1", "go on"), claimedMessage(0, "s9", "b1")), noUnit, nil},
		{"the successor of its session", linkedRun(opened(0, "s9", "dk-31"), linked(0, "s15", "dk-31"), idles("s15")), noUnit,
			[]board.IdleRun{{Epic: "dk-2", Session: "s15", Token: "dk-31", Window: "window:w1", Since: minute(6)}}},
		{"the replaced session idle, its successor yet to say anything", linkedRun(opened(0, "s9", "dk-31"), linked(0, "s15", "dk-31"), idles("s9")), noUnit, nil},
		{"a paste with its Enter held back", linkedRun(idles("s9"), pasted(0, "dk-2")), noUnit,
			[]board.IdleRun{{Epic: "dk-2", Session: "s9", Token: "dk-30", Window: "window:w1", Since: minute(4), Block: "block:b1"}}},
		{"nudged", linkedRun(idles("s9"), line(0, "scheduler", logline.ActionSchedulerNudged, `{"epic":"dk-2","token":"dk-30"}`)), noUnit,
			[]board.IdleRun{{Epic: "dk-2", Session: "s9", Token: "dk-30", Window: "window:w1", Since: minute(4), Nudged: minute(5)}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			got := idleRuns(t, s, tt.live)

			require.Equal(t, tt.want, got, "expected these runs idle-stuck")
		})
	}
}

func TestIdleRun_NudgeDue_waits_20_minutes_from_the_idle_state_and_nudges_once(t *testing.T) {
	t.Parallel()
	since := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		nudged time.Time
		now    time.Time
		want   bool
	}{
		{"idle for 19 min 59 s", time.Time{}, time.Date(2020, 1, 1, 10, 19, 59, 0, time.UTC), false},
		{"idle for 20 min", time.Time{}, time.Date(2020, 1, 1, 10, 20, 0, 0, time.UTC), true},
		{"nudged before", since, time.Date(2020, 1, 1, 11, 0, 0, 0, time.UTC), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := board.IdleRun{Since: since, Nudged: tt.nudged}

			got := run.NudgeDue(tt.now)

			require.Equal(t, tt.want, got, "expected NudgeDue at %v", tt.now)
		})
	}
}

// flagAt is when FlagDue says the flag stands from, zero when it is not due.
func flagAt(run board.IdleRun, now time.Time) time.Time {
	at, due := run.FlagDue(now)
	if !due {
		return time.Time{}
	}
	return at
}

func TestIdleRun_FlagDue_waits_20_minutes_from_the_later_of_the_nudge_and_the_idle_state(t *testing.T) {
	t.Parallel()
	ten := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	past := time.Date(2020, 1, 1, 10, 5, 0, 0, time.UTC)
	tests := []struct {
		name          string
		since, nudged time.Time
		now, want     time.Time
	}{
		{"never nudged", ten, time.Time{}, time.Date(2020, 1, 1, 11, 0, 0, 0, time.UTC), time.Time{}},
		{"19 min 59 s after the nudge", ten.Add(-time.Hour), ten, time.Date(2020, 1, 1, 10, 19, 59, 0, time.UTC), time.Time{}},
		{"20 min after the nudge", ten.Add(-time.Hour), ten, time.Date(2020, 1, 1, 10, 20, 0, 0, time.UTC), ten},
		{"19 min 59 s after going idle again", past, ten, time.Date(2020, 1, 1, 10, 24, 59, 0, time.UTC), time.Time{}},
		{"20 min after going idle again", past, ten, time.Date(2020, 1, 1, 10, 25, 0, 0, time.UTC), past},
		{"a time to the second, in UTC", ten.Add(-time.Hour), ten.Add(700 * time.Millisecond).In(time.FixedZone("CET", 3600)), time.Date(2020, 1, 1, 10, 21, 0, 0, time.UTC), ten},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := board.IdleRun{Since: tt.since, Nudged: tt.nudged}

			got := flagAt(run, tt.now)

			require.Equal(t, tt.want, got, "expected this flag at %v", tt.now)
		})
	}
}

// runJSON is the run of dk-2, started at 10:01, as the board says it.
func runJSON(token, standing, more string) string {
	return `[{"epic":"dk-2","title":"Phone app","project":"/work/shop","token":"` + token + `","startedAt":"2026-12-25T10:01:00Z","standing":"` + standing + `"` + more + `}]`
}

func TestState_Runs_says_of_each_run_where_it_stands(t *testing.T) {
	t.Parallel()
	started := runStarted(1, "dk-2", "dk-30", "s9")
	inZone := started
	inZone.At = minute(1).Add(500 * time.Millisecond).In(time.FixedZone("CET", 3600))
	gone := runEnded(2, "dk-2", "tab gone")
	gone.At = minute(2).Add(500 * time.Millisecond)
	tests := []struct {
		name  string
		lines []log.Line
		want  string
	}{
		{"no run", nil, `[]`},
		{"no status yet, its times to the second in UTC", []log.Line{inZone}, runJSON("dk-30", "starting", "")},
		{"working", []log.Line{started, status(2, "dk-2", "working")}, runJSON("dk-30", "working", "")},
		{"blocked", []log.Line{started, status(2, "dk-2", "blocked")}, runJSON("dk-30", "blocked", "")},
		{"done", []log.Line{started, status(2, "dk-2", "done")}, runJSON("dk-30", "ready to land", "")},
		{"landed", []log.Line{started, status(2, "dk-2", "landed")}, runJSON("dk-30", "landed", "")},
		{"a standing of no kind known", []log.Line{started, status(2, "dk-2", "pondering")}, runJSON("dk-30", "working", "")},
		{"ended", []log.Line{started, gone}, runJSON("dk-30", "ended", `,"flag":{"kind":"ended","at":"2026-12-25T10:02:00Z","why":"tab gone"}`)},
		{"the token of its last tab", []log.Line{started, opened(2, "s9", "dk-31")}, runJSON("dk-31", "starting", "")},
		{"in the order they started", []log.Line{runStarted(1, "dk-8", "dk-31", "s1"), runStarted(2, "dk-2", "dk-30", "s9")},
			`[{"epic":"dk-8","title":"Phone app","project":"/work/shop","token":"dk-31","startedAt":"2026-12-25T10:01:00Z","standing":"starting"},` +
				`{"epic":"dk-2","title":"Phone app","project":"/work/shop","token":"dk-30","startedAt":"2026-12-25T10:02:00Z","standing":"starting"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			got, err := json.Marshal(s.Runs())

			require.NoError(t, err, "expected the runs to encode")
			require.JSONEq(t, tt.want, string(got), "expected these runs")
		})
	}
}

func TestState_Apply_refuses_a_paste_that_does_not_say_what_and_where(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, data string
	}{
		{"no epic", `{"block":"block:b1","text":"continue"}`},
		{"no block", `{"epic":"dk-2","text":"continue"}`},
		{"no text", `{"epic":"dk-2","block":"block:b1"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, runStarted(1, "dk-2", "dk-30", "s9"))

			err := s.Apply(line(2, "scheduler", logline.ActionSchedulerPasted, tt.data))

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected the line refused")
			require.Equal(t, log.Invalid, refusal.Kind, "expected it refused as invalid")
		})
	}
}
