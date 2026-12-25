package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

func TestNextFile_names_each_row_by_what_the_new_file_needs_of_it(t *testing.T) {
	t.Parallel()
	runNamedCases(t, []namedCase{
		{name: "the rows of an answer not picked up are applied, and are repeats when they carry a change id",
			lines: []log.Line{changed(asked(1, "s1", "c1"), "k1"), changed(answered(2, "c1", "8080"), "k2"), changed(sent(3, "s1", "b1"), "k3")},
			apply: []int{1, 2, 3}, repeats: []int{1, 2, 3}, same: []string{"s1"}},
		{name: "the rows of a picked up answer are only repeats",
			lines: []log.Line{changed(asked(1, "s1", "c1"), "k1"), changed(later(2, "c1"), "k2"), changed(undone(3, "c1"), "k3"),
				changed(answered(4, "c1", "8080"), "k4"), changed(sent(5, "s1", "b1"), "k5"), claimed(6, "s1", "b1")},
			repeats: []int{1, 2, 3, 4, 5}},
		{name: "a withdrawal of a call nothing needs is only a repeat",
			lines:   []log.Line{asked(1, "s1", "c1"), changed(withdrawn(2, "s1", `["c1"]`), "k1")},
			repeats: []int{2}},
		{name: "rows with no change id that nothing needs are in neither list",
			lines: []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), claimed(4, "s1", "b1")}},
		{name: "the first line of the file is never named",
			lines: []log.Line{startedAt41(lastIDs)}},
		{name: "a report not reviewed is applied and is a repeat, a reviewed one only a repeat",
			lines:   []log.Line{changed(reportFiled(1, "r1"), "k1"), changed(reportFiled(2, "r2"), "k2")},
			outside: outside{reviewed: []string{"r1"}},
			apply:   []int{2}, repeats: []int{1, 2}},
		{name: "the last status of each unit the Work tab lists is applied, of no other",
			lines: []log.Line{status(1, "dk-1", "working"), status(2, "dk-2", "working"), status(3, "dk-1", "blocked"), status(4, "dk-2", "landed"),
				line(5, "docket", board.ActionStatus, `{"unit":"dk-1","project":"/work/docs","standing":"working"}`)},
			outside: outside{shown: [][2]string{{"/work/shop", "dk-1"}}},
			apply:   []int{3}},
		{name: "an opened file is in neither list",
			lines: []log.Line{line(1, "p1", board.ActionFileOpened, `{"path":"/work/shop/a.go"}`)}},
		{name: "a set priority is only a repeat",
			lines:   []log.Line{changed(prioritized(1), "k1")},
			repeats: []int{1}},
		{name: "the lines about notifications are not applied, and are repeats when they carry a change id",
			lines: []log.Line{
				line(1, "docket", board.ActionKeys, `{"private":"abc"}`),
				changed(line(2, "p1", board.ActionNotifyOn, `{"host":"docket","endpoint":"https://push.example/a","p256dh":"p","auth":"a"}`), "k1"),
				changed(line(3, "p1", board.ActionNotifyOff, `{"endpoint":"https://push.example/a"}`), "k2"),
				line(4, "docket", board.ActionForgotten, `{"endpoint":"https://push.example/a"}`),
			},
			repeats: []int{2, 3}},
	})
}

func TestNextFile_keeps_a_row_of_an_older_file_under_its_name_only_while_it_is_needed(t *testing.T) {
	t.Parallel()
	older := func(l log.Line) log.Row { return log.Row{File: olderName, Line: l} }
	earlier := func(l log.Line) log.Row { return log.Row{File: earlierName, Line: l} }
	cases := []struct {
		name    string
		applied []log.Row
		lines   []log.Line
		outside outside
		apply   []log.Rows
		repeats []log.Rows
	}{
		{name: "a report still not reviewed stays in its file and is no repeat",
			applied: []log.Row{older(changed(reportFiled(9, "r1"), "k1"))},
			lines:   []log.Line{startedAt41("")},
			apply:   []log.Rows{{File: olderName, Seqs: []int{9}}}},
		{name: "a report reviewed since is dropped",
			applied: []log.Row{older(changed(reportFiled(9, "r1"), "k1"))},
			lines:   []log.Line{startedAt41("")},
			outside: outside{reviewed: []string{"r1"}}},
		{name: "the rows of two files and of this one are listed by file, the oldest first",
			applied: []log.Row{older(reportFiled(9, "r1")), earlier(reportFiled(20, "r2"))},
			lines:   []log.Line{startedAt41(""), reportFiled(42, "r3")},
			apply:   []log.Rows{{File: olderName, Seqs: []int{9}}, {File: earlierName, Seqs: []int{20}}, {File: closingName, Seqs: []int{42}}}},
		{name: "a status with a later row in this file gives way to it",
			applied: []log.Row{older(status(9, "dk-1", "working"))},
			lines:   []log.Line{startedAt41(""), status(42, "dk-1", "blocked")},
			outside: outside{shown: [][2]string{{"/work/shop", "dk-1"}}},
			apply:   []log.Rows{{File: closingName, Seqs: []int{42}}}},
		{name: "an answer picked up in this file drops the rows of the older one",
			applied: []log.Row{older(asked(7, "s1", "c1")), older(answered(8, "c1", "8080")), older(sent(9, "s1", "b1"))},
			lines:   []log.Line{startedAt41(""), claimed(42, "s1", "b1")}},
		{name: "a start nobody has reported in from is dropped with its file's turn over",
			applied: []log.Row{older(opened(9, "p1", "dk-1"))},
			lines:   []log.Line{startedAt41("")}},
		{name: "the row that began the idle run of a running session stays in its file",
			applied: []log.Row{older(said(9, "s1", `{"status":"idle"}`))},
			lines:   []log.Line{startedAt41(""), said(42, "s1", `{"status":"idle","lastMessage":"Done"}`)},
			outside: outside{runs: []string{"s1"}},
			apply:   []log.Rows{{File: olderName, Seqs: []int{9}}, {File: closingName, Seqs: []int{42}}}},
		{name: "a land under way keeps its successor's tab from an older file",
			applied: []log.Row{older(opened(1, "p1", "dk-1")), older(linked(2, "s1", "dk-1")), older(requested(3, "s1")), older(typed(4, "s1")),
				older(complete(5, "s1", "go on")), older(opening(6, "s1", "dk-2")), older(opened(7, "s1", "dk-2"))},
			lines: []log.Line{startedAt41("")},
			apply: []log.Rows{{File: olderName, Seqs: []int{1, 2, 3, 4, 5, 6, 7}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, whole, replayed := nextFile(t, board.Closing{Name: closingName, Applied: c.applied, Lines: c.lines}, c.outside)

			require.Equal(t, named{c.apply, c.repeats}, named{got.Apply, got.Repeats}, "expected these rows to apply and as repeats")
			require.Equal(t, whole.Landings(), replayed.Landings(), "expected the named rows to give the lands of the file")
		})
	}
}

// A call is named whole, and a removal that left cards of it unsettled, or a
// mark the session has since cleared, names what shows the session as it was.
func TestNextFile_names_what_a_named_call_takes_to_show_its_session(t *testing.T) {
	t.Parallel()
	one := []string{"s1"}
	runNamedCases(t, []namedCase{
		{name: "an end of a session an answer keeps on the board is applied, the last one only",
			lines: []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), ended(4, "s1"), ended(5, "s1")},
			apply: []int{1, 2, 3, 5}, same: one},
		{name: "a removal of a session an answer keeps on the board is applied",
			lines: []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), removed(4, "s1")},
			apply: []int{1, 2, 3, 4}, same: one},
		{name: "an end the session has asked after is not applied for a session not in use",
			lines: []log.Line{asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), ended(4, "s1"),
				asked(5, "s1", "c2"), withdrawn(6, "s1", `["c2"]`)},
			apply: []int{1, 2, 3}, same: one},
		{name: "a removal that withdrew a card of the call names the call asked after it",
			lines: []log.Line{asked(1, "s1", "c1", "c2"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), removed(4, "s1"),
				asked(5, "s1", "c3"), withdrawn(6, "s1", `["c3"]`)},
			apply: []int{1, 2, 3, 4, 5, 6}, same: one},
		{name: "a removal that left a card unsettled names that card's call",
			lines: []log.Line{asked(1, "s1", "c1", "c2"), asked(2, "s1", "c3"), answered(3, "c1", "8080"), sent(4, "s1", "b1"),
				removedCards(5, "s1", `["c2"]`), answered(6, "c3", "8080"), sent(7, "s1", "b2"), claimed(8, "s1", "b2")},
			apply: []int{1, 2, 3, 4, 5, 6, 7, 8}, same: one},
		{name: "a removal of a session in use that left a card unsettled names that card's call",
			lines: []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), asked(3, "s1", "c1"), removedCards(4, "s1", `[]`),
				answered(5, "c1", "8080"), sent(6, "s1", "b1"), claimed(7, "s1", "b1")},
			outside: outside{runs: one},
			apply:   []int{1, 2, 3, 4, 5, 6, 7}, same: one},
		{name: "an end the session in use has asked after names that call",
			lines: []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), ended(3, "s1"),
				asked(4, "s1", "c1"), answered(5, "c1", "8080"), sent(6, "s1", "b1"), claimed(7, "s1", "b1")},
			outside: outside{runs: one},
			apply:   []int{1, 2, 3, 4, 5, 6, 7}, same: one},
		{name: "a removal the session in use has asked after names that call",
			lines: []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), removed(3, "s1"),
				asked(4, "s1", "c1"), withdrawn(5, "s1", `["c1"]`)},
			outside: outside{runs: one},
			apply:   []int{1, 2, 3, 4, 5}, same: one},
		{name: "a close the session in use has asked after names that call",
			lines: []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), requested(3, "s1"), typed(4, "s1"), complete(5, "s1", ""),
				closedByDocket(6, "s1"), asked(7, "s1", "c1"), withdrawn(8, "s1", `["c1"]`)},
			outside: outside{runs: one},
			apply:   []int{1, 2, 3, 4, 5, 6, 7, 8}, same: one},
	})
}
