// How the threads docket keeps, those of the current log file, and the session's
// own count of them stand to each other, at a line and after a start.

package things_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/things"
)

// presence is whether s1 is on the page, and whether it is removed.
type presence struct {
	shown      []stack
	removedSeq int
	removed    bool
}

func presenceOf(s *things.Things) presence {
	seq, removed := s.Session.RemovedAt("s1")
	return presence{stacks(s.Shown()), seq, removed}
}

func TestState_Apply_after_a_start_keeps_a_session_on_the_page_until_both_its_open_threads_are_removed(t *testing.T) {
	cases := []struct {
		name string
		// before is logged when docket starts again, then after it.
		before, then []log.Line
	}{
		{"the first removed after the start", []log.Line{asked(0, "s1", "c1", "c2")},
			[]log.Line{removedCards(0, "s1", `["c1"]`)}},
		{"the first removed before the start", []log.Line{asked(0, "s1", "c1", "c2"), removedCards(0, "s1", `["c1"]`)}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := restarted(t, numbered(c.before...)...)

			applyNext(t, s, c.then...)
			one := presenceOf(s)
			applyNext(t, s, removedCards(0, "s1", `["c2"]`))
			none := presenceOf(s)

			want := []presence{
				{shown: []stack{{session: "s1", cards: []string{"c2:open"}}}},
				{shown: []stack{}, removedSeq: 3, removed: true},
			}
			require.Equal(t, want, []presence{one, none}, "expected s1 gone only once both threads are removed")
		})
	}
}

func TestState_Apply_after_a_start_keeps_a_session_with_one_thread_sent_on_the_page_until_the_other_is_removed(t *testing.T) {
	cases := []struct {
		name string
		// before is logged when docket starts again, then after it.
		before, then []log.Line
	}{
		{"the first sent after the start", []log.Line{asked(0, "s1", "c1", "c2")},
			[]log.Line{answered(0, "c1", "8080"), sentWith(0, "s1", "b1", "c1", "8080", "a")}},
		{"the first sent before the start", []log.Line{asked(0, "s1", "c1", "c2"), answered(0, "c1", "8080"),
			sentWith(0, "s1", "b1", "c1", "8080", "a")}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := restarted(t, numbered(c.before...)...)

			applyNext(t, s, c.then...)
			one := presenceOf(s)
			applyNext(t, s, removedCards(0, "s1", `["c2"]`))
			none := presenceOf(s)

			want := []presence{
				{shown: []stack{{session: "s1", cards: []string{"c2:open"}}}},
				{shown: []stack{}, removedSeq: 4, removed: true},
			}
			require.Equal(t, want, []presence{one, none}, "expected s1 gone only once c2 is removed")
		})
	}
}

// threadKept is a thread as sessions.json holds it.
type threadKept struct {
	ID       string `json:"ID"`
	Question string `json:"Question"`
	Settled  string `json:"Settled"`
	Answer   string `json:"Answer"`
	Reply    string `json:"Reply"`
}

// threadsKept is the threads of each session on the Board of sessions.json.
func threadsKept(t *testing.T, s *things.Things) map[string][]threadKept {
	t.Helper()
	var sessions []struct {
		ID      string       `json:"ID"`
		Threads []threadKept `json:"Threads"`
	}
	require.NoError(t, json.Unmarshal([]byte(boardText(t, s)), &sessions, logjson.Reading), "expected the Board to be a list")
	of := map[string][]threadKept{}
	for _, sess := range sessions {
		of[sess.ID] = sess.Threads
	}
	return of
}

func TestState_Apply_a_removal_withdraws_only_the_kept_threads_it_names_that_are_not_settled(t *testing.T) {
	sentThread := threadKept{ID: "c1", Question: "Which port?", Settled: "sent", Answer: "8080", Reply: "a"}
	open := func(id string) threadKept { return threadKept{ID: id, Question: "Which port?"} }
	gone := func(id string) threadKept { return threadKept{ID: id, Question: "Which port?", Settled: "withdrawn"} }
	cases := []struct {
		name   string
		remove log.Line
		want   []threadKept
	}{
		{"it names the sent one and one open", removedCards(5, "s1", `["c1","c2"]`), []threadKept{sentThread, gone("c2"), open("c3")}},
		{"it has no list", removed(5, "s1"), []threadKept{sentThread, gone("c2"), gone("c3")}},
		{"it names only another session's", removedCards(5, "s1", `["c4"]`), []threadKept{sentThread, open("c2"), open("c3")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, asked(1, "s1", "c1", "c2", "c3"), answered(2, "c1", "8080"), sentWith(3, "s1", "b1", "c1", "8080", "a"),
				asked(4, "s2", "c4"))

			applyNext(t, s, c.remove)

			want := map[string][]threadKept{"s1": c.want, "s2": {open("c4")}}
			require.Equal(t, want, threadsKept(t, s), "expected the kept threads of each session")
		})
	}
}

func TestState_a_thread_neither_settled_nor_of_the_current_file_is_refused_as_already_sent_or_withdrawn(t *testing.T) {
	up := apply(t, asked(1, "s1", "c1"))
	s := loadedWithBoard(t, up, boardText(t, up))

	checked := s.Check(withdrawn(2, "s1", `["c1"]`))
	_, quoted := s.Thread.FinalQuote("s1", "c1")

	want := &log.RefusalError{Kind: log.Conflict, Text: "thread c1 was already sent or withdrawn"}
	require.Equal(t, []error{want, want}, []error{checked, quoted}, "expected the withdrawal and the follow-up of c1 refused")
}

func TestState_Check_counts_the_threads_of_the_first_entry_of_a_session_that_stands_twice_on_the_board(t *testing.T) {
	withdrawnUp := apply(t, asked(1, "s1", "c1"), withdrawn(2, "s1", `["c1"]`))
	sentUp := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "8080"), sentWith(3, "s1", "b1", "c1", "8080", "a"))
	first := strings.Trim(boardText(t, withdrawnUp), "[]")
	second := strings.Trim(boardText(t, sentUp), "[]")
	s := loadedWithBoard(t, sentUp, "["+first+","+second+"]")

	got := s.Check(withdrawn(4, "s1", `["c1"]`))

	want := &log.RefusalError{Kind: log.Conflict, Text: "thread c1 was already withdrawn"}
	require.Equal(t, want, got, "expected the withdrawal of c1 refused by the first entry")
}

func TestState_CheckSame_tells_apart_boards_that_differ_only_in_what_no_state_file_holds(t *testing.T) {
	const unheld = "the state files would lose or change something no state file holds"
	ask := []log.Line{asked(1, "s1", "c1")}
	picks := func(first string) []log.Line {
		return []log.Line{asked(1, "s1", "c1"), answered(2, "c1", first), answered(3, "c1", "9090")}
	}
	run := func(session string) []log.Line {
		return []log.Line{asked(1, "s1", "c1"), runStarted(2, "dk-2", "dk-30", session)}
	}
	cases := []struct {
		name string
		// lines give the state files, and other is told to the second board.
		lines, other []log.Line
		want         string
	}{
		{"the same lines", ask, ask, ""},
		{"a line id", []log.Line{at(1, asked(1, "s1", "c1"))}, []log.Line{at(2, asked(1, "s1", "c1"))}, unheld},
		{"a run mark", run("s9"), run("s8"), unheld},
		{"the undo", picks("8080"), picks("7070"), unheld},
		{"the order of the threads", []log.Line{asked(1, "s1", "c1", "c2")}, []log.Line{asked(1, "s1", "c2", "c1")}, unheld},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := texts(t, apply(t, c.lines...))
			s, other := begun(t, files, c.lines), begun(t, files, c.other)

			err := s.CheckSame(other)

			require.Equal(t, c.want, errorText(err), "expected what CheckSame tells of the two boards")
		})
	}
}

func TestState_ChangedSince_lists_no_session_for_a_run_that_names_none(t *testing.T) {
	s := apply(t, asked(1, "", "c1"), runStarted(2, "dk-2", "dk-30", ""))

	got := s.ChangedSince(1)

	require.Equal(t, things.Snapshot{Seq: 2, Sessions: []things.SessionPart{}}, got, "expected no session changed by the run")
}

func TestState_Apply_refuses_an_unreadable_run_start_that_scheduler_json_has_come_past(t *testing.T) {
	up := apply(t, runStarted(1, "dk-2", "dk-30", "s9"))
	s := loadedWithBoard(t, up, boardText(t, up))

	err := s.Apply(line(1, "scheduler", logline.ActionSchedulerStarted, `{"epic":7}`))

	var refused *log.RefusalError
	require.ErrorAs(t, err, &refused, "expected Apply to refuse the line")
	require.Equal(t, log.Invalid, refused.Kind, "expected the kind of the refusal")
	require.ErrorContains(t, refused, "data of scheduler.started is not valid: ", "expected the reason of the refusal")
}

func TestState_Apply_a_send_that_holds_its_answers_keeps_those_and_not_the_cards(t *testing.T) {
	type keptSend struct {
		threads map[string][]threadKept
		batch   string
	}
	s := apply(t, asked(1, "s1", "c1"), answered(2, "c1", "8080"))

	applyNext(t, s, sentWith(3, "s1", "b1", "c1", "9090", "nine"))
	batch, _ := s.Prompts.Next("s1")

	want := keptSend{
		threads: map[string][]threadKept{"s1": {{ID: "c1", Question: "Which port?", Settled: "sent", Answer: "9090", Reply: "nine"}}},
		batch:   "c1: nine\n",
	}
	require.Equal(t, want, keptSend{threadsKept(t, s), batch.Text}, "expected the answer and reply of the line")
}

// withdrawal is a session asking to withdraw a card.
type withdrawal struct{ session, card string }

// refusals is what each withdrawal would be refused with.
func refusals(s *things.Things, asks []withdrawal) []error {
	var got []error
	for _, w := range asks {
		got = append(got, s.Check(withdrawn(s.Seq()+1, w.session, `["`+w.card+`"]`)))
	}
	return got
}

func TestState_a_start_with_sessions_json_at_its_last_line_gives_the_threads_of_the_current_file_as_they_were(t *testing.T) {
	refusal := func(kind log.RefusalKind, text string) error { return &log.RefusalError{Kind: kind, Text: text} }
	answeredA := func(card string) error {
		return refusal(log.Conflict, "thread "+card+" was already answered: a")
	}
	withdrawnAlready := func(card string) error {
		return refusal(log.Conflict, "thread "+card+" was already withdrawn")
	}
	goneAlready := func(card string) error {
		return refusal(log.Conflict, "thread "+card+" was already sent or withdrawn")
	}
	unknown := func(card string) error { return refusal(log.NotFound, "unknown thread "+card) }
	cases := []struct {
		name string
		// older is the log file before, and file the current one.
		older, file []log.Line
		// asks are of an older, a current settled, a given but gone and a never
		// given card.
		asks []withdrawal
		want []error
	}{
		{"a session that first asks in the file, is sent its answer and is removed",
			[]log.Line{asked(0, "s2", "c1"), answered(0, "c1", "8080"), sentWith(0, "s2", "b1", "c1", "8080", "a")},
			[]log.Line{line(0, "", log.ActionOpened, `{}`), asked(0, "s1", "c2"), answered(0, "c2", "8080"),
				sentWith(0, "s1", "b2", "c2", "8080", "a"), removed(0, "s1")},
			[]withdrawal{{"s2", "c1"}, {"s1", "c2"}, {"s1", "c1"}, {"s1", "c3"}},
			[]error{answeredA("c1"), answeredA("c2"), goneAlready("c1"), unknown("c3")}},
		{"a follow-up of a thread sent in an older file",
			[]log.Line{asked(0, "s1", "c1"), answered(0, "c1", "8080"), sentWith(0, "s1", "b1", "c1", "8080", "a")},
			[]log.Line{line(0, "", log.ActionOpened, `{}`), quotedFollowUp(0, "c2", "Which host?", "c1", "8080"),
				withdrawn(0, "s1", `["c2"]`), asked(0, "s1", "c3"), answered(0, "c3", "8080"),
				sentWith(0, "s1", "b2", "c3", "8080", "a")},
			[]withdrawal{{"s1", "c1"}, {"s1", "c2"}, {"s2", "c1"}, {"s1", "c4"}},
			[]error{answeredA("c1"), withdrawnAlready("c2"), goneAlready("c1"), unknown("c4")}},
		{"a file that starts with the last card given",
			nil,
			[]log.Line{line(0, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":40,"card":"c7","apply":[],"repeats":[]}`),
				asked(0, "s1", "c8"), answered(0, "c8", "8080"), asked(0, "s1", "c9"), withdrawn(0, "s1", `["c9"]`)},
			[]withdrawal{{"s1", "c1"}, {"s1", "c9"}, {"s1", "c7"}, {"s1", "c10"}},
			[]error{goneAlready("c1"), withdrawnAlready("c9"), goneAlready("c7"), unknown("c10")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := numbered(slices.Concat(c.older, c.file)...)
			live := apply(t, lines...)

			back := begun(t, texts(t, live), lines[len(c.older):])

			requireSameBoard(t, live, back, "after a start")
			require.Equal(t, [][]error{c.want, c.want}, [][]error{refusals(live, c.asks), refusals(back, c.asks)},
				"expected the same refusals before and after the start")
		})
	}
}

// quotedFollowUp is a followUp whose line holds the quote of "Which port?" with
// the answer, given as it is written in JSON.
func quotedFollowUp(seq int, id, question, follows, answer string) log.Line {
	l := followUp(seq, id, question, follows)
	l.Data = jsontext.Value(strings.Replace(string(l.Data), `}]}`, `,"quoted":{"question":"Which port?","answer":"`+answer+`"}}]}`, 1))
	return l
}

// followUp is an asks.posted line of one card that follows another of s1.
func followUp(seq int, id, question, follows string) log.Line {
	return line(seq, "s1", "asks.posted", `{"format":"kind-follows","kind":"story","project":"/work/shop","source":"story-1","briefing":"`+briefing+`","asks":[`+
		strings.TrimSuffix(ask(id, question), "}")+`,"follows":"`+follows+`"}]}`)
}
