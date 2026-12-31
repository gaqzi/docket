// What the Trends section shows of the stories kept: the project, its days, the
// values of each story by each metric, and each day's spread.

package trend_test

import (
	"encoding/json/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// spent is a bead.cost line of the bead, a task closed then. rest is fields of
// the line to have in place of those, or beside them, each after a comma.
func spent(project, id, closed, rest string) string {
	fields := map[string]any{"project": project, "bead": id, "title": "Title of " + id, "type": "task", "closedAt": closed,
		"rule": 2, "workingMinutes": 10, "deliveryMinutes": nil, "models": map[string]any{}, "roles": []any{}}
	if rest != "" {
		if err := json.Unmarshal([]byte("{"+rest[1:]+"}"), &fields); err != nil {
			panic("invariant: the fields of a test's line are JSON")
		}
	}
	line, err := json.Marshal(fields)
	if err != nil {
		panic("invariant: the fields of a test's line are JSON")
	}
	return string(line)
}

// worked is a bead.cost line of a story of the shop that took those working
// minutes.
func worked(id, closed string, minutes int) string {
	return spent("/work/shop", id, closed, `,"workingMinutes":`+strconv.Itoa(minutes))
}

// march is when the tests of the overview look: 12:00 on 3 March 2026, UTC.
var march = time.Date(2026, time.March, 3, 12, 0, 0, 0, time.UTC)

// overview is what Trends that took the lines show.
func overview(t *testing.T, project string, zone *time.Location, lines ...string) trend.Overview {
	t.Helper()
	trends := trend.New()
	loggedAll(t, trends.Projection(), lines)
	got, err := trends.Overview(project, "", march, zone)
	require.NoError(t, err, "expected yesterday to be a day there is")
	return got
}

// encoded is the value as JSON.
func encoded(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	require.NoError(t, err, "expected the value to encode")
	return string(text)
}

// role is one role of a bead.cost line, with one token of each kind times n.
func role(name string, n int) string {
	of := func(tokens int) string { return strconv.Itoa(tokens * n) }
	return `{"role":"` + name + `","runs":1,"workingMinutes":1,"purposes":[],"models":{"opus":{"outputTokens":` + of(1) +
		`,"freshInputTokens":` + of(5) + `,"cachedInputTokens":` + of(3) + `,"writtenInputTokens":` + of(2) + `}}}`
}

func TestTrends_Overview_reads_each_metric_of_a_story(t *testing.T) {
	tests := []struct {
		name string
		rest string
		want string
	}{
		{name: "no roles and never started", rest: ``, want: `[10,null,null,null]`},
		{name: "a delivery time", rest: `,"deliveryMinutes":90`, want: `[10,null,null,90]`},
		{name: "a role other than main with no run, no agents' tokens", rest: `,"roles":[` + strings.Replace(role("green", 1), `"runs":1`, `"runs":0`, 1) + `]`, want: `[10,null,null,null]`},
		// Each role has 5 fresh, 2 of them written, 3 cached and 1 of output.
		{name: "the main session alone", rest: `,"roles":[` + role("main", 1) + `]`, want: `[10,null,9,null]`},
		{name: "agents alone, all their roles", rest: `,"roles":[` + role("green", 1) + `,` + role("red", 10) + `]`, want: `[10,99,null,null]`},
		{name: "both, apart", rest: `,"roles":[` + role("main", 2) + `,` + role("green", 1) + `]`, want: `[10,9,18,null]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, spent("/work/shop", "al-1", "2026-03-02T10:00:00Z", tt.rest))

			require.Len(t, got.Stories, 1, "expected the story")
			require.JSONEq(t, tt.want, encoded(t, got.Stories[0].Values), "expected a value for each metric")
		})
	}
}

func TestTrends_Overview_lists_the_metrics_in_order_with_their_units(t *testing.T) {
	got := overview(t, "", time.UTC)

	require.JSONEq(t, `{"day":"2026-03-02","relative":"yesterday","after":"now","standOutFactor":2,"days":[],"projects":[],"stories":[],"metrics":[`+
		`{"name":"Working time","unit":"minutes","days":[]},`+
		`{"name":"Agents' tokens","unit":"tokens","days":[]},`+
		`{"name":"Main session's tokens","unit":"tokens","days":[]},`+
		`{"name":"Delivery time","unit":"minutes","days":[]}]}`, encoded(t, got), "expected no project and no day")
}

// storyIDs are the ids of the stories shown, in order.
func storyIDs(got trend.Overview) []string {
	var ids []string
	for _, s := range got.Stories {
		ids = append(ids, s.ID)
	}
	return ids
}

func TestTrends_Overview_orders_the_stories_that_closed_at_once_by_id(t *testing.T) {
	const closed = "2026-03-02T10:00:00Z"

	got := overview(t, "", time.UTC, worked("al-5", closed, 1), worked("al-2", closed, 1), worked("al-7", closed, 1),
		worked("al-1", closed, 1), worked("al-6", closed, 1), worked("al-3", closed, 1), worked("al-4", closed, 1))

	require.Equal(t, []string{"al-1", "al-2", "al-3", "al-4", "al-5", "al-6", "al-7"}, storyIDs(got), "expected them by id")
}

func TestTrends_Overview_shows_no_epic_decision_or_bead_without_a_transcript(t *testing.T) {
	const closed = "2026-03-02T10:00:00Z"

	got := overview(t, "", time.UTC,
		spent("/work/shop", "al-1", closed, `,"type":"epic"`),
		spent("/work/shop", "al-2", closed, `,"type":"decision"`),
		spent("/work/shop", "al-3", closed, `,"none":true`),
		spent("/work/shop", "al-4", closed, `,"type":"bug"`))

	require.Equal(t, []string{"al-4"}, storyIDs(got), "expected the story alone")
}

func TestTrends_Overview_shows_the_days_up_to_yesterday_of_the_zone(t *testing.T) {
	east := time.FixedZone("east", 2*60*60)
	tests := []struct {
		name    string
		zone    *time.Location
		lines   []string
		days    string
		stories string
	}{
		{
			name: "from the first with a story, one without among them, and none of today",
			zone: time.UTC,
			lines: []string{worked("al-2", "2026-03-02T14:30:00Z", 1), worked("al-1", "2026-02-28T09:05:00Z", 1),
				worked("al-3", "2026-03-03T08:00:00Z", 1)},
			days:    `["2026-02-28","2026-03-01","2026-03-02"]`,
			stories: `[["al-1","2026-02-28","09:05"],["al-2","2026-03-02","14:30"]]`,
		},
		{
			name:  "at most the last 14",
			zone:  time.UTC,
			lines: []string{worked("al-1", "2026-02-16T23:59:00Z", 1), worked("al-2", "2026-02-17T00:01:00Z", 1)},
			days: `["2026-02-17","2026-02-18","2026-02-19","2026-02-20","2026-02-21","2026-02-22","2026-02-23",` +
				`"2026-02-24","2026-02-25","2026-02-26","2026-02-27","2026-02-28","2026-03-01","2026-03-02"]`,
			stories: `[["al-2","2026-02-17","00:01"]]`,
		},
		{
			name: "each story on its day and time in the zone",
			zone: east,
			lines: []string{worked("al-1", "2026-03-01T21:59:00Z", 1), worked("al-2", "2026-03-01T22:01:00Z", 1),
				worked("al-3", "2026-03-02T22:01:00Z", 1)},
			days:    `["2026-03-01","2026-03-02"]`,
			stories: `[["al-1","2026-03-01","23:59"],["al-2","2026-03-02","00:01"]]`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", tt.zone, tt.lines...)

			require.JSONEq(t, tt.days, encoded(t, got.Days), "expected the days")
			require.JSONEq(t, tt.stories, encoded(t, whenOf(got)), "expected the stories with their days")
		})
	}
}

// whenOf is the id, day and time of each story shown.
func whenOf(got trend.Overview) [][]string {
	var when [][]string
	for _, s := range got.Stories {
		when = append(when, []string{s.ID, s.Day, s.Time})
	}
	return when
}

func TestTrends_Overview_gives_the_spread_of_each_day(t *testing.T) {
	const on = "2026-03-02T10:00:00Z"
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{
			name: "of five the median, the quarters and the tenths",
			lines: []string{worked("al-1", on, 50), worked("al-2", on, 10), worked("al-3", on, 40),
				worked("al-4", on, 20), worked("al-5", on, 30)},
			want: `[{"typical":30,"middle":{"from":20,"to":40},"most":{"from":14,"to":46}}]`,
		},
		{
			name:  "of two, read between them",
			lines: []string{worked("al-1", on, 10), worked("al-2", on, 20)},
			want:  `[{"typical":15,"middle":{"from":12.5,"to":17.5},"most":{"from":11,"to":19}}]`,
		},
		{
			name:  "of one the median alone, and nothing of a day without",
			lines: []string{worked("al-1", "2026-03-01T10:00:00Z", 10)},
			want:  `[{"typical":10},null]`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, "", time.UTC, tt.lines...)

			require.JSONEq(t, tt.want, encoded(t, got.Metrics[0].Days), "expected the spreads of the working time")
		})
	}
}

func TestTrends_Overview_shows_one_project(t *testing.T) {
	lines := []string{
		spent("/work/alpha", "al-1", "2026-03-01T10:00:00Z", ""),
		spent("/work/beta", "be-1", "2026-03-02T10:00:00Z", ""),
		spent("/old/alpha", "al-2", "2026-02-27T10:00:00Z", ""),
		spent("/work/gamma", "ga-1", "2026-03-03T10:00:00Z", ""),
		spent("/work/delta", "de-1", "2026-03-02T11:00:00Z", `,"type":"epic"`),
	}
	tests := []struct {
		name    string
		asked   string
		project string
		folder  string
		stories []string
	}{
		{name: "the one whose story closed last by yesterday", asked: "", project: "beta", folder: "/work/beta", stories: []string{"be-1"}},
		{name: "the one asked, of two of a name the later", asked: "alpha", project: "alpha", folder: "/work/alpha", stories: []string{"al-1"}},
		{name: "one asked that has no story", asked: "gone", project: "gone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := overview(t, tt.asked, time.UTC, lines...)

			require.Equal(t, tt.project, got.Project, "expected the name")
			require.Equal(t, tt.folder, got.Folder, "expected the folder")
			require.Equal(t, tt.stories, storyIDs(got), "expected its stories alone")
		})
	}
}

func TestTrends_Overview_lists_each_name_of_a_project_with_a_story_once(t *testing.T) {
	got := overview(t, "", time.UTC,
		spent("/work/beta", "be-1", "2026-03-02T10:00:00Z", ""),
		spent("/work/alpha", "al-1", "2026-03-01T10:00:00Z", ""),
		spent("/old/alpha", "al-2", "2026-02-27T10:00:00Z", ""),
		spent("/work/gamma", "ga-1", "2026-03-03T10:00:00Z", ""),
		spent("/work/delta", "de-1", "2026-03-02T11:00:00Z", `,"type":"epic"`))

	require.Equal(t, []string{"alpha", "beta", "gamma"}, got.Projects, "expected the names in order")
}
