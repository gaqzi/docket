// When a session is flagged as idle, since when, what the changes say of it,
// which marks of its land and end show beside the flag, and what a remove does
// to a session.

package things_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/richtext"
	"docket/internal/session"
	"docket/internal/things"
	"docket/internal/thread"
)

const waitingState = `{"status":"waiting","waitingFor":"permission prompt","project":"/work/shop"}`

// stateOnly is the view of s1 while the board does not hold it, not flagged.
func stateOnly() things.SessionPart {
	return things.SessionPart{Session: "s1", Project: "/work/shop", Threads: []thread.View{}}
}

func flagged(view things.SessionPart, minutes int) things.SessionPart {
	view.IdleSince = minute(minutes).UnixMilli()
	return view
}

func markedEnded(view things.SessionPart) things.SessionPart {
	view.Ended = true
	return view
}

func TestState_Shown_flags_a_state_only_session_in_the_project_it_last_said(t *testing.T) {
	t.Parallel()
	s := apply(t, at(42, said(1, "s1", idleState)), at(42, said(2, "s1", busyState)),
		at(42, said(3, "s1", `{"status":"idle","project":"/work/blog"}`)))

	got := s.Shown().Sessions

	want := flagged(stateOnly(), 42)
	want.Project = "/work/blog"
	require.Equal(t, []things.SessionPart{want}, got, "expected s1 flagged in /work/blog")
}

func TestState_Shown_flags_an_idle_session_only_with_each_card_sent_or_withdrawn(t *testing.T) {
	t.Parallel()
	since := minute(42).UnixMilli()
	answer := answered(0, "c1", "8080")
	send := sentWith(0, "s1", "b1", "c1", "8080", "a")
	cases := []struct {
		name  string
		given []log.Line
		want  idleStack
	}{
		{"sent", []log.Line{answer, send}, idleStack{"s1", since, []string{}}},
		{"withdrawn", []log.Line{withdrawn(0, "s1", `["c1"]`)}, idleStack{"s1", since, []string{}}},
		{"open", nil, idleStack{"s1", 0, []string{"c1:open"}}},
		{"later", []log.Line{later(0, "c1")}, idleStack{"s1", 0, []string{"c1:later"}}},
		{"answered", []log.Line{answer}, idleStack{"s1", 0, []string{"c1:answered"}}},
		{"one open beside one sent", []log.Line{asked(0, "s1", "c2"), answered(0, "c2", "db"), sentWith(0, "s1", "b1", "c2", "db", "db")},
			idleStack{"s1", 0, []string{"c1:open"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, asked(1, "s1", "c1"))
			applyNext(t, s, c.given...)
			applyNext(t, s, at(42, said(0, "s1", idleState)))

			got := idleStacks(s.Shown())

			require.Equal(t, []idleStack{c.want}, got, "expected the stack of s1")
		})
	}
}

func TestState_ChangedSince_follows_the_cards_of_an_idle_session_and_keeps_its_idle_time(t *testing.T) {
	t.Parallel()
	since := minute(42).UnixMilli()
	withdrawal := withdrawn(0, "s1", `["c1"]`)
	cases := []struct {
		name  string
		given []log.Line
		act   log.Line
		// was is the stack before the act, shown the board after it and changes
		// what changed with it.
		was, shown, changes idleStack
	}{
		{"an answered card is sent", []log.Line{answered(0, "c1", "8080")}, sentWith(0, "s1", "b1", "c1", "8080", "a"),
			idleStack{"s1", 0, []string{"c1:answered"}},
			idleStack{"s1", since, []string{}}, idleStack{"s1", since, []string{"c1:sent"}}},
		{"an open card is withdrawn", nil, withdrawal,
			idleStack{"s1", 0, []string{"c1:open"}},
			idleStack{"s1", since, []string{}}, idleStack{"s1", since, []string{"c1:withdrawn"}}},
		{"a flagged session posts an ask", []log.Line{withdrawal}, asked(0, "s1", "c2"),
			idleStack{"s1", since, []string{}},
			idleStack{"s1", 0, []string{"c2:open"}}, idleStack{"s1", 0, []string{"c2:open"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, asked(1, "s1", "c1"), at(42, said(2, "s1", idleState)))
			applyNext(t, s, c.given...)
			was, before := idleStacks(s.Shown()), s.Seq()

			applyNext(t, s, at(50, c.act))

			require.Equal(t, []idleStack{c.was}, was, "expected the stack of s1 before")
			require.Equal(t, []idleStack{c.shown}, idleStacks(s.Shown()), "expected the stack of s1")
			require.Equal(t, []idleStack{c.changes}, idleStacks(s.ChangedSince(before)), "expected the changes of s1")
		})
	}
}

func TestState_Shown_dates_the_idle_flag_at_the_state_that_began_the_run_of_idle_states(t *testing.T) {
	t.Parallel()
	answeredDone := flagged(stateOnly(), 42)
	answeredDone.LastMessageDoc = richtext.PlainText("Done.")
	again := at(50, said(0, "s1", idleState))
	cases := []struct {
		name string
		// then follows the idle state of 10:42.
		then []log.Line
		want things.SessionPart
	}{
		{"nothing since", nil, flagged(stateOnly(), 42)},
		{"an idle state that changes only the message",
			[]log.Line{at(50, said(0, "s1", `{"status":"idle","lastMessage":"Done.","project":"/work/shop"}`))}, answeredDone},
		{"busy, then idle", []log.Line{at(50, said(0, "s1", busyState)), again}, flagged(stateOnly(), 50)},
		{"waiting, then idle", []log.Line{at(50, said(0, "s1", waitingState)), again}, flagged(stateOnly(), 50)},
		{"docket off, then the same idle state", []log.Line{turnedOff(0, "s1"), again}, flagged(stateOnly(), 50)},
		{"the end, then idle", []log.Line{ended(0, "s1"), again}, markedEnded(flagged(stateOnly(), 50))},
		{"a removal, then idle, an ask and its withdrawal",
			[]log.Line{removed(0, "s1"), again, asked(0, "s1", "c1"), withdrawn(0, "s1", `["c1"]`)}, flagged(stateOnly(), 50)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := numbered(append([]log.Line{at(42, said(0, "s1", idleState))}, c.then...)...)

			live, back := apply(t, lines...), restarted(t, lines...)

			want := []things.SessionPart{c.want}
			require.Equal(t, [][]things.SessionPart{want, want}, [][]things.SessionPart{live.Shown().Sessions, back.Shown().Sessions},
				"expected the flag's time, also after a restart")
		})
	}
}

func TestState_Shown_flags_a_state_only_session_that_ended_beside_ended_once_idle_again(t *testing.T) {
	t.Parallel()
	lines := []log.Line{at(42, said(1, "s1", idleState)), ended(2, "s1"), at(42, said(3, "s1", idleState))}

	live, back := apply(t, lines...), restarted(t, lines...)

	want := []things.SessionPart{markedEnded(flagged(stateOnly(), 42))}
	require.Equal(t, [][]things.SessionPart{want, want, want, want},
		[][]things.SessionPart{live.Shown().Sessions, live.ChangedSince(2).Sessions, back.Shown().Sessions, back.ChangedSince(2).Sessions},
		"expected s1 flagged and ended, shown and in the changes since its end, also after a restart")
}

func TestState_ChangedSince_lists_a_state_only_session_once_more_as_its_flag_goes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		act  log.Line
	}{
		{"busy", said(0, "s1", busyState)},
		{"waiting", said(0, "s1", waitingState)},
		{"docket off", turnedOff(0, "s1")},
		{"ended", ended(0, "s1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, at(42, said(1, "s1", idleState)))
			applyNext(t, s, c.act)
			shown, changes, after := s.Shown().Sessions, s.ChangedSince(1).Sessions, s.ChangedSince(2).Sessions
			next := at(42, said(3, "s1", busyState))

			applyNext(t, s, next)

			none := []things.SessionPart{}
			require.Equal(t, none, shown, "expected no stack once the flag is gone")
			require.Equal(t, []things.SessionPart{stateOnly()}, changes, "expected s1 once more, unflagged, for the page to drop")
			require.Equal(t, none, after, "expected nothing of s1 since its flag went")
			require.Equal(t, none, s.ChangedSince(2).Sessions, "expected nothing of s1 for a later state with no flag")
			back := restarted(t, numbered(at(42, said(0, "s1", idleState)), c.act, next)...)
			require.Equal(t, none, back.Shown().Sessions, "expected no stack after a restart")
		})
	}
}

func TestState_Shown_drops_the_idle_flag_of_a_stack_with_a_sent_card(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		act  log.Line
	}{
		{"busy", said(0, "s1", busyState)},
		{"waiting", said(0, "s1", waitingState)},
		{"docket off", turnedOff(0, "s1")},
		{"ended", ended(0, "s1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := numbered(asked(0, "s1", "c1"), answered(0, "c1", "8080"), sentWith(0, "s1", "b1", "c1", "8080", "a"),
				at(42, said(0, "s1", idleState)), c.act)
			s := apply(t, lines[:4]...)
			was := idleStacks(s.Shown())

			applyNext(t, s, c.act)

			want := []idleStack{{"s1", 0, []string{}}}
			back := restarted(t, lines...)
			require.Equal(t, []idleStack{{"s1", minute(42).UnixMilli(), []string{}}}, was, "expected s1 flagged before")
			require.Equal(t, want, idleStacks(s.Shown()), "expected the stack of s1 unflagged")
			require.Equal(t, want, idleStacks(s.ChangedSince(4)), "expected the change to reach a page that shows the flag")
			require.Equal(t, want, idleStacks(back.Shown()), "expected the stack of s1 unflagged after a restart")
		})
	}
}

// idleMarks is what the board says of a session's idle flag, land and end.
type idleMarks struct {
	idleSince                int64
	landing, closable, ended bool
	landNote, replacedBy     string
}

func idleMarksOf(t *testing.T, s *things.Things, session string) idleMarks {
	t.Helper()
	for _, v := range s.Shown().Sessions {
		if v.Session == session {
			return idleMarks{v.IdleSince, v.Landing, v.Closable, v.Ended, v.LandNote, v.ReplacedBy}
		}
	}
	t.Fatalf("expected the board to show %s", session)
	return idleMarks{}
}

func TestState_Shown_marks_a_landing_session_by_its_land_its_end_and_its_idle_state(t *testing.T) {
	t.Parallel()
	const (
		calledOffNote = "landing called off: new thread c1"
		openCause     = "rex could not open the tab: Error: no server"
		closeCause    = "rex could not close the tab: Error: no server"
		askCause      = "rex could not ask for the hand-off: Error: no server"
	)
	since := minute(42).UnixMilli()
	idle := at(42, said(0, "s1", idleState))
	end := ended(0, "s1")
	callOff := []log.Line{asked(0, "s1", "c1"), calledOff(0, "s1", "c1")}
	calledOffIdle := append(slices.Clone(callOff), withdrawn(0, "s1", `["c1"]`), idle)
	done := complete(0, "s1", "")
	tabOpen := append(restartedUpToOpening("s1"), replacedTabOpen(0, "s1", "dk-2", closeCause))
	replace := []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2"), opened(0, "s1", "dk-2")}
	cases := []struct {
		name string
		// given follows the typed land of s1.
		given []log.Line
		want  idleMarks
	}{
		{"landing", []log.Line{idle}, idleMarks{landing: true}},
		{"waiting for the hand-off", []log.Line{plain(0, "s1", logline.ActionHandOffAskedAgain), idle},
			idleMarks{landNote: "waiting for hand-off"}},
		{"landed", []log.Line{complete(0, "s1", ""), idle}, idleMarks{landNote: "landed", closable: true}},
		{"its landing called off", calledOffIdle, idleMarks{landNote: calledOffNote, idleSince: since}},
		{"its restart failed", []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2"), failedRestart(0, "s1", openCause), idle},
			idleMarks{landNote: "restart failed: " + openCause, idleSince: since}},
		{"docket could not ask for the hand-off", []log.Line{failedAsk(0, "s1", askCause), idle},
			idleMarks{landNote: askCause, idleSince: since}},
		{"replaced", append(replace[:3:3], closedByDocket(0, "s1"), replacedBy(0, "s1", "dk-2"), idle),
			idleMarks{replacedBy: "dk-2"}},
		{"replaced, its tab still open", append(replace[:3:3], replacedTabOpen(0, "s1", "dk-2", closeCause), idle),
			idleMarks{replacedBy: "dk-2", landNote: closeCause, closable: true}},
		{"idle, then ended", append(calledOffIdle[:4:4], end), idleMarks{ended: true, landNote: calledOffNote}},
		{"ended, then resumed and idle", []log.Line{ended(0, "s1"), idle}, idleMarks{ended: true, idleSince: since}},
		{"docket off since it went idle, then a land", append(calledOffIdle[:4:4], turnedOff(0, "s1"), requested(0, "s1"), typed(0, "s1"),
			asked(0, "s1", "c2"), calledOff(0, "s1", "c2"), withdrawn(0, "s1", `["c2"]`)),
			idleMarks{landNote: "landing called off: new thread c2"}},
		{"ends while landing", []log.Line{end}, idleMarks{ended: true}},
		{"ends while waiting for the hand-off", []log.Line{plain(0, "s1", logline.ActionHandOffAskedAgain), end}, idleMarks{ended: true}},
		{"ends after docket could not ask for the hand-off", []log.Line{failedAsk(0, "s1", askCause), end},
			idleMarks{ended: true, landNote: askCause}},
		{"ends after its landing was called off", append(slices.Clone(callOff), end), idleMarks{ended: true, landNote: calledOffNote}},
		{"ends, links again, lands and docket asks for the hand-off", []log.Line{end, linked(0, "s1", "dk-1"), requested(0, "s1"),
			typed(0, "s1"), plain(0, "s1", logline.ActionHandOffAskedAgain)}, idleMarks{ended: true}},
		{"ends after its restart failed", []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2"),
			failedRestart(0, "s1", openCause), end}, idleMarks{ended: true, landNote: "restart failed: " + openCause}},
		{"ends with its hand-off finished, and the restart then fails", []log.Line{complete(0, "s1", "go on"), end,
			opening(0, "s1", "dk-2"), failedRestart(0, "s1", openCause)}, idleMarks{ended: true, landNote: "restart failed: " + openCause}},
		{"ends once landed, its tab open", []log.Line{done, end}, idleMarks{ended: true, closable: true}},
		{"ends, and the owner answers its card", append(slices.Clone(callOff), end, answered(0, "c1", "8080")),
			idleMarks{ended: true, landNote: calledOffNote}},
		{"landed and closed by the owner", []log.Line{done, closedByPage(0, "s1")}, idleMarks{ended: true}},
		{"ends, then is closed by the owner", []log.Line{done, end, closedByPage(0, "s1")}, idleMarks{ended: true}},
		{"closed by the owner, then ends", []log.Line{done, closedByPage(0, "s1"), end}, idleMarks{ended: true}},
		{"its tab closed by a restart that stopped there", append(restartedUpToOpening("s1"), closedByDocket(0, "s1")),
			idleMarks{ended: true}},
		{"replaced, then ends", append(replacement("s1"), end), idleMarks{replacedBy: "dk-2"}},
		{"ends with its hand-off finished, then is replaced", []log.Line{complete(0, "s1", "go on"), end, opening(0, "s1", "dk-2"),
			opened(0, "s1", "dk-2"), closedByDocket(0, "s1"), replacedBy(0, "s1", "dk-2")}, idleMarks{replacedBy: "dk-2"}},
		{"replaced with its tab still open, then ends", append(slices.Clone(tabOpen), end), idleMarks{replacedBy: "dk-2", closable: true}},
		{"replaced, then posts an ask", append(replacement("s1"), asked(0, "s1", "c1")), idleMarks{replacedBy: "dk-2"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := numbered(append(typedLanding("s1"), c.given...)...)

			live, back := apply(t, lines...), restarted(t, lines...)

			require.Equal(t, []idleMarks{c.want, c.want}, []idleMarks{idleMarksOf(t, live, "s1"), idleMarksOf(t, back, "s1")},
				"expected the marks of s1, also after a restart")
		})
	}
}

func TestState_a_removed_session_stays_absent_while_idle_and_is_back_once_it_asks(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		known log.Line
		// card is the id of the card asked after the remove.
		card string
	}{
		{"known only from states, flagged idle", said(1, "s1", idleState), "c1"},
		{"known only from states, waiting", said(1, "s1", waitingState), "c1"},
		{"on the board with an open card", asked(1, "s1", "c1"), "c2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := []log.Line{at(42, c.known), removed(2, "s1"), at(42, said(3, "s1", idleState))}
			s := apply(t, lines[:1]...)
			removable := s.Removable("s1")
			applyNext(t, s, lines[1])
			shown, changes := s.Shown().Sessions, s.ChangedSince(1).Sessions
			removedAt, isRemoved := s.Session.RemovedAt("s1")
			applyNext(t, s, lines[2])
			idleShown, idleChanges := s.Shown().Sessions, s.ChangedSince(2).Sessions
			back := restarted(t, lines...)
			restartedShown := back.Shown().Sessions
			applyNext(t, back, asked(0, "s1", c.card))
			askedStacks := idleStacks(back.Shown())

			applyNext(t, back, said(0, "s1", busyState), at(50, said(0, "s1", idleState)),
				answered(0, c.card, "db"), sentWith(0, "s1", "b1", c.card, "db", "db"))

			none := []things.SessionPart{}
			gone := stateOnly()
			gone.Removed = true
			require.True(t, removable, "expected s1 to have something to remove")
			require.Equal(t, none, shown, "expected no stack of the removed session")
			require.Equal(t, []things.SessionPart{gone}, changes, "expected s1 reported removed")
			require.True(t, isRemoved, "expected s1 removed, so that a second remove logs nothing")
			require.Equal(t, 2, removedAt, "expected s1 removed by the line at seq 2")
			require.Equal(t, none, idleShown, "expected no stack when it goes idle")
			require.Equal(t, none, idleChanges, "expected nothing of it in the changes since the remove")
			require.Equal(t, none, restartedShown, "expected no stack after a restart")
			require.Equal(t, []idleStack{{"s1", 0, []string{c.card + ":open"}}}, askedStacks, "expected s1 back with its new ask")
			require.Equal(t, []idleStack{{"s1", minute(50).UnixMilli(), []string{}}}, idleStacks(back.Shown()), "expected s1 flagged as any other")
		})
	}
}

func TestState_Shown_flags_a_new_stack_as_waiting_only_for_a_state_still_held(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		// between follows the waiting state of s1, before its first ask.
		between []log.Line
		want    *session.Waiting
	}{
		{"it waited before its first ask", nil, promptedFlag()},
		{"a removal forgets the flag", []log.Line{removed(0, "s1")}, nil},
		{"the end of the session forgets the flag", []log.Line{ended(0, "s1")}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := append([]log.Line{said(0, "s1", waitingState)}, c.between...)
			lines = numbered(append(lines, asked(0, "s1", "c1"))...)

			live, back := apply(t, lines...), restarted(t, lines...)

			want := []stack{{session: "s1", waiting: c.want, cards: []string{"c1:open"}}}
			require.Equal(t, [][]stack{want, want}, [][]stack{stacks(live.Shown()), stacks(back.Shown())},
				"expected the flag of s1's stack, also after a restart")
		})
	}
}

func TestState_a_removed_state_only_session_stays_removed_when_linked_until_it_asks(t *testing.T) {
	t.Parallel()
	lines := []log.Line{at(42, said(1, "s1", idleState)), removed(2, "s1"), opened(3, "p1", "dk-1"), linked(4, "s1", "dk-1")}
	s := apply(t, lines...)
	shown, back := s.Shown().Sessions, restarted(t, lines...)
	restartedShown := back.Shown().Sessions

	applyNext(t, back, asked(0, "s1", "c1"))

	require.Equal(t, []things.SessionPart{}, shown, "expected no stack of the removed session once linked")
	require.Equal(t, []things.SessionPart{}, restartedShown, "expected no stack after a restart")
	require.Equal(t, []idleStack{{"s1", 0, []string{"c1:open"}}}, idleStacks(back.Shown()), "expected s1 back with its ask")
}

// The page, the nudge and the flag of a run go by the same mark, and a session
// whose process is gone is still looked for.
func TestState_a_branch_that_waits_hides_that_its_session_is_idle(t *testing.T) {
	t.Parallel()
	s := apply(t, linkedRun(idles("s9"), handingIn(0, "s9", "fonts"), idles("s1"))...)
	applyNext(t, s, handingIn(0, "s1", "cart"))

	shown, stalledRuns := s.Shown().Sessions, idleRuns(t, s, scheduler.LiveUnit{})
	lookedFor := s.Flagged()

	require.Equal(t, []string{"s9"}, sessionsOf(shown), "expected s9 alone listed, s1 having nothing but the mark")
	require.Zero(t, shown[0].IdleSince, "expected s9 not marked idle")
	require.Empty(t, stalledRuns, "expected the run of s9 not stalled")
	require.ElementsMatch(t, []string{"s9", "s1"}, lookedFor, "expected both still looked for")
}

func sessionsOf(parts []things.SessionPart) []string {
	ids := []string{}
	for _, p := range parts {
		ids = append(ids, p.Session)
	}
	return ids
}

// A page that read the board before reads what changed since: s9 is held by the
// board and s1 is not.
func TestState_ChangedSince_takes_the_idle_mark_for_a_branch_that_waits_and_gives_it_back(t *testing.T) {
	t.Parallel()
	for _, session := range []string{"s9", "s1"} {
		t.Run(session, func(t *testing.T) {
			t.Parallel()
			s := apply(t, linkedRun(said(0, session, idleState))...)
			marked := s.Shown().Sessions[len(s.Shown().Sessions)-1].IdleSince
			before := s.Seq()

			applyNext(t, s, handingIn(0, session, "fonts"))
			taken, waiting := s.ChangedSince(before).Sessions, s.Seq()
			applyNext(t, s, finishing(0, session, "fonts", "b1", "fonts landed"))
			back := s.ChangedSince(waiting).Sessions

			require.Equal(t, []string{session}, sessionsOf(taken), "expected the session listed, for the page to drop its mark")
			require.NotZero(t, marked, "setup: the mark before")
			require.Zero(t, taken[0].IdleSince, "expected no mark while fonts waits")
			require.Equal(t, []string{session}, sessionsOf(back), "expected the session listed once fonts left")
			require.Equal(t, marked, back[0].IdleSince, "expected the mark back")
		})
	}
}

// s1 is not on the board and s9 is.
func TestState_ChangedSince_does_not_list_a_removed_session_again_when_its_branch_leaves_the_queue(t *testing.T) {
	t.Parallel()
	for _, session := range []string{"s9", "s1"} {
		t.Run(session, func(t *testing.T) {
			t.Parallel()
			s := apply(t, linkedRun(said(0, session, idleState), handingIn(0, session, "fonts"), removed(0, session))...)
			before := s.Seq()

			applyNext(t, s, finishing(0, session, "fonts", "b1", "fonts landed"))

			require.Empty(t, sessionsOf(s.ChangedSince(before).Sessions), "expected nothing of the removed session")
		})
	}
}

func TestSessions_Ended_is_false_for_a_session_that_ended_was_resumed_and_has_posted_a_state(t *testing.T) {
	t.Parallel()
	s := apply(t, linkedRun(ended(0, "s1"), said(0, "s1", idleState))...)

	got := s.Session.Ended("s1")

	require.False(t, got, "expected the state to say that s1 is there again")
}

func TestState_ChangedSince_does_not_list_a_session_again_to_a_page_that_read_its_hand_in(t *testing.T) {
	t.Parallel()
	s := apply(t, linkedRun(said(0, "s1", idleState), handingIn(0, "s1", "fonts"))...)

	got := s.ChangedSince(s.Seq())

	require.Empty(t, sessionsOf(got.Sessions), "expected nothing since the hand-in's line")
}
