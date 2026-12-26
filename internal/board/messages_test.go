package board_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// messaged is the page's message to the session.
func messaged(seq int, session, batch, text string) log.Line {
	return line(seq, "p1", board.ActionMessaged, `{"session":"`+session+`","batch":"`+batch+`","text":"`+text+`"}`)
}

// messagedLine is what the Work tab draws a session's line with messages from,
// and what a claim and a message to it are answered by.
type messagedLine struct {
	name, project string
	messages      []board.Message
	// refusal is why a message is refused, "" when one is taken.
	refusal string
	next    board.Batch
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
	got.next, _ = s.NextBatch(session)
	return got
}

// waiting is the line of s1 in /work/shop with its one message, b1, not picked
// up.
func waiting(name, refusal string) messagedLine {
	return messagedLine{name: name, project: "/work/shop", refusal: refusal,
		messages: []board.Message{{Batch: "b1", Text: "Continue"}},
		next:     board.Batch{ID: "b1", Text: "Continue", Kind: "message"}}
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
			require.Equal(t, "b2", restarted.NextBatchID(), "expected the batch ids to go on from the message's")
		})
	}
}

func TestState_CheckMessage_refuses_a_session_over_and_then_linked_to_a_tab(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		over log.Line
	}{
		{"its tab closed", closedByPage(2, "s1")},
		{"ended", ended(2, "s1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, said(1, "s1", `{"status":"busy","project":"/work/shop"}`), c.over,
				opened(3, "p1", "dk-1"), linked(4, "s1", "dk-1"))

			err := s.CheckMessage("s1")

			require.ErrorContains(t, err, "session s1 has ended", "expected the message to be refused")
		})
	}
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

func TestState_Apply_refuses_a_claim_line_of_a_format_it_cannot_read(t *testing.T) {
	t.Parallel()
	const notMessage = `data of batch.claimed has the format "kind"`
	cases := []struct {
		name, data, want string
	}{
		{"a format it does not know", `{"batch":"b1","format":"nope"}`, `data of batch.claimed has an unknown format "nope"`},
		{"the format of another line", `{"batch":"b1","format":"change"}`, `data of batch.claimed has an unknown format "change"`},
		{"the format kind with no kind", `{"batch":"b1","format":"kind"}`, notMessage},
		{"the format kind with another kind", `{"batch":"b1","format":"kind","kind":"answers"}`, notMessage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, messaged(1, "s1", "b1", "Continue"))

			err := s.Apply(line(2, "s1", board.ActionClaimed, c.data))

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
