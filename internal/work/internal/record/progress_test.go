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
		{name: "a last step with no value", old: "last step: dk-9.2", new: "last step:", want: noLastStep},
		{name: "a key on two lines, only the last readable", old: "worked: 7200\n", new: "worked: ten\nworked: 7200\n", want: full},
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
			want := record.Record{Standing: "working", Progress: &tt.want}
			require.Equal(t, want, got, "expected the progress and no unreadable line from %q", text)
		})
	}
}

func TestParse_returns_the_missing_lines_of_a_progress_group(t *testing.T) {
	lines := strings.TrimPrefix(group, "version: 1\nstanding: working\n")
	missing := func(keys ...string) record.Record {
		return record.Record{Standing: "working", MissingProgress: keys}
	}
	allSix := missing("stories", "stories done", "started", "timed to", "worked", "waited")
	tests := []struct {
		name string
		old  string
		new  string
		want record.Record
	}{
		{name: "no line of the group", old: lines, new: "", want: missing()},
		{name: "no stories line", old: "stories: 4\n", new: "", want: missing("stories")},
		{name: "no stories done line", old: "stories done: 1\n", new: "", want: missing("stories done")},
		{name: "no started line", old: "started: 2026-12-26T07:00:00Z\n", new: "", want: missing("started")},
		{name: "no timed to line", old: "timed to: 2026-12-26T10:00:00Z\n", new: "", want: missing("timed to")},
		{name: "no worked line", old: "worked: 7200\n", new: "", want: missing("worked")},
		{name: "no waited line", old: "waited: 1500\n", new: "", want: missing("waited")},
		{name: "only a stories line", old: lines, new: "stories: 4\n", want: missing("stories done", "started", "timed to", "worked", "waited")},
		{name: "only a last step line", old: lines, new: "last step: dk-9.2\n", want: allSix},
		{name: "only a story times line", old: lines, new: "story times: 3000\n", want: allSix},
		{
			name: "a timed to line with no colon", old: "timed to: 2026-12-26T10:00:00Z", new: "timed to 2026-12-26",
			want: record.Record{
				Standing: "working", MissingProgress: []string{"timed to"},
				NoColon: []record.Line{{Number: 7, Text: "timed to 2026-12-26"}},
			},
		},
		{
			name: "a bad value in a group with a line missing", old: "timed to: 2026-12-26T10:00:00Z\nworked: 7200", new: "worked: ten",
			want: record.Record{
				Standing: "working", MissingProgress: []string{"timed to"},
				UnreadableProgress: []record.Line{{Number: 7, Text: "worked: ten"}},
			},
		},
		{
			name: "a landed record with a line missing", old: "standing: working\nstories: 4\n", new: "standing: landed\n",
			want: record.Record{Standing: "landed", MissingProgress: []string{"stories"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := strings.Replace(group, tt.old, tt.new, 1)

			got, err := record.Parse(text)

			require.NoError(t, err, "expected the record to parse")
			require.Equal(t, tt.want, got, "expected no progress and the missing lines of %q", text)
		})
	}
}

func TestParse_returns_the_unreadable_values_of_a_progress_group_it_reads_none_from(t *testing.T) {
	tests := []struct {
		name string
		old  string
		new  string
		want []record.Line
	}{
		{name: "no stories, with 1 done", old: "stories: 4", new: "stories: 0", want: []record.Line{{Number: 3, Text: "stories: 0"}}},
		{name: "stories not a number, with 5 done", old: "stories: 4\nstories done: 1", new: "stories: four\nstories done: 5", want: []record.Line{{Number: 3, Text: "stories: four"}}},
		{name: "more stories done than stories", old: "stories done: 1", new: "stories done: 5", want: []record.Line{{Number: 4, Text: "stories done: 5"}}},
		{name: "stories done below 0", old: "stories done: 1", new: "stories done: -1", want: []record.Line{{Number: 4, Text: "stories done: -1"}}},
		{name: "worked not a number", old: "worked: 7200", new: "worked: ten", want: []record.Line{{Number: 8, Text: "worked: ten"}}},
		{name: "worked not whole", old: "worked: 7200", new: "worked: 1.5", want: []record.Line{{Number: 8, Text: "worked: 1.5"}}},
		{name: "worked below 0", old: "worked: 7200", new: "worked: -1", want: []record.Line{{Number: 8, Text: "worked: -1"}}},
		{name: "worked with no value", old: "worked: 7200", new: "worked:", want: []record.Line{{Number: 8, Text: "worked:"}}},
		{name: "waited below 0", old: "waited: 1500", new: "waited: -5", want: []record.Line{{Number: 9, Text: "waited: -5"}}},
		{name: "started not a time", old: "started: 2026-12-26T07:00:00Z", new: "started: yesterday", want: []record.Line{{Number: 6, Text: "started: yesterday"}}},
		{name: "started with a fraction of a second", old: "07:00:00Z", new: "07:00:00.5Z", want: []record.Line{{Number: 6, Text: "started: 2026-12-26T07:00:00.5Z"}}},
		{name: "started with an offset", old: "07:00:00Z", new: "08:00:00+01:00", want: []record.Line{{Number: 6, Text: "started: 2026-12-26T08:00:00+01:00"}}},
		{name: "timed to with a fraction of a second", old: "10:00:00Z", new: "10:00:00.5Z", want: []record.Line{{Number: 7, Text: "timed to: 2026-12-26T10:00:00.5Z"}}},
		{name: "timed to with a zero offset", old: "10:00:00Z", new: "10:00:00+00:00", want: []record.Line{{Number: 7, Text: "timed to: 2026-12-26T10:00:00+00:00"}}},
		{name: "story times with no value", old: "waited: 1500\n", new: "waited: 1500\nstory times:\n", want: []record.Line{{Number: 10, Text: "story times:"}}},
		{name: "a story time below 0", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000 -1\n", want: []record.Line{{Number: 10, Text: "story times: 3000 -1"}}},
		{name: "a story time not a number", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000 ten\n", want: []record.Line{{Number: 10, Text: "story times: 3000 ten"}}},
		{name: "a story time not whole", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000 1.5\n", want: []record.Line{{Number: 10, Text: "story times: 3000 1.5"}}},
		{name: "two spaces between story times", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000  4200\n", want: []record.Line{{Number: 10, Text: "story times: 3000  4200"}}},
		{name: "a comma between story times", old: "waited: 1500\n", new: "waited: 1500\nstory times: 3000,4200\n", want: []record.Line{{Number: 10, Text: "story times: 3000,4200"}}},
		{name: "a line with space around its key and value", old: "worked: 7200", new: "\t worked :  ten ", want: []record.Line{{Number: 8, Text: "\t worked :  ten "}}},
		{name: "two bad values, in the order of their lines", old: "worked: 7200\nwaited: 1500", new: "waited: -5\nworked: ten", want: []record.Line{{Number: 8, Text: "waited: -5"}, {Number: 9, Text: "worked: ten"}}},
		{name: "more stories done than stories, above a bad value", old: "stories done: 1\nlast step: dk-9.2\nstarted: 2026-12-26T07:00:00Z", new: "stories done: 5\nlast step: dk-9.2\nstarted: yesterday", want: []record.Line{{Number: 4, Text: "stories done: 5"}, {Number: 6, Text: "started: yesterday"}}},
		{name: "a key on two lines, only the last unreadable", old: "worked: 7200\n", new: "worked: 7200\nworked: ten\n", want: []record.Line{{Number: 9, Text: "worked: ten"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := strings.Replace(group, tt.old, tt.new, 1)

			got, err := record.Parse(text)

			require.NoError(t, err, "expected the record to parse")
			want := record.Record{Standing: "working", UnreadableProgress: tt.want}
			require.Equal(t, want, got, "expected no progress and the unreadable lines of %q", text)
		})
	}
}

func TestParse_returns_an_unreadable_progress_value_whatever_the_standing(t *testing.T) {
	text := strings.NewReplacer("standing: working", "standing: done", "worked: 7200", "worked: ten").Replace(group)

	got, err := record.Parse(text)

	require.NoError(t, err, "expected the record to parse")
	want := record.Record{Standing: "done", UnreadableProgress: []record.Line{{Number: 8, Text: "worked: ten"}}}
	require.Equal(t, want, got, "expected the unreadable line of a done record")
}
