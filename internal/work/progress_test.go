package work_test

import (
	"path/filepath"
	"testing"

	"docket/internal/testsetup"
	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

// progressLines is a record's progress group.
const progressLines = "stories: 4\nstories done: 1\nlast step: dk-9.2\n" +
	"started: 2026-12-26T07:00:00Z\ntimed to: 2026-12-26T10:00:00Z\nworked: 7200\nwaited: 1500\nstory times: 3000 4200\n"

func TestScan_gives_a_unit_its_records_progress_only_while_working_blocked_or_done(t *testing.T) {
	progress := &work.Progress{
		Stories: 4, StoriesDone: 1, LastStep: "dk-9.2",
		Started: 1798268400000, TimedTo: 1798279200000,
		Worked: 7200, Waited: 1500, StoryTimes: []int{3000, 4200},
	}
	tests := []struct {
		name     string
		standing string
		want     *work.Progress
	}{
		{name: "working", standing: "working", want: progress},
		{name: "blocked", standing: "blocked", want: progress},
		{name: "done", standing: "done", want: progress},
		{name: "landed", standing: "landed", want: nil},
		{name: "a standing the contract does not have", standing: "paused", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions, cwd := t.TempDir(), t.TempDir()
			testsetup.WriteFile(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
				"version: 1\nstanding: "+tt.standing+"\nproject: /p/docket\n"+progressLines+"leftover: x not on main\n")

			got := scan(sessions, cwd)

			require.Len(t, got, 1, "expected the one record as a unit")
			require.Equal(t, tt.want, got[0].Progress, "expected the progress of a %s unit", tt.standing)
		})
	}
}
