// What the state file of the trends keeps of each bead.cost line, and which
// closed beads are due to be counted.

package trend_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/trend"
)

// logged applies one line to the projection.
func logged(t *testing.T, p projection.Projection, data string) {
	t.Helper()
	change, err := p.Takes[logline.ActionBeadCost](log.Line{Action: logline.ActionBeadCost, Data: json.RawMessage(data)})
	require.NoError(t, err, "expected the line to be taken: %s", data)
	change()
}

// loggedAll applies the lines to the projection, in order.
func loggedAll(t *testing.T, p projection.Projection, lines []string) {
	t.Helper()
	for _, data := range lines {
		logged(t, p, data)
	}
}

// costOf is the data of a bead.cost line that says no more than which closing
// of which bead it is.
func costOf(project, id string, closed time.Time) string {
	return `{"project":"` + project + `","bead":"` + id + `","closedAt":"` + closed.Format(time.RFC3339) + `"}`
}

// held is what the state file holds.
func held(t *testing.T, p projection.Projection) string {
	t.Helper()
	text, err := json.Marshal(p.Holds)
	require.NoError(t, err, "expected the state to encode")
	return string(text)
}

func TestTrends_Projection_is_the_state_file_trends_of_the_bead_cost_lines(t *testing.T) {
	got := trend.New().Projection()

	require.Equal(t, "trends", got.Name, "expected the name of the state file")
	require.True(t, got.Added, "expected a docket from before the file to have left it out")
	require.Equal(t, []string{logline.ActionBeadCost, log.ActionOpened}, slices.Sorted(maps.Keys(got.Takes)), "expected the kinds of line taken")
}

func TestTrends_keeps_the_latest_cost_of_each_bead_and_the_newest_closing_of_each_project(t *testing.T) {
	p := trend.New().Projection()

	logged(t, p, `{"project":"/work/shop","bead":"al-1","title":"First try","type":"task","closedAt":"2026-12-20T10:00:00Z",`+
		`"deliveryMinutes":5,"workingMinutes":1,"models":{},"roles":[]}`)
	logged(t, p, `{"project":"/work/shop","bead":"al-1","title":"Count","type":"feature","closedAt":"2026-12-21T10:00:00Z",`+
		`"deliveryMinutes":90,"workingMinutes":12,`+
		`"models":{"opus":{"outputTokens":40,"freshInputTokens":30,"cachedInputTokens":20},"haiku":{"outputTokens":2,"freshInputTokens":1,"cachedInputTokens":1}},`+
		`"roles":[{"role":"main","runs":2,"workingMinutes":8,"purposes":["Build it"],`+
		`"models":{"opus":{"outputTokens":40,"freshInputTokens":30,"cachedInputTokens":20},"haiku":{"outputTokens":2,"freshInputTokens":1,"cachedInputTokens":1}}}]}`)
	logged(t, p, `{"project":"/work/shop","bead":"al-2","title":"Older","type":"bug","closedAt":"2026-12-19T10:00:00Z",`+
		`"deliveryMinutes":null,"workingMinutes":3,"models":{},"roles":[]}`)
	logged(t, p, `{"project":"/work/blog","bead":"bl-1","title":"Post","type":"task","closedAt":"2026-12-18T10:00:00Z",`+
		`"deliveryMinutes":1,"workingMinutes":1,"models":{},"roles":[]}`)

	require.JSONEq(t, `{"Projects":{
		"/work/shop":{"Newest":"2026-12-21T10:00:00Z","Beads":{
			"al-1":{"id":"al-1","title":"Count","type":"feature","closedAt":"2026-12-21T10:00:00Z","deliveryMinutes":90,"workingMinutes":12,"outputTokens":42,
				"roles":[{"role":"main","runs":2,"workingMinutes":8,"outputTokens":42}]},
			"al-2":{"id":"al-2","title":"Older","type":"bug","closedAt":"2026-12-19T10:00:00Z","deliveryMinutes":null,"workingMinutes":3,"outputTokens":0,"roles":[]}}},
		"/work/blog":{"Newest":"2026-12-18T10:00:00Z","Beads":{
			"bl-1":{"id":"bl-1","title":"Post","type":"task","closedAt":"2026-12-18T10:00:00Z","deliveryMinutes":1,"workingMinutes":1,"outputTokens":0,"roles":[]}}}
	}}`, held(t, p), "expected the state file")
}

func TestTrends_refuses_a_bead_cost_line_it_cannot_keep(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{name: "without a project", data: `{"bead":"al-1","closedAt":"2026-12-20T10:00:00Z"}`},
		{name: "without a bead", data: `{"project":"/work/shop","closedAt":"2026-12-20T10:00:00Z"}`},
		{name: "without a closing", data: `{"project":"/work/shop","bead":"al-1","closedAt":null}`},
		{name: "with data that does not fit", data: `{"project":"/work/shop","bead":1,"closedAt":"2026-12-20T10:00:00Z"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := trend.New().Projection()

			_, err := p.Takes[logline.ActionBeadCost](log.Line{Action: logline.ActionBeadCost, Data: json.RawMessage(tt.data)})

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected the line refused")
		})
	}
}

func TestTrends_Due_lists_the_closings_an_hour_old_that_are_not_logged_oldest_first(t *testing.T) {
	now := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)
	earlier := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	newest := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC)
	later := time.Date(2026, time.December, 22, 9, 0, 0, 0, time.UTC)
	// al-1 is logged at an earlier closing and al-2 at the newest one; another
	// project has a later one.
	lines := []string{
		costOf("/work/shop", "al-1", earlier),
		costOf("/work/shop", "al-2", newest),
		costOf("/work/blog", "bl-1", later),
	}
	tests := []struct {
		name    string
		project string
		closed  []trend.Closing
		want    []string
	}{
		{
			name:    "all of a project with nothing logged, by closing and then id",
			project: "/work/new",
			closed:  []trend.Closing{{ID: "n-1", At: later}, {ID: "n-3", At: earlier}, {ID: "n-2", At: earlier}},
			want:    []string{"n-2", "n-3", "n-1"},
		},
		{
			name:    "one closed an hour ago, not one closed a second later",
			project: "/work/new",
			closed:  []trend.Closing{{ID: "n-1", At: now.Add(-time.Hour + time.Second)}, {ID: "n-2", At: now.Add(-time.Hour)}},
			want:    []string{"n-2"},
		},
		{
			name:    "never one that is not closed",
			project: "/work/new",
			closed:  []trend.Closing{{ID: "n-1"}},
		},
		{
			name:    "none closed before the newest closing logged",
			project: "/work/shop",
			closed:  []trend.Closing{{ID: "al-1", At: earlier}, {ID: "al-3", At: newest.Add(-time.Second)}},
		},
		{
			name:    "at the newest closing logged, those not logged at it",
			project: "/work/shop",
			closed:  []trend.Closing{{ID: "al-2", At: newest}, {ID: "al-3", At: newest}, {ID: "al-1", At: newest}},
			want:    []string{"al-1", "al-3"},
		},
		{
			name:    "a logged bead closed again after it",
			project: "/work/shop",
			closed:  []trend.Closing{{ID: "al-2", At: newest.Add(time.Second)}},
			want:    []string{"al-2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trends := trend.New()
			loggedAll(t, trends.Projection(), lines)

			got := trends.Due(tt.project, tt.closed, now)

			require.Equal(t, tt.want, got, "expected the beads due")
		})
	}
}
