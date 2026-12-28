package board_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session"
	"docket/internal/thread"
)

// messaged is the page's message to the session.
func messaged(seq int, session, batch, text string) log.Line {
	return line(seq, "p1", logline.ActionMessaged, `{"session":"`+session+`","batch":"`+batch+`","text":"`+text+`"}`)
}

// messagedLine is what the Work tab draws a session's line with messages from,
// and what a claim and a message to it are answered by.
type messagedLine struct {
	name, project string
	messages      []session.Message
	// refusal is why a message is refused, "" when one is taken.
	refusal string
	next    session.Batch
}

func messagedLineOf(s *board.State, session string) messagedLine {
	got := messagedLine{name: s.Name(session)}
	for _, view := range s.Shown().Sessions {
		if view.Session == session {
			got.project, got.messages = view.Project, view.Messages
		}
	}
	if err := s.CheckMessage(session); err != nil {
		got.refusal = err.Error()
	}
	got.next, _ = s.Prompts.NextBatch(session)
	return got
}

// waiting is the line of s1 in /work/shop with its one message, b1, not picked
// up.
func waiting(name, refusal string) messagedLine {
	return messagedLine{name: name, project: "/work/shop", refusal: refusal,
		messages: []session.Message{{Batch: "b1", Text: "Continue"}},
		next:     session.Batch{ID: "b1", Text: "Continue", Kind: "message"}}
}

// newLogFile takes s on in a new log file as docket does, with the lines that
// take out what is over with, and returns the lines of that file.
func newLogFile(t *testing.T, s *board.State, o outside) []log.Line {
	t.Helper()
	lines := []log.Line{line(s.Seq()+1, "", log.ActionOpened, `{}`)}
	require.NoError(t, s.Apply(lines[0]), "expected a new log file")
	for _, e := range s.Leaving(o.board()) {
		data, err := json.Marshal(e.Data)
		require.NoError(t, err, "expected the data of %s to encode", e.Action)
		l := line(s.Seq()+1, e.Session, e.Action, string(data))
		require.NoError(t, s.Apply(l), "expected %s to apply", e.Action)
		lines = append(lines, l)
	}
	return lines
}

// restartedOnNewFile is the board of the lines once docket has gone on in a new
// log file, and the board a restart then gives on its state files and that file.
func restartedOnNewFile(t *testing.T, o outside, lines []log.Line) (live, restarted *board.State) {
	t.Helper()
	live = apply(t, lines...)
	file := newLogFile(t, live, o)
	return live, begun(t, texts(t, live), file)
}

func TestState_a_new_log_file_keeps_what_shows_a_message_not_picked_up(t *testing.T) {
	t.Parallel()
	const (
		busy = `{"status":"busy","project":"/work/shop"}`
		idle = `{"status":"idle","project":"/work/shop"}`
	)
	const ended1 = "session s1 has ended"
	message := func(seq int) log.Line { return messaged(seq, "s1", "b1", "Continue") }
	runs := []string{"s1"}
	cases := []struct {
		name  string
		lines []log.Line
		runs  []string
		want  messagedLine
	}{
		{"its last state, running", []log.Line{said(1, "s1", busy), message(2)}, runs, waiting("", "")},
		{"its last state, not running", []log.Line{said(1, "s1", busy), message(2)}, nil, waiting("", "")},
		{"a state after the message", []log.Line{said(1, "s1", busy), message(2), said(3, "s1", idle)}, nil, waiting("", "")},
		{"its last name, running", []log.Line{said(1, "s1", busy), called(2, "s1", "Plan"), called(3, "s1", "Fix fonts"), message(4)},
			runs, waiting("Fix fonts", "")},
		{"its last name, not running", []log.Line{said(1, "s1", busy), message(2), called(3, "s1", "Fix fonts")},
			nil, waiting("Fix fonts", "")},
		{"only its asks", []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), message(3)}, nil, waiting("", "")},
		{"an end, running", []log.Line{said(1, "s1", busy), message(2), ended(3, "s1")}, runs, waiting("", ended1)},
		{"an end, not running", []log.Line{said(1, "s1", busy), message(2), ended(3, "s1")}, nil, waiting("", ended1)},
		{"a close", []log.Line{said(1, "s1", busy), message(2), closedByPage(3, "s1")}, nil, waiting("", ended1)},
		{"an end after its last ask", []log.Line{asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`), message(3), ended(4, "s1")},
			nil, waiting("", ended1)},
		{"a state after an end", []log.Line{said(1, "s1", busy), message(2), ended(3, "s1"), said(4, "s1", idle)},
			nil, waiting("", "")},
		{"an ask after a removal", []log.Line{said(1, "s1", busy), removed(2, "s1"), asked(3, "s1", "c1"),
			withdrawn(4, "s1", `["c1"]`), message(5)}, nil, waiting("", "")},
		{"a replacement", []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1"), said(3, "s1", busy), message(4),
			requested(5, "s1"), typed(6, "s1"), complete(7, "s1", "go on"), opening(8, "s1", "dk-2"), opened(9, "s1", "dk-2"),
			closedByDocket(10, "s1"), replacedBy(11, "s1", "dk-2"), ended(12, "s1")},
			nil, waiting("", "session s1 was replaced")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			live, restarted := restartedOnNewFile(t, outside{runs: c.runs}, c.lines)

			require.Equal(t, []messagedLine{c.want, c.want},
				[]messagedLine{messagedLineOf(live, "s1"), messagedLineOf(restarted, "s1")},
				"expected the new log file, then a restart on it, to show the message")
			requireSameBoard(t, live, restarted, "after a restart on the new log file")
		})
	}
}

// allTexts is the texts of the state files, one after another.
func allTexts(t *testing.T, s *board.State) string {
	t.Helper()
	return string(slices.Concat(slices.Collect(maps.Values(texts(t, s)))...))
}

func TestState_a_new_log_file_does_not_keep_a_message_claimed_or_dropped(t *testing.T) {
	t.Parallel()
	const busy = `{"status":"busy","project":"/work/shop"}`
	message := messaged(2, "s1", "b1", "Continue")
	cases := []struct {
		name  string
		lines []log.Line
		runs  []string
	}{
		{"claimed, running", []log.Line{said(1, "s1", busy), message, claimedMessage(3, "s1", "b1")}, []string{"s1"}},
		{"claimed, not running", []log.Line{said(1, "s1", busy), message, claimedMessage(3, "s1", "b1")}, nil},
		{"dropped by a remove, running", []log.Line{said(1, "s1", busy), message, removed(3, "s1")}, []string{"s1"}},
		{"dropped by a remove naming no card", []log.Line{asked(1, "s1", "c1"), message, removedCards(3, "s1", `[]`), withdrawn(4, "s1", `["c1"]`)}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			live, restarted := restartedOnNewFile(t, outside{runs: c.runs}, c.lines)

			require.NotContains(t, allTexts(t, live), "Continue", "expected the message in no state file")
			require.Empty(t, messagedLineOf(restarted, "s1").messages, "expected no message after a restart")
			require.Equal(t, "b2", restarted.Prompts.NextBatchID(), "expected the batch ids to go on from the message's")
		})
	}
}

// refusalOf is err as a refusal, nil for no error.
func refusalOf(t *testing.T, err error) *log.RefusalError {
	t.Helper()
	if err == nil {
		return nil
	}
	var refusal *log.RefusalError
	require.ErrorAs(t, err, &refusal, "expected a RefusalError")
	return refusal
}

func unknownSession() *log.RefusalError {
	return &log.RefusalError{Kind: log.NotFound, Text: "unknown session s1"}
}

func overSession(how string) *log.RefusalError {
	return &log.RefusalError{Kind: log.Conflict, Text: "session s1 " + how}
}

func TestState_CheckMessage(t *testing.T) {
	t.Parallel()
	busy, idle := said(0, "s1", busyState), said(0, "s1", idleState)
	ask, end, remove := asked(0, "s1", "c1"), ended(0, "s1"), removed(0, "s1")
	tab := []log.Line{opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1")}
	replaced := append(landing("s1"), busy, complete(0, "s1", "go on"), opening(0, "s1", "dk-2"), opened(0, "s1", "dk-2"),
		closedByDocket(0, "s1"), replacedBy(0, "s1", "dk-2"))
	closed := append(landing("s1"), complete(0, "s1", ""), idle, closedByPage(0, "s1"))
	cases := []struct {
		name  string
		lines []log.Line
		want  *log.RefusalError
	}{
		{"never heard of", nil, unknownSession()},
		{"never heard of, its end posted", []log.Line{end}, unknownSession()},
		{"only linked", tab, unknownSession()},
		{"removed", []log.Line{ask, remove}, unknownSession()},
		{"removed, then posting a state", []log.Line{ask, remove, busy}, unknownSession()},
		{"removed and ended", []log.Line{ask, remove, end}, unknownSession()},
		{"removed after its end, then posting a state", []log.Line{idle, end, removedCards(0, "s1", `[]`), idle}, unknownSession()},
		{"replaced", replaced, overSession("was replaced")},
		{"replaced, its end posted", append(replaced[:len(replaced):len(replaced)], end), overSession("was replaced")},
		{"ended with a thread", []log.Line{ask, end}, overSession("has ended")},
		{"ended with no thread", []log.Line{busy, end}, overSession("has ended")},
		{"its tab closed", closed, overSession("has ended")},
		{"ended, then linked to a tab", append([]log.Line{busy, end}, tab...), overSession("has ended")},
		{"its tab closed, then linked to another", append(closed[:len(closed):len(closed)], opened(0, "p1", "dk-3"), linked(0, "s1", "dk-3")),
			overSession("has ended")},
		{"its tab closed while not on the board, then linked to a tab",
			append([]log.Line{busy, closedByPage(0, "s1")}, tab...), overSession("has ended")},
		{"busy", []log.Line{busy}, nil},
		{"waiting", []log.Line{said(0, "s1", waitingState)}, nil},
		{"asked, with no state", []log.Line{ask}, nil},
		{"ended, then posting a state", []log.Line{busy, end, busy}, nil},
		{"ended, then posting an ask", []log.Line{busy, end, ask}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t)
			applyNext(t, s, c.lines...)

			err := s.CheckMessage("s1")

			require.Equal(t, c.want, refusalOf(t, err), "expected whether a message to s1 is taken")
		})
	}
}

// leftData is the session and data of each session.left line among the lines.
func leftData(lines []log.Line) []string {
	data := []string{}
	for _, l := range lines {
		if l.Action == logline.ActionSessionLeft {
			data = append(data, l.Session+" "+string(l.Data))
		}
	}
	return data
}

// runsAgain has s1 post that it is idle once its session.left line is in file.
type runsAgain func(t *testing.T, s *board.State, file []log.Line) (back *board.State, leftAgain []string)

func onTheRunningDocket(t *testing.T, s *board.State, _ []log.Line) (*board.State, []string) {
	t.Helper()
	applyNext(t, s, said(0, "s1", idleState))
	return s, nil
}

func afterARestart(t *testing.T, s *board.State, file []log.Line) (*board.State, []string) {
	t.Helper()
	back := begun(t, texts(t, s), file)
	applyNext(t, back, said(0, "s1", idleState))
	return back, nil
}

func afterLeavingAgain(t *testing.T, s *board.State, _ []log.Line) (*board.State, []string) {
	t.Helper()
	applyNext(t, s, said(0, "s1", idleState))
	again := leftData(newLogFile(t, s, outside{}))
	applyNext(t, s, said(0, "s1", idleState))
	return s, again
}

func TestState_CheckMessage_after_a_session_left_and_runs_again(t *testing.T) {
	t.Parallel()
	const (
		leftRemovedData = `s1 {"format":"removed","removed":true}`
		leftPlainData   = `s1 {}`
	)
	dismiss := removedCards(0, "s1", `[]`)
	cases := []struct {
		name string
		// after follows the message to s1 and its end, and left is its
		// session.left line.
		after []log.Line
		left  string
		then  runsAgain
		// leftAgain is the line of a second leaving, and posted follows it all.
		leftAgain []string
		posted    []log.Line
		want      *log.RefusalError
	}{
		{"removed", []log.Line{dismiss}, leftRemovedData, onTheRunningDocket, nil, nil, unknownSession()},
		{"removed, after a restart", []log.Line{dismiss}, leftRemovedData, afterARestart, nil, nil, unknownSession()},
		{"removed with its thread", []log.Line{asked(0, "s1", "c1"), removed(0, "s1")}, leftRemovedData,
			onTheRunningDocket, nil, nil, unknownSession()},
		{"removed, left again with another new log file", []log.Line{dismiss}, leftRemovedData,
			afterLeavingAgain, []string{leftPlainData}, nil, unknownSession()},
		{"removed, once it posts a new ask", []log.Line{dismiss}, leftRemovedData,
			onTheRunningDocket, nil, []log.Line{asked(0, "s1", "c1")}, nil},
		{"not removed", []log.Line{claimedMessage(0, "s1", "b1")}, leftPlainData, onTheRunningDocket, nil, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t)
			applyNext(t, s, append([]log.Line{said(0, "s1", idleState), messaged(0, "s1", "b1", "Continue"), ended(0, "s1")}, c.after...)...)
			file := newLogFile(t, s, outside{})

			back, leftAgain := c.then(t, s, file)
			applyNext(t, back, c.posted...)

			require.Equal(t, []string{c.left}, leftData(file), "expected s1 to leave with the new log file")
			require.Equal(t, c.leftAgain, leftAgain, "expected what a second leaving says of s1")
			require.Equal(t, c.want, refusalOf(t, back.CheckMessage("s1")), "expected whether a message to s1 is taken")
		})
	}
}

func TestState_NextBatch_gives_a_resumed_session_the_message_from_before_its_end(t *testing.T) {
	t.Parallel()
	s := apply(t, said(1, "s1", busyState), messaged(2, "s1", "b1", "Continue"), ended(3, "s1"))
	got, waits := s.Prompts.NextBatch("s1")

	applyNext(t, s, claimedMessage(0, "s1", "b1"))

	require.True(t, waits, "expected a batch for s1")
	require.Equal(t, session.Batch{ID: "b1", Text: "Continue", Kind: "message"}, got, "expected the message")
	require.Equal(t, overSession("has ended"), refusalOf(t, s.CheckMessage("s1")), "expected no new message taken")
}

// claimAll claims for the session, as docket does, until no batch waits, and
// returns each batch and the data of its claim's line.
func claimAll(t *testing.T, s *board.State, id string) ([]session.Batch, []logline.Claimed) {
	t.Helper()
	batches, data := []session.Batch{}, []logline.Claimed{}
	for batch, waits := s.Prompts.NextBatch(id); waits; batch, waits = s.Prompts.NextBatch(id) {
		claim := logline.ClaimedOf(batch.ID, batch.Kind)
		text, err := json.Marshal(claim)
		require.NoError(t, err, "expected the claim to encode")
		applyNext(t, s, line(0, id, logline.ActionClaimed, string(text)))
		batches, data = append(batches, batch), append(data, claim)
	}
	return batches, data
}

func TestState_NextBatch_gives_messages_and_answers_one_at_a_time_in_the_order_sent(t *testing.T) {
	t.Parallel()
	s := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "8080"), messaged(3, "s1", "b1", "First"),
		sentWith(4, "s1", "b2", "c1", "8080", "a"), messaged(5, "s1", "b3", "Second"))

	batches, data := claimAll(t, s, "s1")

	require.Equal(t, []session.Batch{{ID: "b1", Text: "First", Kind: "message"}, {ID: "b2", Text: "c1: a\n"},
		{ID: "b3", Text: "Second", Kind: "message"}}, batches, "expected each batch in the order sent")
	require.Equal(t, []logline.Claimed{{Batch: "b1", Format: "kind", Kind: "message"}, {Batch: "b2"},
		{Batch: "b3", Format: "kind", Kind: "message"}}, data, "expected the claim of a message to name its kind")
	require.True(t, s.Knows("s1"), "expected s1 known, so that it is told there is nothing left")
}

func TestState_LastChange_never_takes_a_message_back(t *testing.T) {
	t.Parallel()
	s := apply(t, said(1, "s1", busyState), messaged(2, "s1", "b1", "Continue"))

	_, undoable := s.Thread.LastChange()
	got, waits := s.Prompts.NextBatch("s1")

	require.False(t, undoable, "expected nothing to undo")
	require.True(t, waits, "expected the message still to wait")
	require.Equal(t, session.Batch{ID: "b1", Text: "Continue", Kind: "message"}, got, "expected the message")
}

// sessionMessages is a shown session and its messages.
type sessionMessages struct {
	session  string
	messages []session.Message
}

func messagesOf(v board.View) []sessionMessages {
	got := []sessionMessages{}
	for _, s := range v.Sessions {
		got = append(got, sessionMessages{s.Session, s.Messages})
	}
	return got
}

// twoMessaged is s1, which has a thread, and s2, which has none and is busy,
// with two messages to s1 and one to s2.
func twoMessaged() []log.Line {
	return numbered(asked(0, "s1", "c1"), said(0, "s2", busyState), messaged(0, "s1", "b1", "One"),
		messaged(0, "s1", "b2", `Two\nlines`), messaged(0, "s2", "b3", "Three"))
}

func TestState_Shown_lists_each_sessions_messages_not_claimed(t *testing.T) {
	t.Parallel()
	s := apply(t, twoMessaged()...)

	whole, all := s.Shown(), s.ChangedSince(0)

	ofS2 := []session.Message{{Batch: "b3", Text: "Three"}}
	want := []sessionMessages{{"s1", []session.Message{{Batch: "b1", Text: "One"}, {Batch: "b2", Text: "Two\nlines"}}}, {"s2", ofS2}}
	require.Equal(t, want, messagesOf(whole), "expected the messages on the whole board")
	require.Equal(t, want, messagesOf(all), "expected the messages in every change")
	require.Equal(t, board.SessionView{Session: "s2", Project: "/work/shop", Cards: []thread.Card{}, Messages: ofS2},
		whole.Sessions[1], "expected s2, with no thread, listed though not idle")
}

func TestState_Shown_gives_the_change_id_a_message_was_sent_with(t *testing.T) {
	t.Parallel()
	lines := []log.Line{said(1, "s1", busyState), changed(messaged(2, "s1", "b1", "One"), "p1:2"), messaged(3, "s1", "b2", "Two")}

	live, back := apply(t, lines...), restarted(t, lines...)
	_, onNewFile := restartedOnNewFile(t, outside{}, lines)

	want := []sessionMessages{{"s1", []session.Message{{Batch: "b1", Text: "One", Change: "p1:2"}, {Batch: "b2", Text: "Two"}}}}
	require.Equal(t, [][]sessionMessages{want, want, want},
		[][]sessionMessages{messagesOf(live.Shown()), messagesOf(back.Shown()), messagesOf(onNewFile.Shown())},
		"expected the messages at once, after a restart and after one on a new log file")
}

func TestState_ChangedSince_lists_a_session_when_a_message_of_it_is_added_claimed_or_dropped(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		act  log.Line
		want []sessionMessages
	}{
		{"added", messaged(6, "s2", "b4", "Four"),
			[]sessionMessages{{"s2", []session.Message{{Batch: "b3", Text: "Three"}, {Batch: "b4", Text: "Four"}}}}},
		{"one of two claimed", claimedMessage(6, "s1", "b1"),
			[]sessionMessages{{"s1", []session.Message{{Batch: "b2", Text: "Two\nlines"}}}}},
		{"the last claimed", claimedMessage(6, "s2", "b3"), []sessionMessages{{session: "s2"}}},
		{"dropped", removedCards(6, "s1", `[]`), []sessionMessages{{session: "s1"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := append(twoMessaged(), c.act)

			live, back := apply(t, lines...), restarted(t, lines...)

			require.Equal(t, [][]sessionMessages{c.want, c.want},
				[][]sessionMessages{messagesOf(live.ChangedSince(5)), messagesOf(back.ChangedSince(5))},
				"expected the changes since the act, also after a restart")
		})
	}
}

func TestState_Shown_lists_an_ended_session_with_no_threads_while_it_has_a_message(t *testing.T) {
	t.Parallel()
	s := apply(t, at(42, said(1, "s1", idleState)), messaged(2, "s1", "b1", "Continue"), ended(3, "s1"))
	kept := s.Shown().Sessions

	applyNext(t, s, claimedMessage(0, "s1", "b1"))

	require.Equal(t, []board.SessionView{{Session: "s1", Project: "/work/shop", Cards: []thread.Card{},
		Messages: []session.Message{{Batch: "b1", Text: "Continue"}}}}, kept, "expected s1 listed while the message waits")
	require.Equal(t, []board.SessionView{}, s.Shown().Sessions, "expected s1 gone once it is claimed")
}

func TestState_ChangedSince_lists_an_idle_session_with_a_message_as_no_longer_idle_once_it_ends(t *testing.T) {
	t.Parallel()
	s := apply(t, at(42, said(1, "s1", idleState)), messaged(2, "s1", "b1", "Continue"), ended(3, "s1"))

	got := s.ChangedSince(2).Sessions

	require.Equal(t, []board.SessionView{{Session: "s1", Project: "/work/shop", Cards: []thread.Card{},
		Messages: []session.Message{{Batch: "b1", Text: "Continue"}}}}, got, "expected s1 with no idle time")
}

func TestState_a_remove_drops_the_sessions_messages(t *testing.T) {
	t.Parallel()
	ask, busy := asked(0, "s1", "c1"), said(0, "s1", busyState)
	message := messaged(0, "s1", "b1", "Continue")
	dismiss, remove := removedCards(0, "s1", `[]`), removed(0, "s1")
	cases := []struct {
		name   string
		given  []log.Line
		remove log.Line
		listed []sessionMessages
		stacks []idleStack
		// knows says whether a claim is answered as nothing waiting rather than
		// as an unknown session.
		knows bool
		want  *log.RefusalError
	}{
		{"naming no card, with an open thread", []log.Line{ask, message}, dismiss,
			[]sessionMessages{{session: "s1"}}, []idleStack{{"s1", 0, []string{"c1:open"}}}, true, nil},
		{"naming no card, with no open thread", []log.Line{busy, message}, dismiss,
			[]sessionMessages{}, []idleStack{}, false, unknownSession()},
		{"naming no card, with neither thread nor state", []log.Line{busy, message, ended(0, "s1")}, dismiss,
			[]sessionMessages{}, []idleStack{}, false, unknownSession()},
		{"with no list", []log.Line{ask, message}, remove,
			[]sessionMessages{}, []idleStack{}, true, unknownSession()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := numbered(append(c.given[:len(c.given):len(c.given)], c.remove)...)
			s := apply(t, lines[:len(lines)-1]...)
			removable := s.Removable("s1")
			applyNext(t, s, c.remove)

			back := restarted(t, lines...)
			_, waits := back.Prompts.NextBatch("s1")

			require.True(t, removable, "expected s1 to have something to remove")
			require.Equal(t, c.listed, messagesOf(s.Shown()), "expected the sessions listed, with no messages")
			require.Equal(t, c.stacks, idleStacks(s.Shown()), "expected the threads left")
			require.False(t, waits, "expected no message to claim")
			require.Equal(t, c.knows, back.Knows("s1"), "expected whether the board holds s1")
			require.Equal(t, c.want, refusalOf(t, back.CheckMessage("s1")), "expected whether a later message is taken")
		})
	}
}

func TestState_NextBatch_gives_an_answer_already_sent_after_a_remove_that_drops_the_message(t *testing.T) {
	t.Parallel()
	s := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "8080"), messaged(3, "s1", "b1", "Continue"),
		sentWith(4, "s1", "b2", "c1", "8080", "a"), removed(5, "s1"))

	batches, _ := claimAll(t, s, "s1")

	require.Equal(t, []session.Batch{{ID: "b2", Text: "c1: a\n"}}, batches, "expected the answer and no message")
	require.True(t, s.Knows("s1"), "expected s1 known, so that it is told there is nothing left")
}

func TestState_NextBatch_gives_the_message_once_on_a_start_over_older_lines_and_messaged_ones(t *testing.T) {
	t.Parallel()
	lines := numbered(said(0, "s1", idleState), asked(0, "s1", "c1"), answered(0, "c1", "8080"), sent(0, "s1", "b1"),
		claimed(0, "s1", "b1"), messaged(0, "s1", "b2", "Stop"), claimedMessage(0, "s1", "b2"), messaged(0, "s1", "b3", "Continue"))
	s := apply(t, lines...)

	first, _ := claimAll(t, s, "s1")
	back := restarted(t, append(lines, claimedMessage(len(lines)+1, "s1", "b3"))...)
	second, _ := claimAll(t, back, "s1")

	require.Equal(t, []session.Batch{{ID: "b3", Text: "Continue", Kind: "message"}}, first, "expected the one message not claimed")
	require.Equal(t, []session.Batch{}, second, "expected nothing handed out again after a restart")
	require.True(t, back.Knows("s1"), "expected s1 known, so that it is told there is nothing left")
}

// The send's line is in the closed file, so the state file alone holds the
// answer.
func TestState_NextBatch_gives_an_answer_waiting_in_answers_of_format_2_before_a_message_sent_then(t *testing.T) {
	t.Parallel()
	live := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "Port 8080"), sentWith(3, "s1", "b1", "c1", "Port 8080", "Port 8080"))
	file := newLogFile(t, live, outside{})
	files := texts(t, live)
	files["answers"] = []byte(`{"format":2,"seq":` + strconv.Itoa(file[0].Seq) +
		`,"state":{"Last":1,"Waiting":[{"ID":"b1","Session":"s1","Text":"c1: Port 8080\n"}]}}` + "\n")
	s := begun(t, files, file)
	refused := s.CheckMessage("s1")
	applyNext(t, s, messaged(0, "s1", s.Prompts.NextBatchID(), "Continue"))

	batches, _ := claimAll(t, s, "s1")

	require.NoError(t, refused, "expected a message to s1 to be taken")
	require.Equal(t, []session.Batch{{ID: "b1", Text: "c1: Port 8080\n"}, {ID: "b2", Text: "Continue", Kind: "message"}},
		batches, "expected the answer, then the message")
}

func TestState_DueClosing_leaves_the_tab_of_a_session_that_picked_up_a_message_since_its_land_was_asked(t *testing.T) {
	t.Parallel()
	const (
		busy    = `{"status":"busy","project":"/work/shop"}`
		landing = `{"status":"idle","lastPrompt":"land the plane. Write to /log/handovers/s1.md","project":"/work/shop"}`
	)
	message, claim := messaged(0, "s1", "b1", "Continue"), claimedMessage(0, "s1", "b1")
	working, request, typing := said(0, "s1", busy), requested(0, "s1"), typed(0, "s1")
	due := board.Closing{Session: "s1", Window: "window:w1", Seq: 8}
	cases := []struct {
		name string
		// lines are those of the land and the message, in order.
		lines []log.Line
		want  board.Closing
		due   bool
	}{
		{"sent before the land, claimed after it was typed", []log.Line{message, request, typing, claim, working}, board.Closing{}, false},
		{"sent and claimed while the land was typed", []log.Line{request, message, claim, typing, working}, board.Closing{}, false},
		{"sent and claimed before the land", []log.Line{message, claim, working, request, typing}, due, true},
		{"an answer claimed after the land was typed", []log.Line{asked(0, "s1", "c1"), answered(0, "c1", "8080"),
			sent(0, "s1", "b1"), request, typing, claimed(0, "s1", "b1"), working}, due, true},
		{"another session picked up a message since", []log.Line{asked(0, "s2", "c1"), messaged(0, "s2", "b1", "Continue"),
			working, request, typing, claimedMessage(0, "s2", "b1"), working}, due, true},
		{"typed with no request logged, as in an older log, and no message picked up", []log.Line{typing},
			board.Closing{Session: "s1", Window: "window:w1", Seq: 4}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			history := append([]log.Line{opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1"), working}, c.lines...)
			s := apply(t, numbered(append(history, complete(0, "s1", ""), said(0, "s1", landing))...)...)

			got, isDue := s.DueClosing("s1")

			require.Equal(t, c.due, isDue, "expected whether the close is due")
			require.Equal(t, c.want, got, "expected the closing of s1")
		})
	}
}

func TestState_Apply_refuses_a_claim_or_message_line_of_a_format_it_cannot_read(t *testing.T) {
	t.Parallel()
	const notMessage = `data of batch.claimed has the format "kind"`
	cases := []struct {
		name, action, data, want string
	}{
		{"a format it does not know", logline.ActionClaimed, `{"batch":"b1","format":"nope"}`, `data of batch.claimed has an unknown format "nope"`},
		{"the format of another line", logline.ActionClaimed, `{"batch":"b1","format":"change"}`, `data of batch.claimed has an unknown format "change"`},
		{"the format kind with no kind", logline.ActionClaimed, `{"batch":"b1","format":"kind"}`, notMessage},
		{"the format kind with another kind", logline.ActionClaimed, `{"batch":"b1","format":"kind","kind":"answers"}`, notMessage},
		{"a message of a format it does not know", logline.ActionMessaged,
			`{"change":"p1:1","format":"nope","session":"s1","batch":"b2","text":"Continue"}`, `data of session.messaged has an unknown format "nope"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, messaged(1, "s1", "b1", "Continue"))

			err := s.Apply(line(2, "s1", c.action, c.data))

			require.ErrorContains(t, err, c.want, "expected the line refused")
		})
	}
}

// A claim that marks nothing must not move the seq of sessions.json.
func TestState_Apply_leaves_sessions_json_as_it_was_for_answers_claimed_by_a_session_with_no_state(t *testing.T) {
	t.Parallel()
	s := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "8080"), sent(3, "s1", "b1"))
	before := string(texts(t, s)["sessions"])

	require.NoError(t, s.Apply(claimed(4, "s1", "b1")), "expected the claim to apply")

	require.Equal(t, before, string(texts(t, s)["sessions"]), "expected sessions.json untouched by the claim")
}
