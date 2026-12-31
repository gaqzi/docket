// What the lines put in scheduler.json, and when its runs and their sessions
// leave.

package things_test

import (
	"encoding/json/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
)

type schedulerFile struct {
	Format int            `json:"format"`
	Seq    int            `json:"seq"`
	State  schedulerState `json:"state"`
}

type schedulerState struct {
	On      bool           `json:"On"`
	Started []string       `json:"Started"`
	Runs    []scheduledRun `json:"Runs"`
	// Slots is nil while the owner has set no number.
	Slots *int `json:"Slots"`
}

type scheduledRun struct {
	Epic          string    `json:"Epic"`
	Title         string    `json:"Title"`
	Project       string    `json:"Project"`
	StartedAt     time.Time `json:"StartedAt"`
	Tabs          []runTab  `json:"Tabs"`
	Sessions      []string  `json:"Sessions"`
	Status        runStatus `json:"Status"`
	Finished      bool      `json:"Finished"`
	CardSinceDone bool      `json:"CardSinceDone"`
	Pasted        string    `json:"Pasted"`
	Block         string    `json:"Block"`
	Nudged        time.Time `json:"Nudged"`
	Resumed       time.Time `json:"Resumed"`
	Ended         time.Time `json:"Ended"`
	Why           string    `json:"Why"`
}

type runTab struct {
	TabLabel string `json:"Token"`
	Window   string `json:"Window"`
}

type runStatus struct {
	Standing string `json:"Standing"`
	State    string `json:"State"`
	Why      string `json:"Why"`
}

// runStarted is the start of a run of the bead in /work/shop, with no session in
// the line when session is "".
func runStarted(seq int, bead, tabLabel, session string) log.Line {
	data := `{"epic":"` + bead + `","title":"Phone app","project":"/work/shop","token":"` + tabLabel + `","window":"window:w1"`
	if session != "" {
		data += `,"session":"` + session + `"`
	}
	l := line(seq, "scheduler", logline.ActionSchedulerStarted, data+`}`)
	l.At = minute(seq)
	return l
}

func switched(seq int, on string) log.Line {
	return line(seq, "p1", logline.ActionSchedulerSwitched, `{"on":`+on+`}`)
}

func slotsSet(seq int, n string) log.Line {
	return line(seq, "p1", "scheduler.slots", `{"slots":`+n+`}`)
}

func runEnded(seq int, bead, why string) log.Line {
	l := line(seq, "scheduler", "scheduler.ended", `{"epic":"`+bead+`","why":"`+why+`"}`)
	l.At = minute(seq)
	return l
}

func runLeft(seq int, bead string) log.Line {
	return line(seq, "scheduler", "scheduler.left", `{"epic":"`+bead+`"}`)
}

// aRun is what the file holds of the run that runStarted starts.
func aRun(seq int, bead, tabLabel string, sessions ...string) scheduledRun {
	return scheduledRun{Epic: bead, Title: "Phone app", Project: "/work/shop", StartedAt: minute(seq),
		Tabs: []runTab{{tabLabel, "window:w1"}}, Sessions: sessions}
}

func inFile(seq int, on bool, started []string, runs ...scheduledRun) schedulerFile {
	return schedulerFile{Format: 4, Seq: seq, State: schedulerState{On: on, Started: started, Runs: runs}}
}

func TestState_the_scheduler_file_holds_what_the_lines_say(t *testing.T) {
	t.Parallel()
	dk2 := []string{"dk-2"}
	successor := aRun(1, "dk-2", "dk-30", "s9", "s15")
	successor.Tabs = append(successor.Tabs, runTab{"dk-31", "window:w1"})
	blockedRun := aRun(1, "dk-2", "dk-30", "s9")
	blockedRun.Status = runStatus{"blocked", "waiting on human", "which port?"}
	doneThenWorking := aRun(1, "dk-2", "dk-30", "s9")
	doneThenWorking.Status, doneThenWorking.Finished = runStatus{Standing: "working"}, true
	landedRun := aRun(1, "dk-2", "dk-30", "s9")
	landedRun.Status, landedRun.Finished = runStatus{Standing: "landed"}, true
	started := runStarted(1, "dk-2", "dk-30", "s9")
	ended := aRun(1, "dk-2", "dk-30", "s9")
	ended.Ended, ended.Why = minute(2), "failed: suite fails on main"
	held := aRun(1, "dk-2", "dk-30", "s9")
	held.Pasted, held.Block = "continue", "block:b1"
	nudgedRun := aRun(1, "dk-2", "dk-30", "s9")
	nudgedRun.Nudged = minute(3)
	replaced := aRun(1, "dk-2", "dk-30", "s9")
	replaced.Tabs = append(replaced.Tabs, runTab{"dk-31", "window:w1"})
	cardSince := aRun(1, "dk-2", "dk-30", "s9")
	cardSince.Status, cardSince.Finished, cardSince.CardSinceDone = runStatus{Standing: "done"}, true, true
	noCardSince := aRun(1, "dk-2", "dk-30", "s9")
	noCardSince.Status, noCardSince.Finished = runStatus{Standing: "done"}, true
	noSlots := inFile(3, false, dk2, aRun(1, "dk-2", "dk-30", "s9"))
	noSlots.State.Slots = new(0)
	tests := []struct {
		name  string
		lines []log.Line
		want  schedulerFile
	}{
		{"the last number of slots set, also when it is 0", []log.Line{started, slotsSet(2, "3"), slotsSet(3, "0")}, noSlots},
		{"a run as its start says, and the switch", []log.Line{started, switched(2, "true")},
			inFile(2, true, dk2, aRun(1, "dk-2", "dk-30", "s9"))},
		{"switched off again", []log.Line{started, switched(2, "true"), switched(3, "false")},
			inFile(3, false, dk2, aRun(1, "dk-2", "dk-30", "s9"))},
		{"a session reporting in from the run's tab, and one from another", []log.Line{opened(1, "scheduler", "dk-30"), runStarted(2, "dk-2", "dk-30", ""), linked(3, "s2", "dk-30"), opened(4, "p1", "dk-99"), linked(5, "s3", "dk-99")},
			inFile(3, false, dk2, aRun(2, "dk-2", "dk-30", "s2"))},
		{"a successor of the run's session, and another tab", []log.Line{started, opened(2, "s9", "dk-31"), linked(3, "s15", "dk-31"), opened(4, "p1", "dk-99")},
			inFile(3, false, dk2, successor)},
		{"the last status of its project and unit", []log.Line{started,
			line(2, "docket", logline.ActionStatus, `{"unit":"dk-2","project":"/work/shop","standing":"blocked","state":"waiting on human","why":"which port?"}`),
			line(3, "docket", logline.ActionStatus, `{"unit":"dk-2","project":"/work/blog","standing":"landed"}`),
			status(4, "dk-9", "landed")},
			inFile(2, false, dk2, blockedRun)},
		{"finished once done, whatever follows", []log.Line{started, status(2, "dk-2", "done"), status(3, "dk-2", "working")},
			inFile(3, false, dk2, doneThenWorking)},
		{"finished once landed", []log.Line{started, status(2, "dk-2", "landed")},
			inFile(2, false, dk2, landedRun)},
		{"ended, when and why", []log.Line{started, runEnded(2, "dk-2", "failed: suite fails on main")},
			inFile(2, false, dk2, ended)},
		{"a run that left, its bead kept", []log.Line{started, runStarted(2, "dk-8", "dk-31", "s1"), runLeft(3, "dk-2")},
			inFile(3, false, []string{"dk-2", "dk-8"}, aRun(2, "dk-8", "dk-31", "s1"))},
		{"a new log file", []log.Line{started, line(2, "", log.ActionOpened, `{}`)},
			inFile(2, false, dk2, aRun(1, "dk-2", "dk-30", "s9"))},
		{"a paste with its Enter held back", []log.Line{started, pasted(2, "dk-2")},
			inFile(2, false, dk2, held)},
		{"nudged, when, and the paste taken out", []log.Line{started, pasted(2, "dk-2"), nudged(3, "dk-2", "dk-30")},
			inFile(3, false, dk2, nudgedRun)},
		{"a successor's start takes the paste out", []log.Line{started, pasted(2, "dk-2"), opened(3, "s9", "dk-31")},
			inFile(3, false, dk2, replaced)},
		{"a card its session posted since its unit was done", []log.Line{started, status(2, "dk-2", "done"), asked(3, "s9", "c1")},
			inFile(3, false, dk2, cardSince)},
		{"no card since: one before done, and another session's after", []log.Line{started, asked(2, "s9", "c1"), status(3, "dk-2", "done"), asked(4, "s1", "c2")},
			inFile(3, false, dk2, noCardSince)},
		{"the card forgotten by the next line that says done", []log.Line{started, status(2, "dk-2", "done"), asked(3, "s9", "c1"), status(4, "dk-2", "working"), status(5, "dk-2", "done")},
			inFile(5, false, dk2, noCardSince)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			var got schedulerFile
			require.NoError(t, json.Unmarshal(texts(t, s)["scheduler"], &got, logjson.Reading), "expected a scheduler.json")

			require.Equal(t, tt.want, got, "expected scheduler.json as the lines say")
		})
	}
}

func TestState_Leaving_keeps_the_session_of_a_run_under_way_and_takes_an_old_run_out(t *testing.T) {
	t.Parallel()
	began := time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC)
	week := began.Add(7 * 24 * time.Hour)
	later := week.Add(time.Second)
	start := runStarted(1, "al-e", "dk-30", "s6")
	start.At = began
	// onPage is s6 on the board with no card open.
	onPage := []log.Line{start, asked(2, "s6", "c1"), withdrawn(3, "s6", `["c1"]`)}
	with := func(lines []log.Line, more ...log.Line) []log.Line {
		return append(append([]log.Line{}, lines...), more...)
	}
	found := [][2]string{{"/work/shop", "al-e"}}
	const sessionLeft, runGone = "session.left s6", `scheduler.left scheduler {"epic":"al-e"}`
	tests := []struct {
		name  string
		lines []log.Line
		runs  []string
		now   time.Time
		want  []string
	}{
		{"a gone session of a run under way", onPage, nil, later, []string{}},
		{"ended and never on the board, of a run under way", []log.Line{start, ended(2, "s6")}, nil, later, []string{}},
		{"of a run ready to land", with(onPage, status(4, "al-e", "done")), nil, later, []string{}},
		{"of a run that landed, within seven days", with(onPage, status(4, "al-e", "landed")), nil, week, []string{sessionLeft}},
		{"of a run that ended, within seven days", with(onPage, runEnded(4, "al-e", "tab gone")), nil, week, []string{sessionLeft}},
		{"a landed run past seven days, its session leaving now", with(onPage, status(4, "al-e", "landed")), nil, later, []string{sessionLeft, runGone}},
		{"an ended run past seven days", with(onPage, runEnded(4, "al-e", "tab gone")), nil, later, []string{sessionLeft, runGone}},
		{"an old landed run whose session is on the page", with(onPage, status(4, "al-e", "landed")), []string{"s6"}, later, []string{}},
		{"an old landed run whose running session the owner removed", with(onPage, status(4, "al-e", "landed"), removed(5, "s6")), []string{"s6"}, later, []string{runGone}},
		{"an old landed run whose successor is on the page", []log.Line{start, opened(2, "s6", "dk-31"), linked(3, "s7", "dk-31"), asked(4, "s7", "c1"), withdrawn(5, "s7", `["c1"]`), status(6, "al-e", "landed")},
			[]string{"s7"}, later, []string{}},
		{"an old landed run with no session on the page", []log.Line{start, status(2, "al-e", "landed")}, nil, later, []string{runGone}},
		{"an old run under way with no session on the page", []log.Line{start}, nil, later, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			got := leavingOf(t, s, outside{runs: tt.runs, found: found, now: tt.now})

			require.Equal(t, tt.want, got, "expected these lines at the start of the new file")
		})
	}
}

// storiesStarted is runStarted for the run that writes the stories of the bead.
func storiesStarted(seq int, bead, tabLabel, session string) log.Line {
	l := line(seq, "scheduler", logline.ActionSchedulerStarted, `{"epic":"`+bead+`","title":"Phone app","project":"/work/shop","token":"`+
		tabLabel+`","window":"window:w1","session":"`+session+`","for":"stories"}`)
	l.At = minute(seq)
	return l
}
