// When a run is unfinished, and what is refused of the lines and the state file
// of the scheduler.

package scheduler_test

import (
	"encoding/json/jsontext"
	"maps"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

func line(seq int, session, action, data string) log.Line {
	return log.Line{Seq: seq, Session: session, Action: action, Data: jsontext.Value(data)}
}

// minute is the time n minutes after ten.
func minute(n int) time.Time { return time.Date(2026, time.December, 25, 10, n, 0, 0, time.UTC) }

// runStarted is the start of a run of the bead in /work/shop, under session.
func runStarted(seq int, bead, tabLabel, session string) log.Line {
	l := line(seq, "scheduler", logline.ActionSchedulerStarted,
		`{"epic":"`+bead+`","title":"Phone app","project":"/work/shop","token":"`+tabLabel+`","window":"window:w1","session":"`+session+`"}`)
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

// newSet returns a scheduler and a Set that tells it its lines, and no other.
func newSet() (*scheduler.Runs, *projection.Set) {
	noSession := func(string) string { return "" }
	notIdle := func(string) time.Time { return time.Time{} }
	rs := scheduler.New(noSession, notIdle)
	asLogged := func(l log.Line) (log.Line, error) { return l, nil }
	return rs, projection.New(asLogged, rs.Marks(), rs.Projection())
}

// apply returns what newSet does, once told the lines.
func apply(t *testing.T, lines ...log.Line) (*scheduler.Runs, *projection.Set) {
	t.Helper()
	rs, set := newSet()
	for _, l := range lines {
		require.NoError(t, set.Apply(l), "expected line %d to apply", l.Seq)
	}
	return rs, set
}

// texts is the text of each state file of the set as it is.
func texts(t *testing.T, set *projection.Set) map[string][]byte {
	t.Helper()
	got := map[string][]byte{}
	for _, file := range set.Files() {
		text, err := file.Text()
		require.NoError(t, err, "expected %s to encode", file.Name)
		got[file.Name] = text
	}
	return got
}

func TestState_HasUnfinishedRun_counts_no_ended_run(t *testing.T) {
	t.Parallel()
	started := runStarted(1, "dk-2", "dk-30", "s9")
	tests := []struct {
		name  string
		lines []log.Line
		want  bool
	}{
		{"its only run ended", []log.Line{started, runEnded(2, "dk-2", "tab gone")}, false},
		{"one ended and another under way", []log.Line{started, runStarted(2, "dk-8", "dk-31", "s1"), runEnded(3, "dk-2", "tab gone")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)

			got := rs.HasUnfinished()

			require.Equal(t, tt.want, got, "expected HasUnfinished to report only runs still under way")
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
			_, set := apply(t, runStarted(1, "dk-2", "dk-30", "s9"))

			err := set.Apply(line(2, "scheduler", logline.ActionSchedulerPasted, tt.data))

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected the line refused")
			require.Equal(t, log.Invalid, refusal.Kind, "expected it refused as invalid")
		})
	}
}

func TestState_Apply_refuses_a_run_for_something_docket_does_not_know(t *testing.T) {
	t.Parallel()
	_, set := apply(t)

	err := set.Apply(line(1, "scheduler", logline.ActionSchedulerStarted,
		`{"epic":"dk-2","title":"Phone app","project":"/work/shop","token":"dk-30","window":"window:w1","for":"checks"}`))

	var refusal *log.RefusalError
	require.ErrorAs(t, err, &refusal, "expected the line refused")
	require.Equal(t, log.Invalid, refusal.Kind, "expected it refused as invalid")
	require.ErrorContains(t, err, `"checks"`, "expected the value named")
}

func TestLoad_takes_a_scheduler_file_with_a_run_that_is_not_whole_as_damaged(t *testing.T) {
	t.Parallel()
	_, written := apply(t, switched(1, "true"))
	good := texts(t, written)
	const whole = `{"Epic":"al-e","Project":"/work/shop","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`
	tests := []struct {
		name, started, runs string
	}{
		{"tabs of null", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","Tabs":null}`},
		{"no tab, after a whole run", `["al-e","al-f"]`, whole + `,{"Epic":"al-f","Project":"/work/shop","Tabs":[]}`},
		{"no epic", `["al-e",""]`, `{"Epic":"","Project":"/work/shop","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`},
		{"no project", `["al-e"]`, `{"Epic":"al-e","Project":"","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`},
		{"a tab of nothing", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","Tabs":[{}]}`},
		{"a tab of null", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","Tabs":[null]}`},
		{"a tab with an empty tab label", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","Tabs":[{"Token":"","Window":"window:w1"}]}`},
		{"a tab with an empty window", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","Tabs":[{"Token":"dk-1","Window":""}]}`},
		{"a later tab that is not whole", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","Tabs":[{"Token":"dk-1","Window":"window:w1"},{"Token":"dk-2","Window":""}]}`},
		{"an epic that was never started", `["al-f"]`, whole},
		{"a build run of a bead started only for its stories", `[],"Stories":["al-e"]`, whole},
		{"a story run of a bead started only to be built", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","For":"stories","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`},
		{"a run for something docket does not know", `["al-e"]`, `{"Epic":"al-e","Project":"/work/shop","For":"checks","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`},
		{"a story run taken out, of a bead never started for its stories", `["al-e"]`, `],"TakenOut":[{"Epic":"al-e","Project":"/work/shop","For":"stories","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`},
		{"a run taken out that is not for stories", `["al-e"]`, `],"TakenOut":[` + whole},
		{"a run taken out for something docket does not know", `["al-e"]`, `],"TakenOut":[{"Epic":"al-e","Project":"/work/shop","For":"checks","Tabs":[{"Token":"dk-1","Window":"window:w1"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := maps.Clone(good)
			files["scheduler"] = []byte(`{"format":2,"seq":1,"state":{"On":true,"Started":` + tt.started + `,"Runs":[` + tt.runs + `]}}`)
			_, set := newSet()

			usable, damaged, err := set.Load(files, 0, 1)

			require.NoError(t, err, "expected the file to be built again, not refused")
			require.Equal(t, []string{"scheduler.json holds a run that is not whole"}, damaged, "expected the file named, and nothing it holds")
			require.False(t, usable, "expected no state")
		})
	}
}

func TestRuns_Slots_is_the_number_the_owner_set_cut_to_the_cores(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		lines        []log.Line
		unset, cores int
		want         int
	}{
		{"none set", nil, 8, 16, 8},
		{"none set, the number given is not cut", nil, 3, 1, 3},
		{"0 set", []log.Line{slotsSet(1, "0")}, 8, 16, 0},
		{"the last one set", []log.Line{slotsSet(1, "3"), slotsSet(2, "4")}, 8, 16, 4},
		{"as many as the cores", []log.Line{slotsSet(1, "16")}, 8, 16, 16},
		{"one more than the cores", []log.Line{slotsSet(1, "17")}, 8, 16, 16},
		{"12 set on 8 cores", []log.Line{slotsSet(1, "12")}, 4, 8, 8},
		{"12 set on 16 cores", []log.Line{slotsSet(1, "12")}, 8, 16, 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, _ := apply(t, tt.lines...)

			got := rs.Slots(tt.unset, tt.cores)

			require.Equal(t, tt.want, got, "expected this many slots")
		})
	}
}

// A docket from before the owner could set the number of slots wrote format 2.
func TestLoad_reads_a_scheduler_file_of_format_2_as_it_stands_with_no_number_set(t *testing.T) {
	t.Parallel()
	rs, set := newSet()
	files := map[string][]byte{"scheduler": []byte(`{"format":2,"seq":1,"state":{"On":true,"Started":null,"Runs":null}}`)}

	// Read from line 1 on, so a file that had to be built again would not be usable.
	usable, damaged, err := set.Load(files, 1, 1)

	require.NoError(t, err, "expected the file to be read")
	require.Empty(t, damaged, "expected the file to be whole")
	require.True(t, usable, "expected the file used as it stands")
	require.True(t, rs.On(), "expected the scheduler on as the file says")
	require.Equal(t, 8, rs.Slots(8, 16), "expected no number set")
}
