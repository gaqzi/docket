// How the threads docket keeps, those of the current log file, and the session's
// own count of them stand to each other, at a line and after a start.

package board_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// presence is whether s1 is on the page, and whether it is removed.
type presence struct {
	shown      []stack
	removedSeq int
	removed    bool
}

func presenceOf(s *board.State) presence {
	seq, removed := s.RemovedAt("s1")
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
func threadsKept(t *testing.T, s *board.State) map[string][]threadKept {
	t.Helper()
	var sessions []struct {
		ID      string       `json:"ID"`
		Threads []threadKept `json:"Threads"`
	}
	require.NoError(t, json.Unmarshal([]byte(boardText(t, s)), &sessions), "expected the Board to be a list")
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
	_, quoted := s.FinalQuote("s1", "c1")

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
