package record_test

import (
	"strings"
	"testing"
	"time"

	"docket/internal/work/internal/record"

	"github.com/stretchr/testify/require"
)

// group is a record with the whole progress group but its "story times" line.
const group = "version: 1\n" +
	"standing: working\n" +
	"stories: 4\n" +
	"stories done: 1\n" +
	"last step: dk-9.2\n" +
	"started: 2026-12-26T07:00:00Z\n" +
	"timed to: 2026-12-26T10:00:00Z\n" +
	"worked: 7200\n" +
	"waited: 1500\n"

func TestParse_reads_the_progress_group(t *testing.T) {
	full := record.Progress{
		Stories: 4, StoriesDone: 1, LastStep: "dk-9.2",
		Started: time.Date(2026, 12, 26, 7, 0, 0, 0, time.UTC),
		TimedTo: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
		Worked:  7200, Waited: 1500,
	}
	noLastStep, noneDone, allDone, oneStory, noTime := full, full, full, full, full
	noLastStep.LastStep = ""
	noneDone.StoriesDone = 0
	allDone.StoriesDone = 4
	oneStory.Stories = 1
	noTime.Worked, noTime.Waited = 0, 0
	timed, timedZero := full, full
	timed.StoryTimes = []int{4200, 3000}
	timedZero.StoryTimes = []int{0}
	tests := []struct {
		name string
		old  string
		new  string
		want record.Progress
	}{
		{name: "the whole group", old: "", new: "", want: full},
		{name: "story times in the order of their line", old: "waited: 1500\n", new: "waited: 1500\nstory times: 4200 3000\n", want: timed},
		{name: "a story time of 0", old: "waited: 1500\n", new: "waited: 1500\nstory times: 0\n", want: timedZero},
		{name: "no last step line", old: "last step: dk-9.2\n", new: "", want: noLastStep},
		{name: "no story done", old: "stories done: 1", new: "stories done: 0", want: noneDone},
		{name: "every story done", old: "stories done: 1", new: "stories done: 4", want: allDone},
		{name: "one story", old: "stories: 4", new: "stories: 1", want: oneStory},
		{name: "no time worked or waited", old: "worked: 7200\nwaited: 1500\n", new: "worked: 0\nwaited: 0\n", want: noTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := strings.Replace(group, tt.old, tt.new, 1)

			got, err := record.Parse(text)

			require.NoError(t, err, "expected the record to parse")
			require.Equal(t, &tt.want, got.Progress, "expected the progress of %q", text)
		})
	}
}

func TestParse_reads_a_record_whose_progress_group_breaks_the_contract_as_one_without_it(t *testing.T) {
	tests := []struct {
		name string
		old  string
		new  string
	}{
		{name: "no line of the group", old: strings.TrimPrefix(group, "version: 1\nstanding: working\n"), new: ""},
		{name: "no stories line", old: "stories: 4\n", new: ""},
		{name: "no stories done line", old: "stories done: 1\n", new: ""},
		{name: "no started line", old: "started: 2026-12-26T07:00:00Z\n", new: ""},
		{name: "no timed to line", old: "timed to: 2026-12-26T10:00:00Z\n", new: ""},
		{name: "no worked line", old: "worked: 7200\n", new: ""},
		{name: "no waited line", old: "waited: 1500\n", new: ""},
		{name: "no stories", old: "stories: 4\nstories done: 1\n", new: "stories: 0\nstories done: 0\n"},
		{name: "stories not a number", old: "stories: 4", new: "stories: four"},
		{name: "more stories done than stories", old: "stories done: 1", new: "stories done: 5"},
		{name: "stories done below 0", old: "stories done: 1", new: "stories done: -1"},
		{name: "worked not a number", old: "worked: 7200", new: "worked: ten"},
		{name: "worked not whole", old: "worked: 7200", new: "worked: 1.5"},
		{name: "worked below 0", old: "worked: 7200", new: "worked: -1"},
		{name: "waited below 0", old: "waited: 1500", new: "waited: -5"},
		{name: "started not a time", old: "started: 2026-12-26T07:00:00Z", new: "started: yesterday"},
		{name: "started with a fraction of a second", old: "07:00:00Z", new: "07:00:00.5Z"},
		{name: "started with an offset", old: "07:00:00Z", new: "08:00:00+01:00"},
		{name: "timed to with a fraction of a second", old: "10:00:00Z", new: "10:00:00.5Z"},
		{name: "timed to with a zero offset", old: "10:00:00Z", new: "10:00:00+00:00"},
		{name: "story times with no value", old: "waited: 1500\n", new: "waited: 1500\nstory times:\n"},
		{name: "a story time below 0", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000 -1\n"},
		{name: "a story time not a number", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000 ten\n"},
		{name: "a story time not whole", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000 1.5\n"},
		{name: "two spaces between story times", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000  4200\n"},
		{name: "a comma between story times", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000,4200\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := strings.Replace(group, tt.old, tt.new, 1)

			got, err := record.Parse(text)

			require.NoError(t, err, "expected the record to parse")
			require.Nil(t, got.Progress, "expected no progress from %q", text)
		})
	}
}
