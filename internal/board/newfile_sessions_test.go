package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

func TestNextFile_names_the_rows_of_a_session_docket_started_while_it_is_in_use(t *testing.T) {
	t.Parallel()
	one := []string{"s1"}
	runs := outside{runs: one}
	// tab is the start of s1's tab and its report, then the lines that follow.
	tab := func(after ...log.Line) []log.Line {
		return append([]log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1")}, after...)
	}
	runNamedCases(t, []namedCase{
		{name: "a session a file names is in use",
			lines: tab(), outside: runs, apply: []int{1, 2}, same: one},
		{name: "a session no file names is not",
			lines: tab()},
		{name: "an ended session is not, though a file names it, and its end is named",
			lines: tab(ended(3, "s1")), outside: runs, apply: []int{3}},
		{name: "a session that reports in again after its end is",
			lines: tab(ended(3, "s1"), linked(4, "s1", "dk-1")), outside: runs, apply: []int{1, 2, 3, 4}, same: one},
		{name: "a session docket did not start has none of these rows but its end",
			lines:   []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), turnedOff(3, "s1"), ended(4, "s1")},
			outside: runs, apply: []int{4}},
		{name: "turning docket off in a session in use is applied",
			lines: tab(turnedOff(3, "s1")), outside: runs, apply: []int{1, 2, 3}, same: one},
		{name: "every tab a session in use reported in from is applied",
			lines:   tab(opened(3, "p1", "dk-2"), linked(4, "s1", "dk-2")),
			outside: runs, apply: []int{1, 2, 3, 4}, same: one},
		{name: "a session being landed is in use though no file names it",
			lines: tab(requested(3, "s1"), typed(4, "s1")), apply: []int{1, 2, 3, 4}, same: one},
		{name: "a land docket is still typing keeps its session in use",
			lines: tab(requested(3, "s1")), outside: outside{landing: one}, apply: []int{1, 2, 3}, same: one},
		{name: "a land that was asked for and is no longer being typed does not",
			lines: tab(requested(3, "s1"))},
		{name: "a session landed with nothing to hand over is not in use once no file names it",
			lines: tab(requested(3, "s1"), typed(4, "s1"), complete(5, "s1", ""))},
		{name: "a session that reports in again after it landed keeps its land",
			lines:   tab(requested(3, "s1"), typed(4, "s1"), complete(5, "s1", ""), ended(6, "s1"), linked(7, "s1", "dk-1")),
			outside: runs, apply: []int{1, 2, 3, 4, 5, 6, 7}, same: one},
		{name: "a removal while the land was typed keeps the land from starting",
			lines:   tab(requested(3, "s1"), removed(4, "s1"), typed(5, "s1")),
			outside: runs, apply: []int{1, 2, 3, 4, 5}, same: one},
		{name: "an end while the land was typed keeps the land from starting",
			lines:   tab(requested(3, "s1"), ended(4, "s1"), typed(5, "s1"), linked(6, "s1", "dk-1")),
			outside: runs, apply: []int{1, 2, 3, 4, 5, 6}, same: one},
		{name: "a land that failed leaves the note of the one called off before it",
			lines: tab(requested(3, "s1"), typed(4, "s1"), asked(5, "s1", "c1"), calledOff(6, "s1", "c1"), withdrawn(7, "s1", `["c1"]`),
				requested(8, "s1"), plain(9, "s1", board.ActionLandFailed)),
			outside: runs, apply: []int{1, 2, 3, 4, 6, 8, 9}, same: one},
		{name: "the call of the first card posted since a land under way is applied",
			lines: tab(requested(3, "s1"), typed(4, "s1"), asked(5, "s1", "c1"), withdrawn(6, "s1", `["c1"]`),
				asked(7, "s1", "c2"), withdrawn(8, "s1", `["c2"]`)),
			outside: runs, apply: []int{1, 2, 3, 4, 5, 6}, same: one},
		{name: "a close the page asked for is applied for the session it names, and is a repeat",
			lines: tab(requested(3, "s1"), typed(4, "s1"), complete(5, "s1", ""), changed(closedByPage(6, "s1"), "k1"),
				ended(7, "s1"), linked(8, "s1", "dk-1")),
			outside: runs, apply: []int{1, 2, 3, 4, 5, 6, 7, 8}, repeats: []int{6}, same: one},
		{name: "a successor in use has its start, which is logged under its predecessor",
			lines: tab(requested(3, "s1"), typed(4, "s1"), complete(5, "s1", "go on"), opening(6, "s1", "dk-2"), opened(7, "s1", "dk-2"),
				closedByDocket(8, "s1"), replacedBy(9, "s1", "dk-2"), ended(10, "s1"), linked(11, "s2", "dk-2")),
			outside: outside{runs: []string{"s2"}}, apply: []int{7, 11}, same: []string{"s2"}},
		{name: "a start nobody has reported in from is applied while its row is in this file",
			lines: []log.Line{opened(1, "p1", "dk-1")}, apply: []int{1}},
		{name: "turning docket off before the session first reported in from a tab is applied",
			lines:   []log.Line{turnedOff(1, "s3"), opened(2, "p1", "dk-1"), linked(3, "s3", "dk-1")},
			outside: outside{runs: []string{"s3"}}, apply: []int{1, 2, 3}, same: []string{"s3"}},
		{name: "a removal before the first report names the call that put the session on the board",
			lines: []log.Line{asked(1, "s3", "c1"), withdrawn(2, "s3", `["c1"]`), removed(3, "s3"),
				opened(4, "p1", "dk-1"), linked(5, "s3", "dk-1")},
			outside: outside{runs: []string{"s3"}}, apply: []int{1, 2, 3, 4, 5}, same: []string{"s3"}},
		{name: "an end before the first report names that call",
			lines: []log.Line{asked(1, "s3", "c1"), withdrawn(2, "s3", `["c1"]`), ended(3, "s3"),
				opened(4, "p1", "dk-1"), linked(5, "s3", "dk-1")},
			outside: outside{runs: []string{"s3"}}, apply: []int{1, 2, 3, 4, 5}, same: []string{"s3"}},
		{name: "a close before the first report names that call",
			lines: []log.Line{asked(1, "s3", "c1"), withdrawn(2, "s3", `["c1"]`), closedByPage(3, "s3"),
				opened(4, "p1", "dk-1"), linked(5, "s3", "dk-1")},
			outside: outside{runs: []string{"s3"}}, apply: []int{1, 2, 3, 4, 5}, same: []string{"s3"}},
		{name: "a landed session the page closed with no end is not in use, though a file names it, and its close is named",
			lines:   tab(requested(3, "s1"), typed(4, "s1"), complete(5, "s1", ""), closedByPage(6, "s1")),
			outside: runs, apply: []int{6}},
		{name: "the last name of a session in use is applied, and no earlier one",
			lines:   tab(called(3, "s1", "Plan"), called(4, "s1", "Fix fonts")),
			outside: runs, apply: []int{1, 2, 4}, same: one},
		{name: "the name of a session being landed that no file names is applied",
			lines: tab(requested(3, "s1"), typed(4, "s1"), called(5, "s1", "Fix fonts")), apply: []int{1, 2, 3, 4, 5}, same: one},
	})
}

// docket goes on with a restart after the session has ended, once its hand-off
// is complete.
func TestNextFile_names_the_rows_of_an_ended_session_only_while_docket_restarts_it(t *testing.T) {
	t.Parallel()
	one := []string{"s1"}
	// handedOver is a land of s1 with a complete hand-off, then the lines that
	// follow. The page's start of its tab carries a change id.
	handedOver := func(after ...log.Line) []log.Line {
		return append([]log.Line{changed(opened(1, "p1", "dk-1"), "k1"), linked(2, "s1", "dk-1"), requested(3, "s1"), typed(4, "s1"),
			complete(5, "s1", "go on"), ended(6, "s1")}, after...)
	}
	successor := []log.Line{opening(7, "s1", "dk-2"), opened(8, "s1", "dk-2"), closedByDocket(9, "s1")}
	runNamedCases(t, []namedCase{
		{name: "with the hand-off complete",
			lines: handedOver(), apply: []int{1, 2, 3, 4, 5, 6}, repeats: []int{1}, same: one},
		{name: "with the successor's tab asked for",
			lines: handedOver(successor[:1]...), apply: []int{1, 2, 3, 4, 5, 6, 7}, repeats: []int{1}, same: one},
		{name: "with the successor's tab open",
			lines: handedOver(successor[:2]...), apply: []int{1, 2, 3, 4, 5, 6, 7, 8}, repeats: []int{1}, same: one},
		{name: "with its own tab closed",
			lines: handedOver(successor...), apply: []int{1, 2, 3, 4, 5, 6, 7, 8, 9}, repeats: []int{1}, same: one},
		{name: "not once it is replaced, which leaves the successor's start",
			lines: handedOver(append(successor[:3:3], replacedBy(10, "s1", "dk-2"))...), apply: []int{8}, repeats: []int{1}},
		{name: "not once the restart has failed",
			lines:   handedOver(successor[0], line(8, "s1", board.ActionRestartFailed, `{"error":"no tab"}`)),
			repeats: []int{1}},
		{name: "not when its end stopped the land, with no finished hand-off",
			lines: []log.Line{changed(opened(1, "p1", "dk-1"), "k1"), linked(2, "s1", "dk-1"), requested(3, "s1"), typed(4, "s1"),
				ended(5, "s1")},
			repeats: []int{1}},
	})
}

// The session's start and report are not named, so only its close can show that
// it has ended.
func TestNextFile_names_the_close_of_a_session_an_answer_keeps_on_the_board(t *testing.T) {
	t.Parallel()
	// landed is a session with an answer not picked up that has landed, then the
	// lines that follow.
	landed := func(after ...log.Line) []log.Line {
		return append([]log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), asked(3, "s1", "c1"), answered(4, "c1", "8080"),
			sent(5, "s1", "b1"), requested(6, "s1"), typed(7, "s1"), complete(8, "s1", "")}, after...)
	}
	cases := []struct {
		name  string
		lines []log.Line
		apply []int
		// ended is how the file shows s1, restarted how the named rows do.
		ended, restarted bool
	}{
		{"a close the page asked for", landed(closedByPage(9, "s1")), []int{3, 4, 5, 9}, true, true},
		{"a close docket made", landed(closedByDocket(9, "s1")), []int{3, 4, 5, 9}, true, true},
		{"the last of two closes", landed(closedByDocket(9, "s1"), linked(10, "s1", "dk-1"), requested(11, "s1"), typed(12, "s1"),
			complete(13, "s1", ""), closedByDocket(14, "s1")), []int{3, 4, 5, 14}, true, true},
		{"an end after the close in its place", landed(closedByDocket(9, "s1"), ended(10, "s1")), []int{3, 4, 5, 10}, true, true},
		{"no close the session has asked after", landed(closedByDocket(9, "s1"), asked(10, "s1", "c2"), withdrawn(11, "s1", `["c2"]`)),
			[]int{3, 4, 5}, false, false},
		// The replacement is not named, so the close shows the session ended.
		{"the close of a session docket replaced", landed(closedByDocket(9, "s1"), replacedBy(10, "s1", "dk-2")),
			[]int{3, 4, 5, 9}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, whole, replayed := nextFile(t, board.Closing{Name: closingName, Lines: c.lines}, outside{})

			require.Equal(t, rowsOf(closingName, c.apply), got.Apply, "expected these rows to apply")
			require.Equal(t, []bool{c.ended, c.restarted},
				[]bool{heldOf(whole, []string{"s1"})["s1"].stack.Ended, heldOf(replayed, []string{"s1"})["s1"].stack.Ended},
				"expected the file, then the named rows, to show s1 ended or not")
		})
	}
}

func TestNextFile_names_the_state_of_a_running_session(t *testing.T) {
	t.Parallel()
	const (
		busy      = `{"status":"busy","project":"/work/shop"}`
		busyText  = `{"status":"busy","lastMessage":"Running","project":"/work/shop"}`
		busySame  = `{"status":"busy","sameMessage":true,"project":"/work/shop"}`
		waitSame  = `{"status":"waiting","waitingFor":"input needed","sameMessage":true,"project":"/work/shop"}`
		idle      = `{"status":"idle","project":"/work/shop"}`
		idleText  = `{"status":"idle","lastMessage":"Done","project":"/work/shop"}`
		idleOther = `{"status":"idle","lastMessage":"Done again","project":"/work/shop"}`
		idleSame  = `{"status":"idle","sameMessage":true,"project":"/work/shop"}`

		busyAsked    = `{"status":"busy","lastMessage":"A","lastPrompt":"P1","format":"prompt"}`
		busyNewAsk   = `{"status":"busy","sameMessage":true,"lastPrompt":"P2","format":"prompt"}`
		busyNewReply = `{"status":"busy","lastMessage":"B","samePrompt":true,"format":"prompt"}`
		waitKeeps    = `{"status":"waiting","waitingFor":"input needed","sameMessage":true,"samePrompt":true,"format":"prompt"}`
		idleAsked    = `{"status":"idle","lastMessage":"A","lastPrompt":"P1","format":"prompt"}`
		idleKeptAsk  = `{"status":"idle","lastMessage":"B","samePrompt":true,"format":"prompt"}`
		idleWhole    = `{"status":"idle","lastMessage":"B","lastPrompt":"P2","format":"prompt"}`
	)
	one := []string{"s1"}
	runs := outside{runs: one}
	runNamedCases(t, []namedCase{
		{name: "the row of the state held",
			lines:   []log.Line{said(1, "s1", `{"status":"busy"}`), said(2, "s1", `{"status":"idle","lastMessage":"Done"}`)},
			outside: runs, apply: []int{2}, same: one},
		{name: "a held row that keeps a message, and the row that holds the message",
			lines: []log.Line{said(1, "s1", `{"status":"busy","lastMessage":"Running the migration"}`),
				said(2, "s1", `{"status":"waiting","waitingFor":"permission prompt","sameMessage":true}`),
				said(3, "s1", `{"status":"busy","sameMessage":true}`)},
			outside: runs, apply: []int{1, 3}, same: one},
		{name: "none for a session no file names",
			lines: []log.Line{said(1, "s1", `{"status":"idle"}`)}},
		{name: "the end, and no state, of a session that has ended",
			lines: []log.Line{said(1, "s1", `{"status":"idle"}`), ended(2, "s1")}, outside: runs, apply: []int{2}},
		{name: "the row that began a run of idle states, and the row of the state held",
			lines:   timed(said(1, "s1", idleText), said(2, "s1", idleOther)),
			outside: runs, apply: []int{1, 2}, same: one},
		{name: "a run begun by a row that keeps a message, and the row that holds the message",
			lines:   timed(said(1, "s1", busyText), said(2, "s1", idleSame), said(3, "s1", idleOther)),
			outside: runs, apply: []int{1, 2, 3}, same: one},
		{name: "a run begun by the row held, and the row that changed the state before it",
			lines:   timed(said(1, "s1", idleText), said(2, "s1", busySame), said(3, "s1", waitSame), said(4, "s1", idleSame)),
			outside: runs, apply: []int{1, 3, 4}, same: one},
		{name: "a run whose message is held by a row older than the one that changed the state before it",
			lines:   timed(said(1, "s1", busyText), said(2, "s1", waitSame), said(3, "s1", idleSame), said(4, "s1", idleOther)),
			outside: runs, apply: []int{1, 2, 3, 4}, same: one},
		{name: "docket turned off after the state held",
			lines:   timed(said(1, "s1", idle), turnedOff(2, "s1")),
			outside: runs, apply: []int{1, 2}, shown: one},
		{name: "docket turned off before a run begun by a row that keeps a message",
			lines:   timed(said(1, "s1", idleText), turnedOff(2, "s1"), said(3, "s1", idleSame)),
			outside: runs, apply: []int{1, 2, 3}, shown: one},
		{name: "not docket turned off before a run begun by a whole row",
			lines:   timed(said(1, "s1", idle), turnedOff(2, "s1"), said(3, "s1", idle)),
			outside: runs, apply: []int{3}, shown: one},
		{name: "the end of a session idle again after it",
			lines:   timed(asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), ended(3, "s1"), said(4, "s1", idle)),
			outside: runs, apply: []int{3, 4}, shown: one},
		{name: "not an end the session has asked after",
			lines: timed(asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), ended(3, "s1"), asked(4, "s1", "c2"),
				withdrawn(5, "s1", `["c2"]`), said(6, "s1", idle)),
			outside: runs, apply: []int{6}, shown: one},
		{name: "not the end of a session no file names",
			lines: timed(asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), ended(3, "s1"), said(4, "s1", idle))},
		{name: "the removal of a session that has said nothing since",
			lines:   timed(said(1, "s1", idle), removed(2, "s1")),
			outside: runs, apply: []int{2}, shown: one},
		{name: "the removal of a session idle again after it",
			lines:   timed(asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), removed(3, "s1"), said(4, "s1", idle)),
			outside: runs, apply: []int{3, 4}, shown: one},
		{name: "not a removal the session has asked after",
			lines: timed(said(1, "s1", busy), removed(2, "s1"), asked(3, "s1", "c1"), withdrawn(4, "s1", `["c1"]`),
				said(5, "s1", idle)),
			outside: runs, apply: []int{5}, shown: one},
		{name: "not the removal of a session no file names",
			lines: timed(said(1, "s1", idle), removed(2, "s1"))},
		{name: "a busy state whose message and prompt are in different rows",
			lines:   timed(said(1, "s1", busyAsked), said(2, "s1", busyNewReply)),
			outside: runs, apply: []int{1, 2}, same: one},
		{name: "a waiting state that keeps a message and a prompt from different rows",
			lines:   timed(said(1, "s1", busyAsked), said(2, "s1", busyNewAsk), said(3, "s1", waitKeeps)),
			outside: runs, apply: []int{1, 2, 3}, same: one},
		{name: "a row named for its prompt, and the row whose message it keeps",
			lines:   timed(said(1, "s1", busyAsked), said(2, "s1", busyNewAsk), said(3, "s1", idleKeptAsk)),
			outside: runs, apply: []int{1, 2, 3}, same: one},
		{name: "an idle state with both messages whole, alone",
			lines:   timed(said(1, "s1", busyAsked), said(2, "s1", busyNewAsk), said(3, "s1", idleWhole)),
			outside: runs, apply: []int{3}, same: one},
		{name: "a run begun by a row that keeps only its prompt, and the row that changed the state before it",
			lines:   timed(said(1, "s1", idleAsked), said(2, "s1", busyNewReply), said(3, "s1", idleKeptAsk), said(4, "s1", idleWhole)),
			outside: runs, apply: []int{1, 2, 3, 4}, same: one},
		{name: "the last name of a running session that has said nothing, and no earlier one",
			lines:   timed(called(1, "s1", "Plan"), called(2, "s1", "Fix fonts")),
			outside: runs, apply: []int{2}, same: one},
		{name: "none for the name of a session no file names and no other row is named of",
			lines: timed(said(1, "s1", idle), called(2, "s1", "Fix fonts"))},
		{name: "the name of a session no file names, beside its call",
			lines: timed(asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), called(4, "s1", "Fix fonts")),
			apply: []int{1, 2, 3, 4}, same: one},
		{name: "the name of a removed session no file names, beside its removal",
			lines: timed(asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"), removed(4, "s1"),
				called(5, "s1", "Fix fonts")),
			apply: []int{1, 2, 3, 4, 5}, same: one},
	})
}

// A resumed session has said nothing until its first prompt, so a new file can
// start before it does.
func TestNextFile_names_the_end_of_a_running_session_that_is_idle_only_after_the_new_file(t *testing.T) {
	t.Parallel()
	lines := timed(said(1, "s1", `{"status":"idle","project":"/work/shop"}`), ended(2, "s1"))
	idle := timed(said(3, "s1", `{"status":"idle","project":"/work/shop"}`))[0]

	_, whole, replayed := nextFile(t, board.Closing{Name: closingName, Lines: lines}, outside{runs: []string{"s1"}})
	require.NoError(t, whole.Apply(idle), "expected the idle state to apply to the file's state")
	require.NoError(t, replayed.Apply(idle), "expected the idle state to apply to the named rows' state")

	type flag struct {
		ended     bool
		idleSince int64
	}
	flagOf := func(s *board.State) flag {
		stack := heldOf(s, []string{"s1"})["s1"].stack
		return flag{stack.Ended, stack.IdleSince}
	}
	want := flag{true, minute(3).UnixMilli()}
	require.Equal(t, []flag{want, want}, []flag{flagOf(whole), flagOf(replayed)},
		"expected the file, then the named rows, to show s1 ended and idle")
}

// A tab's start and land are not named, so the close and the state alone are to
// show the session ended and idle.
func TestNextFile_names_the_close_of_a_running_session_idle_after_it(t *testing.T) {
	t.Parallel()
	lines := timed(opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), requested(3, "s1"), typed(4, "s1"), complete(5, "s1", ""),
		closedByPage(6, "s1"), said(7, "s1", `{"status":"idle","project":"/work/shop"}`))

	got, whole, replayed := nextFile(t, board.Closing{Name: closingName, Lines: lines}, outside{runs: []string{"s1"}})

	type flag struct {
		ended     bool
		idleSince int64
	}
	flagOf := func(s *board.State) flag {
		stack := heldOf(s, []string{"s1"})["s1"].stack
		return flag{stack.Ended, stack.IdleSince}
	}
	want := flag{true, minute(7).UnixMilli()}
	require.Equal(t, rowsOf(closingName, []int{6, 7}), got.Apply, "expected the close and the state to apply")
	require.Equal(t, []flag{want, want}, []flag{flagOf(whole), flagOf(replayed)},
		"expected the file, then the named rows, to show s1 ended and idle")
}
