// The day Trends is looked at for: what is cut off after it, what it is called,
// which days lead from it, and which there is none to show of.

package trend_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/trend"
)

// fifth is when the tests of the days look: 12:00 on 5 March 2026, UTC.
var fifth = time.Date(2026, time.March, 5, 12, 0, 0, 0, time.UTC)

// daily are a story of alpha closed at 10:00 on each day from 1 to 5 March,
// and one of beta on 2 March after alpha's of that day.
func daily() []string {
	return []string{
		spent("/work/alpha", "al-1", "2026-03-01T10:00:00Z", ""),
		spent("/work/alpha", "al-2", "2026-03-02T10:00:00Z", ""),
		spent("/work/beta", "be-1", "2026-03-02T11:00:00Z", ""),
		spent("/work/alpha", "al-3", "2026-03-03T10:00:00Z", ""),
		spent("/work/alpha", "al-4", "2026-03-04T10:00:00Z", ""),
		spent("/work/alpha", "al-5", "2026-03-05T10:00:00Z", ""),
	}
}

// onDay is what Trends that took the lines show of the project for the day.
func onDay(t *testing.T, project, day string, now time.Time, zone *time.Location, lines ...string) trend.Overview {
	t.Helper()
	trends := trend.New()
	loggedAll(t, trends.Projection(), lines)
	got, err := trends.Overview(project, day, now, zone)
	require.NoError(t, err, "expected the day %q to be one there is", day)
	return got
}

func TestTrends_Overview_shows_the_stories_closed_up_to_the_end_of_the_day(t *testing.T) {
	tests := []struct {
		name, asked, day, project string
		zone                      *time.Location
		days, stories             []string
		compared                  int
	}{
		{name: "no day is yesterday", asked: "alpha", day: "", project: "alpha", zone: time.UTC,
			days:    []string{"2026-03-01", "2026-03-02", "2026-03-03", "2026-03-04"},
			stories: []string{"al-1", "al-2", "al-3", "al-4"}, compared: 4},
		{name: "a day before", asked: "alpha", day: "2026-03-02", project: "alpha", zone: time.UTC,
			days: []string{"2026-03-01", "2026-03-02"}, stories: []string{"al-1", "al-2"}, compared: 2},
		{name: "now takes today's too", asked: "alpha", day: "now", project: "alpha", zone: time.UTC,
			days:    []string{"2026-03-01", "2026-03-02", "2026-03-03", "2026-03-04", "2026-03-05"},
			stories: []string{"al-1", "al-2", "al-3", "al-4", "al-5"}, compared: 5},
		{name: "with no project, the one that closed last by then", asked: "", day: "2026-03-02", project: "beta", zone: time.UTC,
			days: []string{"2026-03-02"}, stories: []string{"be-1"}, compared: 1},
		// 14 hours east, al-2 closed at 00:00 on 3 March.
		{name: "the day of the zone", asked: "alpha", day: "2026-03-02", project: "alpha", zone: time.FixedZone("east", 14*60*60),
			days: []string{"2026-03-02"}, stories: []string{"al-1"}, compared: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := onDay(t, tt.asked, tt.day, fifth, tt.zone, daily()...)

			require.Equal(t, tt.project, got.Project, "expected the project")
			require.Equal(t, tt.days, got.Days, "expected the days up to the one shown")
			require.Equal(t, tt.stories, storyIDs(got), "expected nothing that closed later")
			require.NotNil(t, got.Verdict, "expected a verdict")
			require.Equal(t, tt.compared, got.Verdict.Stories, "expected nothing that closed later to be judged")
		})
	}
}

func TestTrends_Overview_shows_nothing_of_a_day_before_the_first_story(t *testing.T) {
	got := onDay(t, "alpha", "2026-02-27", fifth, time.UTC, daily()...)

	require.Empty(t, got.Days, "expected no day")
	require.Empty(t, got.Stories, "expected no story")
	require.Nil(t, got.Verdict, "expected no verdict")
}

func TestTrends_Overview_names_the_day_and_the_days_that_lead_from_it(t *testing.T) {
	tests := []struct {
		name, day, want string
	}{
		{name: "yesterday without one asked", day: "",
			want: `{"day":"2026-03-04","relative":"yesterday","before":"2026-03-03","after":"now"}`},
		{name: "yesterday by its date", day: "2026-03-04",
			want: `{"day":"2026-03-04","relative":"yesterday","before":"2026-03-03","after":"now"}`},
		{name: "the day before yesterday, which leads to it without a date", day: "2026-03-03",
			want: `{"day":"2026-03-03","before":"2026-03-02","after":""}`},
		{name: "now, with no day after", day: "now",
			want: `{"day":"2026-03-05","relative":"today","before":"","partial":true}`},
		{name: "today by its date", day: "2026-03-05",
			want: `{"day":"2026-03-05","relative":"today","before":"","partial":true}`},
		{name: "the first day with a story, with no day before", day: "2026-03-01",
			want: `{"day":"2026-03-01","after":"2026-03-02"}`},
		{name: "a day before the first story, with no day before", day: "2026-02-27",
			want: `{"day":"2026-02-27","after":"2026-02-28"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := onDay(t, "alpha", tt.day, fifth, time.UTC, daily()...)

			require.JSONEq(t, tt.want, encoded(t, dayOf(got)), "expected the day and where it leads")
		})
	}
}

// dayOf is what the reply says of its day alone.
func dayOf(got trend.Overview) trend.ShownDay { return got.ShownDay }

func TestTrends_Overview_has_no_day_before_for_a_project_without_a_story(t *testing.T) {
	got := onDay(t, "gone", "", fifth, time.UTC, daily()...)

	require.Nil(t, got.Before, "expected no day before")
}

func TestTrends_Overview_says_when_the_last_costs_of_the_day_are_not_logged_yet(t *testing.T) {
	east := time.FixedZone("east", 2*60*60)
	tests := []struct {
		name, day string
		now       time.Time
		zone      *time.Location
		want      bool
	}{
		{name: "now", day: "now", now: fifth, zone: time.UTC, want: true},
		{name: "yesterday, a minute under two hours after its end", day: "",
			now: time.Date(2026, time.March, 5, 1, 59, 0, 0, time.UTC), zone: time.UTC, want: true},
		{name: "yesterday, two hours after its end", day: "",
			now: time.Date(2026, time.March, 5, 2, 0, 0, 0, time.UTC), zone: time.UTC, want: false},
		{name: "the end of the day in the zone", day: "2026-03-04",
			now: time.Date(2026, time.March, 4, 23, 59, 0, 0, time.UTC), zone: east, want: true},
		{name: "two hours after the end of the day in the zone", day: "2026-03-04",
			now: time.Date(2026, time.March, 5, 0, 0, 0, 0, time.UTC), zone: east, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := onDay(t, "alpha", tt.day, tt.now, tt.zone, daily()...)

			require.Equal(t, tt.want, got.Partial, "expected whether the last hour or two are missing")
		})
	}
}

func TestTrends_Overview_refuses_a_day_there_is_none_to_show_of(t *testing.T) {
	tests := []struct {
		name, day, want string
	}{
		{name: "after today", day: "2026-03-06", want: `day must be now or a date up to today as 2006-01-02, got "2026-03-06"`},
		{name: "not in the calendar", day: "2026-02-30", want: `day must be now or a date up to today as 2006-01-02, got "2026-02-30"`},
		{name: "a word", day: "soon", want: `day must be now or a date up to today as 2006-01-02, got "soon"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := trend.New().Overview("", tt.day, fifth, time.UTC)

			require.ErrorContains(t, err, tt.want, "expected no such day")
		})
	}
}

func FuzzTrends_Overview_day(f *testing.F) {
	for _, day := range []string{"", "now", "2026-03-05", "2026-03-06", "2026-02-30", "soon", "0000-01-01"} {
		f.Add(day)
	}
	f.Fuzz(func(t *testing.T, day string) {
		got, err := trend.New().Overview("", day, fifth, time.UTC)

		requireDayOrRefusal(t, got, err)
	})
}

// requireDayOrRefusal fails unless a day up to today is shown, or it is refused
// as no day.
func requireDayOrRefusal(t *testing.T, got trend.Overview, err error) {
	t.Helper()
	if err != nil {
		require.ErrorContains(t, err, "day must be now or a date up to today", "expected no other refusal")
		return
	}
	shown, parsed := time.Parse(time.DateOnly, got.Day)
	require.NoError(t, parsed, "expected a day")
	require.False(t, shown.After(fifth), "expected no day after today, got %s", got.Day)
}
