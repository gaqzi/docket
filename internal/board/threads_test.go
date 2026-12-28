// How the threads docket keeps, those of the current log file, and the session's
// own count of them stand to each other, at a line and after a start.

package board_test

import (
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
