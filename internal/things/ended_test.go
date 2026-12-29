// What the end of a session, a close of its tab and its replacement do to what
// the board shows of it and to its landing.

package things_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/session"
	"docket/internal/things"
	"docket/internal/thread"
)

// stack is what the board says of one session: whether it is removed, what it
// waits for, and its cards as "<id>:<status>".
type stack struct {
	session string
	removed bool
	waiting *session.Waiting
	cards   []string
}

func stacks(v things.Snapshot) []stack {
	got := []stack{}
	for _, s := range v.Sessions {
		one := stack{session: s.Session, removed: s.Removed, waiting: s.Waiting, cards: []string{}}
		for _, c := range s.Threads {
			one.cards = append(one.cards, c.ID+":"+c.Status)
		}
		got = append(got, one)
	}
	return got
}

// promptedFlag is the flag of a session in waitingState.
func promptedFlag() *session.Waiting { return &session.Waiting{WaitingFor: "permission prompt"} }

// restartedUpToOpening is a landing whose hand-off is complete and whose
// successor's tab is open under dk-2.
func restartedUpToOpening(session string) []log.Line {
	return []log.Line{complete(0, session, "go on"), opening(0, session, "dk-2"), opened(0, session, "dk-2")}
}

// replacement is a landing that ran to the successor taking over, the old tab
// closed.
func replacement(session string) []log.Line {
	return append(restartedUpToOpening(session), closedByDocket(0, session), replacedBy(0, session, "dk-2"))
}

// landed is the lines of the land of s1 and those that follow it.
func landed(then ...log.Line) []log.Line {
	return numbered(append(typedLanding("s1"), then...)...)
}

func TestState_Apply_an_end_marks_only_its_session_also_one_docket_did_not_start(t *testing.T) {
	s := apply(t, numbered(opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"), asked(0, "s1", "c1"), asked(0, "s2", "c2"))...)

	applyNext(t, s, ended(0, "s2"))

	require.Equal(t, []idleMarks{{}, {ended: true}}, []idleMarks{idleMarksOf(t, s, "s1"), idleMarksOf(t, s, "s2")},
		"expected s2 alone marked ended")
}

func TestState_Apply_takes_an_end_of_a_session_it_has_never_seen_and_adds_no_stack(t *testing.T) {
	lines := landed(ended(0, "s9"))
	s := apply(t, lines[:4]...)

	checked := s.Check(lines[4])
	applied := s.Apply(lines[4])
	back := restarted(t, lines...)

	want := []things.SessionPart{{Session: "s1", Project: "/work/shop", Threads: []thread.View{}, FirstPrompt: "Build it", Landing: true}}
	require.NoError(t, checked, "expected Check to take the end of s9")
	require.NoError(t, applied, "expected Apply to take the end of s9")
	require.Equal(t, want, s.Shown().Sessions, "expected no stack of s9")
	require.Equal(t, []things.SessionPart{}, s.ChangedSince(4).Sessions, "expected nothing of s9 in the changes")
	require.Equal(t, want, back.Shown().Sessions, "expected no stack of s9 after a restart")
}

func TestState_Apply_an_ask_clears_ended(t *testing.T) {
	cases := []struct {
		name string
		// end ends the landed session s1, whose tab is open.
		end log.Line
	}{
		{"after its end", ended(0, "s1")},
		{"after the owner's close", closedByPage(0, "s1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := landed(complete(0, "s1", ""), c.end, asked(0, "s1", "c1"))
			s := apply(t, lines[:len(lines)-1]...)
			was := idleMarksOf(t, s, "s1").ended

			applyNext(t, s, lines[len(lines)-1])
			back := restarted(t, lines...)

			want := idleMarks{landNote: "landed"}
			require.True(t, was, "expected s1 ended before the ask")
			require.Equal(t, []idleMarks{want, want}, []idleMarks{idleMarksOf(t, s, "s1"), idleMarksOf(t, back, "s1")},
				"expected s1 no longer ended, also after a restart")
		})
	}
}

func TestState_Shown_names_the_session_latest_linked_from_the_tab_of_a_replaced_session_s_successor(t *testing.T) {
	lines := landed(append(replacement("s1"), linked(0, "s2", "dk-2"), linked(0, "s3", "dk-2"))...)
	s := apply(t, lines[:len(lines)-2]...)
	before := idleMarksOf(t, s, "s1").replacedBy

	applyNext(t, s, lines[len(lines)-2])
	first := idleMarksOf(t, s, "s1").replacedBy
	applyNext(t, s, lines[len(lines)-1])
	second := idleMarksOf(t, s, "s1").replacedBy
	back := idleMarksOf(t, restarted(t, lines...), "s1").replacedBy

	require.Equal(t, []string{"dk-2", "s2", "s3", "s3"}, []string{before, first, second, back},
		"expected the tab label, then the session linked from the tab last, also after a restart")
}

func TestState_ChangedSince_carries_a_session_whose_mark_changed_after_the_seq(t *testing.T) {
	view := things.SessionPart{Session: "s1", Project: "/work/shop", Threads: []thread.View{}, FirstPrompt: "Build it"}
	over := view
	over.Ended = true
	replaced := view
	replaced.ReplacedBy = "dk-2"
	succeeded := view
	succeeded.ReplacedBy = "s2"
	successor := view
	successor.Session = "s2"
	waits := said(0, "s1", waitingState)
	done := complete(0, "s1", "")
	cases := []struct {
		name string
		// given follows the typed land of s1, and ends with the mark's line.
		given []log.Line
		want  []things.SessionPart
	}{
		{"an end", []log.Line{ended(0, "s1")}, []things.SessionPart{over}},
		{"an end of a waiting session", []log.Line{waits, ended(0, "s1")}, []things.SessionPart{over}},
		{"the owner's close of a waiting session", []log.Line{done, waits, closedByPage(0, "s1")}, []things.SessionPart{over}},
		{"the owner's close", []log.Line{done, closedByPage(0, "s1")}, []things.SessionPart{over}},
		{"docket's close of the old tab", append(restartedUpToOpening("s1"), closedByDocket(0, "s1")), []things.SessionPart{over}},
		{"the replacement", replacement("s1"), []things.SessionPart{replaced}},
		{"the successor linking", append(replacement("s1"), linked(0, "s2", "dk-2")), []things.SessionPart{succeeded, successor}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, landed(c.given...)...)

			before, at := s.ChangedSince(s.Seq()-1).Sessions, s.ChangedSince(s.Seq()).Sessions

			require.Equal(t, c.want, before, "expected the changes since before the line")
			require.Equal(t, []things.SessionPart{}, at, "expected nothing since the line")
		})
	}
}

func TestState_Shown_keeps_the_answered_card_of_a_replaced_session_on_its_stack(t *testing.T) {
	lines := landed(append(replacement("s1"), asked(0, "s1", "c1"), answered(0, "c1", "a"))...)

	live, back := apply(t, lines...), restarted(t, lines...)

	want := []stack{{session: "s1", cards: []string{"c1:answered"}}}
	require.Equal(t, [][]stack{want, want}, [][]stack{stacks(live.Shown()), stacks(back.Shown())},
		"expected the card of s1, also after a restart")
}

func TestState_Apply_an_end_with_no_finished_hand_off_calls_the_landing_off(t *testing.T) {
	const askCause = "rex could not ask for the hand-off: Error: no server"
	cases := []struct {
		name string
		// given follows the typed land of s1.
		given []log.Line
		// atEnd are the marks once ended, back those once s1 asks again.
		atEnd, back idleMarks
	}{
		{"before docket asks for the hand-off", nil, idleMarks{ended: true}, idleMarks{}},
		{"after docket could not ask for the hand-off", []log.Line{failedAsk(0, "s1", askCause)},
			idleMarks{ended: true, landNote: askCause}, idleMarks{landNote: askCause}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := landed(append(slices.Clone(c.given), ended(0, "s1"))...)
			s, back := apply(t, lines...), restarted(t, lines...)
			stopped := back.Landing.LandStoppedSince("s1", len(lines)-1)
			atEnd := []idleMarks{idleMarksOf(t, s, "s1"), idleMarksOf(t, back, "s1")}
			landings := append(s.Landing.Open(), back.Landing.Open()...)
			refused := back.Check(complete(len(lines)+1, "s1", "go on"))

			applyNext(t, back, asked(0, "s1", "c1"))
			asks, after := idleMarksOf(t, back, "s1"), back.Landing.Open()
			applyNext(t, back, withdrawn(0, "s1", `["c1"]`), linked(0, "s1", "dk-1"))
			window, err := back.Landing.MayLand("s1", false)
			applyNext(t, back, requested(0, "s1"), typed(0, "s1"))

			require.True(t, stopped, "expected the end to stop the land")
			require.Equal(t, []idleMarks{c.atEnd, c.atEnd}, atEnd, "expected the marks of s1, also after a restart")
			require.Empty(t, landings, "expected no landing left after the end")
			require.Equal(t, &log.RefusalError{Kind: log.Conflict, Text: "session s1 is not landing"}, refused,
				"expected a hand-off written after the end to be refused")
			require.Equal(t, c.back, asks, "expected no label of a landing under way")
			require.Empty(t, after, "expected no landing left to call off")
			require.NoError(t, err, "expected s1 able to land again")
			require.Equal(t, "window:w1", window, "expected the window of s1")
			require.Len(t, back.Landing.Open(), 1, "expected the new land to be followed")
		})
	}
}

func TestState_Apply_after_an_end_that_called_the_landing_off_the_tab_is_left_to_the_next_session(t *testing.T) {
	s := apply(t, landed(ended(0, "s1"))...)

	applyNext(t, s, linked(0, "s2", "dk-1"), asked(0, "s2", "c1"))

	require.Empty(t, s.Landing.Open(), "expected nothing left to type or restart")
	require.Empty(t, s.Landing.DueToClose(), "expected no tab to close")
	require.Equal(t, idleMarks{ended: true}, idleMarksOf(t, s, "s1"), "expected s1 ended, not replaced")
}

func TestState_Apply_the_end_of_a_session_clears_its_waiting_flag_for_good(t *testing.T) {
	done := complete(0, "s1", "")
	cases := []struct {
		name string
		// end ends s1, which is landing and waiting.
		end []log.Line
	}{
		{"its end", []log.Line{ended(0, "s1")}},
		{"the owner's close", []log.Line{done, closedByPage(0, "s1")}},
		{"docket's close of its tab", append(restartedUpToOpening("s1"), closedByDocket(0, "s1"))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			waits := said(0, "s1", waitingState)
			lines := landed(append([]log.Line{waits}, c.end...)...)
			s := apply(t, lines[:5]...)
			before := stacks(s.Shown())
			applyNext(t, s, lines[5:]...)
			atEnd := stacks(s.Shown())
			back := restarted(t, lines...)
			restartedStacks := stacks(back.Shown())
			applyNext(t, back, asked(0, "s1", "c1"))
			askedStacks := stacks(back.Shown())

			applyNext(t, back, waits)

			none := []stack{{session: "s1", cards: []string{}}}
			require.Equal(t, []stack{{session: "s1", waiting: promptedFlag(), cards: []string{}}}, before, "expected s1 flagged before the end")
			require.Equal(t, none, atEnd, "expected no flag once ended")
			require.Equal(t, none, restartedStacks, "expected no flag after a restart")
			require.Equal(t, []stack{{session: "s1", cards: []string{"c1:open"}}}, askedStacks, "expected the old flag not back with the ask")
			require.Equal(t, []stack{{session: "s1", waiting: promptedFlag(), cards: []string{"c1:open"}}}, stacks(back.Shown()),
				"expected the same state said anew to show")
		})
	}
}
