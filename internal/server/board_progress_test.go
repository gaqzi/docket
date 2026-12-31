// The progress of a unit as GET /api/snapshot gives it. Black-box budget: a
// record with the group is the happy path, one whose group cannot be read the
// unhappy one. The last step left out and the unchanged ETag are cases the
// story asks to be driven through the board. The group's checks and the
// standings that show it are rules of internal/work.

package server_test

import (
	"encoding/json/v2"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	progressCounts = "stories: 4\nstories done: 1\n"
	lastStepLine   = "last step: dk-9.2\n"
	progressTimes  = "started: 2026-12-26T07:00:00Z\ntimed to: 2026-12-26T10:00:00Z\nworked: 7200\nwaited: 1500\n"
)

// progressRecord writes the working record of dk-9 with the fields and returns
// the folder of the sessions that reach it.
func progressRecord(t *testing.T, fields string) string {
	t.Helper()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/a/work-status/dk-9"),
		unitRecord("dk-9", "/p/docket", "standing: working\ntitle: T\nstep: s\n"+fields))
	return sessions
}

func TestBoard_gives_a_unit_the_progress_of_its_record(t *testing.T) {
	tests := []struct {
		name   string
		fields string
		want   map[string]any
	}{
		{
			name:   "the whole group",
			fields: progressCounts + lastStepLine + progressTimes + "story times: 3000 4200\n",
			want: map[string]any{"stories": 4.0, "storiesDone": 1.0, "lastStep": "dk-9.2",
				"started": 1798268400000.0, "timedTo": 1798279200000.0, "worked": 7200.0, "waited": 1500.0,
				"storyTimes": []any{3000.0, 4200.0}},
		},
		{
			name:   "no lastStep key without a last step line",
			fields: progressCounts + progressTimes,
			want: map[string]any{"stories": 4.0, "storiesDone": 1.0,
				"started": 1798268400000.0, "timedTo": 1798279200000.0, "worked": 7200.0, "waited": 1500.0,
				"storyTimes": []any{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := startWithSessions(t, progressRecord(t, tt.fields))

			raw := boardUnits(t, srv)

			var got []struct {
				Progress map[string]any `json:"progress"`
			}
			require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
			require.Len(t, got, 1, "expected the one unit, got %s", raw)
			require.Equal(t, tt.want, got[0].Progress, "expected the unit's progress")
		})
	}
}

func TestBoard_gives_a_unit_whose_progress_group_cannot_be_read_no_progress_key(t *testing.T) {
	srv := startWithSessions(t, progressRecord(t, progressCounts+lastStepLine+
		"started: 2026-12-26T07:00:00Z\ntimed to: 2026-12-26T10:00:00Z\nworked: ten\nwaited: 1500\n"))

	raw := boardUnits(t, srv)

	var got []map[string]any
	require.NoError(t, json.Unmarshal(raw, &got), "expected units to be a JSON list, got %s", raw)
	want := []map[string]any{{"unit": "dk-9", "project": "docket", "title": "T", "standing": "working", "step": "s",
		"session": "s-live", "sessionName": ""}}
	require.Equal(t, want, got, "expected the unit as one without the group")
}

func TestBoard_keeps_its_etag_while_a_board_with_progress_is_unchanged(t *testing.T) {
	clk := &testClock{}
	srv, _ := startClocked(t, clk, progressRecord(t, progressCounts+lastStepLine+progressTimes), nil)
	e := &env{t: t, srv: srv}
	e.boardIfNoneMatch("")
	clk.advance(30 * time.Second)
	first := e.boardIfNoneMatch("")
	require.Contains(t, first.body, `"progress"`, "expected the first board to hold the unit's progress")
	clk.advance(time.Hour)

	got := e.boardIfNoneMatch(first.etag)

	require.Equal(t, boardReply{status: 304, body: "", etag: first.etag, cacheControl: "no-store", contentType: ""}, got,
		"expected a later poll of the unchanged board to keep its ETag")
}
