// What a removal does to a session's cards, its land and what the board shows
// of it.

package things_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/things"
)

// mixedCards gives s1 the card c1 sent, c2 open, c3 set aside and c4 answered,
// and s2 the open card c5.
func mixedCards() []log.Line {
	return []log.Line{asked(0, "s1", "c1", "c2", "c3", "c4"), answered(0, "c1", "8080"), sentWith(0, "s1", "b1", "c1", "8080", "a"),
		later(0, "c3"), answered(0, "c4", "ssd"), asked(0, "s2", "c5")}
}

func otherStack() stack { return stack{session: "s2", cards: []string{"c5:open"}} }

func TestState_Apply_an_end_of_a_removed_session_leaves_it_removed(t *testing.T) {
	lines := numbered(append(mixedCards(), removed(0, "s1"), ended(0, "s1"))...)

	live, back := apply(t, lines...), restarted(t, lines...)

	want := []stack{otherStack()}
	require.Equal(t, want, stacks(live.Shown()), "expected s1 still removed")
	require.Equal(t, []stack{}, stacks(live.ChangedSince(len(lines)-1)), "expected nothing of s1 in the changes since its removal")
	require.Equal(t, want, stacks(back.Shown()), "expected s1 still removed after a restart")
}

func TestState_Apply_a_removed_session_that_posts_again_is_shown_with_its_new_cards_only(t *testing.T) {
	cases := []struct {
		name string
		// then is the board after the lines, before the session asks again.
		then func(t *testing.T, lines ...log.Line) *things.Things
	}{
		{"at once", apply},
		{"after a restart", restarted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := numbered(append(mixedCards(), said(0, "s1", waitingState), removed(0, "s1"))...)
			s := c.then(t, lines...)
			before := len(lines) - 1

			applyNext(t, s, asked(0, "s1", "c6"))

			back := stack{session: "s1", cards: []string{"c6:open"}}
			require.Equal(t, []stack{back, otherStack()}, stacks(s.Shown()), "expected the new card only, not waiting")
			require.Equal(t, []stack{{session: "s1", cards: []string{"c2:withdrawn", "c3:withdrawn", "c4:withdrawn", "c6:open"}}},
				stacks(s.ChangedSince(before)), "expected the unsent cards withdrawn, to a page from before the removal")
			require.Equal(t, []stack{back}, stacks(s.ChangedSince(before+1)), "expected the changes since the removal")
			require.Equal(t, []stack{
				{session: "s1", cards: []string{"c1:sent", "c2:withdrawn", "c3:withdrawn", "c4:withdrawn", "c6:open"}},
				otherStack(),
			}, stacks(s.ChangedSince(0)), "expected the sent card still sent")
		})
	}
}

func TestState_RemovedAt_and_Marked_remember_a_removal_after_a_restart(t *testing.T) {
	lines := numbered(asked(0, "s1", "c1"), changed(removed(0, "s1"), "p1:2"), asked(0, "s2", "c2"))

	back := restarted(t, lines...)
	at, isRemoved := back.Session.RemovedAt("s1")
	marked, sameChange := back.Marked("p1:2")
	_, anotherChange := back.Marked("p2:1")

	require.True(t, isRemoved, "expected s1 removed, so that another change logs nothing")
	require.Equal(t, 2, at, "expected s1 removed by the line at seq 2")
	require.True(t, sameChange, "expected the removal's change id to be remembered")
	require.Equal(t, 2, marked.Seq, "expected the removal's change id to name its line")
	require.False(t, anotherChange, "expected another change id to be unknown")
}

func TestState_Apply_a_session_that_came_back_can_be_removed_again(t *testing.T) {
	s := apply(t, numbered(asked(0, "s1", "c1"), changed(removed(0, "s1"), "p1:2"), asked(0, "s1", "c2"))...)
	first, resent := s.Marked("p1:2")
	_, stillRemoved := s.Session.RemovedAt("s1")

	applyNext(t, s, changed(removed(0, "s1"), "p1:3"))
	at, isRemoved := s.Session.RemovedAt("s1")

	require.True(t, resent, "expected a resend of the first removal to be known, and so to remove nothing")
	require.Equal(t, 2, first.Seq, "expected the resend answered with the first removal's line")
	require.False(t, stillRemoved, "expected s1 not removed once it asks")
	require.True(t, isRemoved, "expected s1 removed again")
	require.Equal(t, 4, at, "expected s1 removed by the line at seq 4")
	require.Equal(t, []stack{}, stacks(s.Shown()), "expected no stack of s1")
}

func TestState_Apply_a_removal_withdraws_the_cards_it_names_and_hides_the_session_once_none_is_left(t *testing.T) {
	gone := stack{session: "s1", removed: true, cards: []string{}}
	kept := func(cards ...string) stack { return stack{session: "s1", waiting: promptedFlag(), cards: cards} }
	cases := []struct {
		name string
		// given changes the cards of mixedCards before the removal.
		given  []log.Line
		remove log.Line
		// shown is the first load after the removal, changes the reply to a
		// page from just before it, all every card of the board.
		shown, changes, all []stack
	}{
		{"beside cards sent, withdrawn, unknown and another session's", []log.Line{withdrawn(0, "s1", `["c3"]`)},
			removedCards(0, "s1", `["c1","c3","c99","c5","c2"]`),
			[]stack{kept("c4:answered"), otherStack()},
			[]stack{kept("c2:withdrawn")},
			[]stack{kept("c1:sent", "c2:withdrawn", "c3:withdrawn", "c4:answered"), otherStack()}},
		{"every unsent card", nil, removedCards(0, "s1", `["c2","c3","c4"]`),
			[]stack{otherStack()}, []stack{gone}, []stack{gone, otherStack()}},
		{"an empty list with no unsent card left",
			[]log.Line{withdrawn(0, "s1", `["c2","c3"]`), sentWith(0, "s1", "b2", "c4", "ssd", "ssd")}, removedCards(0, "s1", `[]`),
			[]stack{otherStack()}, []stack{gone}, []stack{gone, otherStack()}},
		{"no list", nil, removed(0, "s1"), []stack{otherStack()}, []stack{gone}, []stack{gone, otherStack()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := append(append(mixedCards(), said(0, "s1", waitingState)), c.given...)
			lines = numbered(append(lines, c.remove)...)
			before := len(lines) - 1

			live, back := apply(t, lines...), restarted(t, lines...)

			want := [][]stack{c.shown, c.changes, c.all}
			require.Equal(t, want, [][]stack{stacks(live.Shown()), stacks(live.ChangedSince(before)), stacks(live.ChangedSince(0))},
				"expected the first load, the changes since before the removal and every card")
			require.Equal(t, want, [][]stack{stacks(back.Shown()), stacks(back.ChangedSince(before)), stacks(back.ChangedSince(0))},
				"expected the same after a restart")
		})
	}
}

func TestState_Apply_a_second_removal_naming_the_card_left_hides_the_session(t *testing.T) {
	s := apply(t, numbered(asked(0, "s1", "c1", "c2"), removedCards(0, "s1", `["c1"]`))...)

	applyNext(t, s, removedCards(0, "s1", `["c2"]`))
	at, isRemoved := s.Session.RemovedAt("s1")

	require.True(t, isRemoved, "expected s1 removed")
	require.Equal(t, 3, at, "expected s1 removed by the second removal's line")
	require.Equal(t, []stack{}, stacks(s.Shown()), "expected no stack of s1")
}

func TestState_Apply_a_removal_ends_the_land_in_progress(t *testing.T) {
	gone := []stack{}
	cases := []struct {
		name string
		// given follows the typed land of s1.
		given  []log.Line
		remove log.Line
		shown  []stack
		// outstanding lists the cards s1 has once it has asked for c2.
		outstanding string
	}{
		{"naming no card, which leaves one", []log.Line{asked(0, "s1", "c1")}, removedCards(0, "s1", `[]`),
			[]stack{{session: "s1", cards: []string{"c1:open"}}}, `["c1","c2"]`},
		{"waiting for the hand-off", nil, removed(0, "s1"), gone, `["c2"]`},
		{"asked again for the hand-off", []log.Line{plain(0, "s1", logline.ActionHandOffAskedAgain)}, removed(0, "s1"), gone, `["c2"]`},
		{"the hand-off complete and no new tab yet", []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2")},
			removed(0, "s1"), gone, `["c2"]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := landed(append(c.given[:len(c.given):len(c.given)], c.remove)...)
			s, back := apply(t, lines...), restarted(t, lines...)
			stopped := back.Landing.LandStoppedSince("s1", len(lines)-1)
			landings := append(s.Landing.Open(), back.Landing.Open()...)
			shown := [][]stack{stacks(s.Shown()), stacks(back.Shown())}

			applyNext(t, back, asked(0, "s1", "c2"))
			marks, after := idleMarksOf(t, back, "s1"), back.Landing.Open()
			applyNext(t, back, withdrawn(0, "s1", c.outstanding), requested(0, "s1"), typed(0, "s1"))

			require.True(t, stopped, "expected the removal to stop the land")
			require.Empty(t, landings, "expected no landing left after the removal")
			require.Equal(t, [][]stack{c.shown, c.shown}, shown, "expected the stacks, also after a restart")
			require.Equal(t, idleMarks{}, marks, "expected s1 back with no label of the land")
			require.Empty(t, after, "expected no landing to call off")
			require.Len(t, back.Landing.Open(), 1, "expected a new land to be followed")
		})
	}
}

func TestState_Apply_an_undo_after_a_removal_takes_back_only_other_sessions_changes(t *testing.T) {
	s := apply(t, numbered(asked(0, "s1", "c1", "c2"), asked(0, "s2", "c3"), answered(0, "c3", "fish"),
		answered(0, "c1", "8080"), later(0, "c2"), removed(0, "s1"))...)
	last, ok := s.Thread.LastChange()

	applyNext(t, s, undone(0, "c3"))
	_, more := s.Thread.LastChange()
	refused := s.Check(undone(s.Seq()+1, "c1"))
	shown := stacks(s.Shown())
	applyNext(t, s, asked(0, "s1", "c4"))

	require.True(t, ok, "expected a pick left to undo")
	require.Equal(t, "c3", last, "expected the pick of s2 to be the last one")
	require.False(t, more, "expected nothing else to undo")
	require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: "nothing to undo"}, refused, "expected an undo of s1's pick refused")
	require.Equal(t, []stack{{session: "s2", cards: []string{"c3:open"}}}, shown, "expected no undo to bring s1 back")
	require.Equal(t, []stack{
		{session: "s1", cards: []string{"c1:withdrawn", "c2:withdrawn", "c4:open"}},
		{session: "s2", cards: []string{"c3:open"}},
	}, stacks(s.ChangedSince(0)), "expected the removed session's cards to stay withdrawn")
}

func TestState_Apply_only_new_asks_bring_a_removed_session_back(t *testing.T) {
	cases := []struct {
		name  string
		event []log.Line
	}{
		{"it says it is waiting", []log.Line{said(0, "s1", waitingState)}},
		{"it links from another tab", []log.Line{opened(0, "p1", "dk-2"), linked(0, "s1", "dk-2")}},
		{"it claims its answers", []log.Line{claimed(0, "s1", "b1")}},
		{"it asks to land", []log.Line{requested(0, "s1"), typed(0, "s1")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, numbered(opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"), asked(0, "s1", "c1"),
				answered(0, "c1", "8080"), sent(0, "s1", "b1"), removed(0, "s1"))...)
			before := s.Seq() - 1

			applyNext(t, s, c.event...)

			require.Equal(t, []stack{}, stacks(s.Shown()), "expected s1 still not on the board")
			require.Equal(t, []stack{}, stacks(s.ChangedSince(before+1)), "expected nothing of it in the changes since the removal")
			require.Equal(t, []stack{{session: "s1", removed: true, cards: []string{}}}, stacks(s.ChangedSince(before)),
				"expected s1 still removed to a page from before the removal")
		})
	}
}

func TestState_Apply_a_removed_landed_session_keeps_its_tab_and_is_closable_once_back(t *testing.T) {
	s := apply(t, landed(complete(0, "s1", ""), removed(0, "s1"))...)

	applyNext(t, s, asked(0, "s1", "c1"), withdrawn(0, "s1", `["c1"]`))
	window, err := s.Landing.MayClose("s1")

	require.Equal(t, idleMarks{landNote: "landed", closable: true}, idleMarksOf(t, s, "s1"), "expected s1 landed and closable as before")
	require.NoError(t, err, "expected s1's tab still to be closed")
	require.Equal(t, "window:w1", window, "expected the window of s1")
}
