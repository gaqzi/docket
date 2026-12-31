// What the state file of the costs keeps of each bead.cost line, and which
// closed beads are due to be counted.

package trend_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/trend"
)

// logged applies one line to the projection.
func logged(t *testing.T, p projection.Projection, data string) {
	t.Helper()
	change, err := p.Takes[logline.ActionBeadCost](log.Line{Action: logline.ActionBeadCost, Data: jsontext.Value(data)})
	require.NoError(t, err, "expected the line to be taken: %s", data)
	if change != nil {
		change()
	}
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
	return `{"project":"` + project + `","bead":"` + id + `","closedAt":"` + closed.Format(time.RFC3339) + `","rule":2}`
}

// held is what the state file holds.
func held(t *testing.T, p projection.Projection) string {
	t.Helper()
	text, err := json.Marshal(p.Holds, logjson.Writing)
	require.NoError(t, err, "expected the state to encode")
	return string(text)
}

func TestTrends_Projection_is_the_state_file_costs_of_the_bead_cost_lines(t *testing.T) {
	got := trend.New().Projection()

	require.Equal(t, "costs", got.Name, "expected the name of the state file")
	require.Equal(t, 2, got.Format, "expected no format that is built again from the log")
	require.True(t, got.Added, "expected a docket from before the file to have left it out")
	require.Equal(t, []string{logline.ActionBeadCost, log.ActionOpened}, slices.Sorted(maps.Keys(got.Takes)), "expected the kinds of line taken")
}

// counted is a bead.cost line of al-1 by the new rule, closed at 10:00 on the
// 20th, of a role that took two models.
const counted = `{"project":"/work/shop","bead":"al-1","title":"Count","type":"feature","closedAt":"2026-12-20T10:00:00Z",` +
	`"rule":2,"parent":{"id":"al-9","title":"Parser"},"deliveryMinutes":90,"workingMinutes":12,"models":{},` +
	`"roles":[{"role":"main","runs":2,"workingMinutes":8,"purposes":["Build it"],"models":{` +
	`"opus":{"outputTokens":30,"freshInputTokens":50,"cachedInputTokens":200,"writtenInputTokens":40},` +
	`"haiku":{"outputTokens":2,"freshInputTokens":7,"cachedInputTokens":1,"writtenInputTokens":4}}}]}`

// keptOfCounted is what is held of counted, closed at the time given.
func keptOfCounted(closedAt string) string {
	return `{"id":"al-1","title":"Count","type":"feature","closedAt":"` + closedAt + `","deliveryMinutes":90,"workingMinutes":12,` +
		`"parent":{"id":"al-9","title":"Parser"},` +
		`"roles":[{"role":"main","runs":2,"workingMinutes":8,"newInput":13,"writtenInput":44,"cachedInput":201,"output":32}]}`
}

// noneOf is a bead.cost line of a bead with no transcript.
func noneOf(id, closedAt string) string {
	return `{"project":"/work/shop","bead":"` + id + `","title":"Count","type":"feature","closedAt":"` + closedAt + `","rule":2,"none":true}`
}

func TestTrends_keeps_what_the_bead_cost_lines_of_the_new_rule_say_of_each_bead(t *testing.T) {
	const later = "2026-12-21T10:00:00Z"
	tests := []struct {
		name  string
		lines []string
		// want is the beads held of the shop.
		want string
	}{
		{
			name:  "the tokens of each role, of the four kinds, of all its models",
			lines: []string{counted},
			want:  `{"al-1":` + keptOfCounted("2026-12-20T10:00:00Z") + `}`,
		},
		{
			name: "of a bead with no parent no parent, and no delivery time of one never started",
			lines: []string{`{"project":"/work/shop","bead":"al-2","title":"Older","type":"bug","closedAt":"2026-12-19T10:00:00Z",` +
				`"rule":2,"deliveryMinutes":null,"workingMinutes":0,"models":{},"roles":[]}`},
			want: `{"al-2":{"id":"al-2","title":"Older","type":"bug","closedAt":"2026-12-19T10:00:00Z","deliveryMinutes":null,"workingMinutes":0,"roles":[]}}`,
		},
		{
			name: "only the new work of a bead counted again",
			lines: []string{counted, `{"project":"/work/shop","bead":"al-1","title":"Again","type":"bug","closedAt":"2026-12-21T10:00:00Z",` +
				`"rule":2,"deliveryMinutes":null,"workingMinutes":1,"models":{},"roles":[]}`},
			want: `{"al-1":{"id":"al-1","title":"Again","type":"bug","closedAt":"2026-12-21T10:00:00Z","deliveryMinutes":null,"workingMinutes":1,"roles":[]}}`,
		},
		{
			name:  "of a bead with no transcript its closing and that there is none",
			lines: []string{noneOf("al-2", later)},
			want:  `{"al-2":{"id":"al-2","closedAt":"2026-12-21T10:00:00Z","none":true}}`,
		},
		{
			name:  "a bead's cost, at the new closing, when its transcripts are gone since",
			lines: []string{counted, noneOf("al-1", later)},
			want:  `{"al-1":` + keptOfCounted(later) + `}`,
		},
		{
			name:  "the later cost of a bead that had none",
			lines: []string{noneOf("al-1", "2026-12-19T10:00:00Z"), counted},
			want:  `{"al-1":` + keptOfCounted("2026-12-20T10:00:00Z") + `}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := trend.New().Projection()

			loggedAll(t, p, tt.lines)

			require.JSONEq(t, `{"Projects":{"/work/shop":{"Beads":`+tt.want+`}}}`, held(t, p), "expected the state file")
		})
	}
}

func TestTrends_state_file_is_read_back_as_it_was_written(t *testing.T) {
	written := trend.New().Projection()
	loggedAll(t, written, []string{counted, noneOf("al-2", "2026-12-21T10:00:00Z")})
	read := trend.New().Projection()

	err := json.Unmarshal([]byte(held(t, written)), read.Holds, logjson.Reading)

	require.NoError(t, err, "expected the state file to be read")
	require.JSONEq(t, held(t, written), held(t, read), "expected all that was written")
}

func TestTrends_changes_nothing_at_a_bead_cost_line_of_the_old_rule(t *testing.T) {
	p := trend.New().Projection()

	change, err := p.Takes[logline.ActionBeadCost](log.Line{Action: logline.ActionBeadCost, Data: jsontext.Value(
		`{"project":"/work/shop","bead":"al-1","title":"Count","type":"task","closedAt":"2026-12-20T10:00:00Z","workingMinutes":3}`)})

	require.NoError(t, err, "expected the line to be read")
	require.Nil(t, change, "expected it to change nothing")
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

			_, err := p.Takes[logline.ActionBeadCost](log.Line{Action: logline.ActionBeadCost, Data: jsontext.Value(tt.data)})

			var refusal *log.RefusalError
			require.ErrorAs(t, err, &refusal, "expected the line refused")
		})
	}
}

func TestTrends_Due_lists_the_closings_an_hour_old_that_are_not_counted_oldest_first(t *testing.T) {
	now := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)
	earlier := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	newest := time.Date(2026, time.December, 21, 10, 0, 0, 0, time.UTC)
	later := time.Date(2026, time.December, 22, 9, 0, 0, 0, time.UTC)
	lines := []string{
		costOf("/work/shop", "al-2", newest),
		costOf("/work/blog", "al-3", earlier),
		noneOf("al-4", "2026-12-21T10:00:00Z"),
	}
	tests := []struct {
		name    string
		project string
		closed  []trend.Closing
		want    []string
	}{
		{
			name:    "all of a project with nothing counted, by closing and then id",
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
			name:    "one closed before a bead counted, and counted only in another project",
			project: "/work/shop",
			closed:  []trend.Closing{{ID: "al-2", At: newest}, {ID: "al-3", At: earlier}},
			want:    []string{"al-3"},
		},
		{
			name:    "never one counted as having no transcript",
			project: "/work/shop",
			closed:  []trend.Closing{{ID: "al-4", At: newest}},
		},
		{
			name:    "a counted bead closed again",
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
