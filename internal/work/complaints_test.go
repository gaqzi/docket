package work_test

import (
	"testing"

	"docket/internal/work"

	"github.com/stretchr/testify/require"
)

// complainedOf is a record with one line of each kind of complaint.
func complainedOf() work.Located {
	return work.Located{Path: "/work/tides/dk-1", NoColon: []work.Line{{Number: 3, Text: "high"}},
		UnreadableProgress: []work.Line{{Number: 4, Text: "worked: long"}}, MissingProgress: []string{"stories"}}
}

func TestComplaints_New_gives_each_kind_in_turn_each_in_the_order_of_the_records(t *testing.T) {
	var c work.Complaints
	located := []work.Located{
		{Path: "/work/tides/dk-2", NoColon: []work.Line{{Number: 9, Text: "neap"}, {Number: 3, Text: "a \"spring\"\ttide"}},
			UnreadableProgress: []work.Line{{Number: 8, Text: "worked: long"}, {Number: 4, Text: "waited: x"}},
			MissingProgress:    []string{"stories", "started"}},
		{Path: "/work/moon/dk-1", NoColon: []work.Line{{Number: 5, Text: "full"}, {Number: 6, Text: "new"}},
			UnreadableProgress: []work.Line{{Number: 2, Text: "stories: two"}},
			MissingProgress:    []string{"worked"}},
	}

	lines, counts := c.New(located)

	require.Equal(t, []string{
		`work-status record /work/tides/dk-2 line 9 has no colon: "neap"` + "\n",
		`work-status record /work/tides/dk-2 line 3 has no colon: "a \"spring\"\ttide"` + "\n",
		`work-status record /work/moon/dk-1 line 5 has no colon: "full"` + "\n",
		`work-status record /work/moon/dk-1 line 6 has no colon: "new"` + "\n",
		`work-status record /work/tides/dk-2 line 8 has a progress value docket cannot read: "worked: long"` + "\n",
		`work-status record /work/tides/dk-2 line 4 has a progress value docket cannot read: "waited: x"` + "\n",
		`work-status record /work/moon/dk-1 line 2 has a progress value docket cannot read: "stories: two"` + "\n",
		`work-status record /work/tides/dk-2 has an incomplete progress group, missing "stories", "started"` + "\n",
		`work-status record /work/moon/dk-1 has an incomplete progress group, missing "worked"` + "\n",
	}, lines, "expected the lines by kind, then record")
	require.Equal(t, work.Counts{NoColon: 4, UnreadableProgress: 3, IncompleteProgress: 2}, counts, "expected the lines counted by kind")
}

func TestComplaints_New_says_nothing_of_records_with_nothing_to_complain_of(t *testing.T) {
	var c work.Complaints

	lines, counts := c.New([]work.Located{{Path: "/work/tides/dk-1"}})

	require.Empty(t, lines, "expected no line")
	require.Equal(t, work.Counts{}, counts, "expected every count 0")
}

func TestComplaints_New_says_nothing_it_said_at_an_earlier_call(t *testing.T) {
	var c work.Complaints
	c.New([]work.Located{complainedOf()})

	lines, counts := c.New([]work.Located{complainedOf()})

	require.Empty(t, lines, "expected no line again")
	require.Equal(t, work.Counts{}, counts, "expected every count 0")
}

func TestComplaints_New_says_each_complaint_once_of_a_record_it_is_given_twice(t *testing.T) {
	var c work.Complaints

	lines, counts := c.New([]work.Located{complainedOf(), complainedOf()})

	require.Equal(t, []string{
		`work-status record /work/tides/dk-1 line 3 has no colon: "high"` + "\n",
		`work-status record /work/tides/dk-1 line 4 has a progress value docket cannot read: "worked: long"` + "\n",
		`work-status record /work/tides/dk-1 has an incomplete progress group, missing "stories"` + "\n",
	}, lines, "expected each line once")
	require.Equal(t, work.Counts{NoColon: 1, UnreadableProgress: 1, IncompleteProgress: 1}, counts, "expected each counted once")
}

func TestComplaints_New_says_again_what_differs_from_what_it_said(t *testing.T) {
	line := work.Located{Path: "/work/tides/dk-1", NoColon: []work.Line{{Number: 3, Text: "high"}}}
	group := work.Located{Path: "/work/tides/dk-1", MissingProgress: []string{"stories"}}
	cases := []struct {
		name   string
		before work.Located
		now    work.Located
		want   string
	}{
		{"the same line in another file", line,
			work.Located{Path: "/work/tides/dk-2", NoColon: []work.Line{{Number: 3, Text: "high"}}},
			`work-status record /work/tides/dk-2 line 3 has no colon: "high"` + "\n"},
		{"the same text at another line number", line,
			work.Located{Path: "/work/tides/dk-1", NoColon: []work.Line{{Number: 4, Text: "high"}}},
			`work-status record /work/tides/dk-1 line 4 has no colon: "high"` + "\n"},
		{"another text at the same line number", line,
			work.Located{Path: "/work/tides/dk-1", NoColon: []work.Line{{Number: 3, Text: "low"}}},
			`work-status record /work/tides/dk-1 line 3 has no colon: "low"` + "\n"},
		{"a second line beside the one said", line,
			work.Located{Path: "/work/tides/dk-1", NoColon: []work.Line{{Number: 3, Text: "high"}, {Number: 5, Text: "low"}}},
			`work-status record /work/tides/dk-1 line 5 has no colon: "low"` + "\n"},
		{"the same missing keys in another file", group,
			work.Located{Path: "/work/tides/dk-2", MissingProgress: []string{"stories"}},
			`work-status record /work/tides/dk-2 has an incomplete progress group, missing "stories"` + "\n"},
		{"other missing keys in the same file", group,
			work.Located{Path: "/work/tides/dk-1", MissingProgress: []string{"started"}},
			`work-status record /work/tides/dk-1 has an incomplete progress group, missing "started"` + "\n"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var c work.Complaints
			c.New([]work.Located{tt.before})

			lines, _ := c.New([]work.Located{tt.now})

			require.Equal(t, []string{tt.want}, lines, "expected %s said", tt.name)
		})
	}
}

// The paths and keys hold NUL bytes, which no real one can, to show that each
// part of what is kept of a complaint is framed.
func TestComplaints_New_keeps_apart_two_complaints_whose_parts_run_together(t *testing.T) {
	cases := []struct {
		name          string
		first, second work.Located
	}{
		{"two lines, at the end of the path",
			work.Located{Path: "p\x003\x00x", NoColon: []work.Line{{Number: 4, Text: "y"}}},
			work.Located{Path: "p", NoColon: []work.Line{{Number: 3, Text: "x\x004\x00y"}}}},
		{"two groups, at the end of the path",
			work.Located{Path: "p\x00missing\x00a", MissingProgress: []string{"b"}},
			work.Located{Path: "p", MissingProgress: []string{"a\x00missing\x00b"}}},
		{"a line and a group",
			work.Located{Path: "p", NoColon: []work.Line{{Number: 3, Text: "x"}}},
			work.Located{Path: "p", MissingProgress: []string{"3\x00x"}}},
		{"one key and two",
			work.Located{Path: "p", MissingProgress: []string{"ab"}},
			work.Located{Path: "p", MissingProgress: []string{"a", "b"}}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var c work.Complaints
			c.New([]work.Located{tt.first})

			lines, _ := c.New([]work.Located{tt.second})

			require.Len(t, lines, 1, "expected the second complaint said too")
		})
	}
}

func TestComplaints_New_keeps_a_path_with_control_characters_on_one_line(t *testing.T) {
	var c work.Complaints

	lines, _ := c.New([]work.Located{{Path: "/work/a\nb\x1b", NoColon: []work.Line{{Number: 3, Text: "high"}},
		UnreadableProgress: []work.Line{{Number: 4, Text: "worked: long"}}, MissingProgress: []string{"stories"}}})

	require.Equal(t, []string{
		`work-status record /work/a\nb\x1b line 3 has no colon: "high"` + "\n",
		`work-status record /work/a\nb\x1b line 4 has a progress value docket cannot read: "worked: long"` + "\n",
		`work-status record /work/a\nb\x1b has an incomplete progress group, missing "stories"` + "\n",
	}, lines, "expected the path escaped in each line")
}
