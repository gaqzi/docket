package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread"
)

// A new file may not hold what a removal or a close written after it needs.
// What the session last said goes all the same, as the running docket has
// forgotten it.
func TestState_Apply_a_removal_or_a_close_of_an_unknown_session_only_forgets_what_it_said(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		line log.Line
		// removedSeq and changed are what the page is told of the line.
		removedSeq int
		changed    []board.SessionView
	}{
		{"a removal", removed(9, "s1"), 9, []board.SessionView{{Session: "s1", Cards: []thread.Card{}, Removed: true}}},
		{"a close", closedByPage(9, "s1"), 0, []board.SessionView{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, said(1, "s1", `{"status":"waiting","waitingFor":"input needed"}`))
			want := shownOf(s, []string{"s1"})["s1"]
			want.state, want.hasState = logline.SessionState{}, false
			want.removedSeq = c.removedSeq

			err := s.Apply(c.line)

			require.NoError(t, err, "expected Apply to take the line")
			require.Equal(t, want, shownOf(s, []string{"s1"})["s1"], "expected only what the session said to be forgotten")
			require.False(t, s.Session.EndedSince("s1", 0), "expected no end of the session")
			require.Equal(t, c.changed, s.ChangedSince(8).Sessions, "expected the page to be told of a removal alone")
		})
	}
}

// A new file may name a removal and nothing else of its session.
func TestState_Apply_a_removal_of_a_session_it_knows_nothing_of_keeps_it_removed_until_it_asks(t *testing.T) {
	t.Parallel()
	s := apply(t, removed(1, "s1"))

	require.NoError(t, s.Apply(said(2, "s1", `{"status":"idle","project":"/work/shop"}`)), "expected the state to apply")
	removedAt, isRemoved := s.Session.RemovedAt("s1")
	idle := s.Shown().Sessions
	require.NoError(t, s.Apply(asked(3, "s1", "c1")), "expected the ask to apply")
	_, stillRemoved := s.Session.RemovedAt("s1")
	back := s.Shown().Sessions

	require.True(t, isRemoved, "expected s1 to stay removed")
	require.Equal(t, 1, removedAt, "expected s1 removed by the line at seq 1")
	require.Empty(t, idle, "expected no stack of the removed session once idle")
	require.False(t, stillRemoved, "expected s1 no longer removed once it asks")
	require.Len(t, back, 1, "expected the ask to bring s1 back")
}

// A new file may name a close of a session no other row puts on the board.
func TestState_Apply_a_close_of_a_session_not_on_the_board_shows_it_ended_once_idle(t *testing.T) {
	t.Parallel()
	idle := timed(said(2, "s1", `{"status":"idle","project":"/work/shop"}`))[0]

	s := apply(t, closedByPage(1, "s1"), idle)

	want := []board.SessionView{{Session: "s1", Project: "/work/shop", Cards: []thread.Card{}, IdleSince: minute(2).UnixMilli(), Ended: true}}
	require.Equal(t, want, s.Shown().Sessions, "expected s1 flagged and ended")
	require.False(t, s.Session.EndedSince("s1", 0), "expected no end of the session")
}

// A new file may name a close without the start of the tab or the land.
func TestState_Apply_a_close_with_no_typed_land_ends_a_session_on_the_board(t *testing.T) {
	t.Parallel()
	waiting := said(1, "s1", `{"status":"waiting","waitingFor":"input needed"}`)
	cases := []struct {
		name  string
		lines []log.Line
		line  log.Line
	}{
		{"a session with no tab", []log.Line{waiting, asked(2, "s1", "c1")}, closedByPage(9, "s1")},
		{"a session with a tab", []log.Line{waiting, opened(2, "p1", "dk-1"), linked(3, "s1", "dk-1")}, closedByDocket(9, "s1")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)
			want := shownOf(s, []string{"s1"})["s1"]
			want.state, want.hasState = logline.SessionState{}, false
			want.stack.Waiting, want.stack.Ended = nil, true

			err := s.Apply(c.line)

			require.NoError(t, err, "expected Apply to take the line")
			require.Equal(t, want, shownOf(s, []string{"s1"})["s1"], "expected the session ended and what it said forgotten")
			require.Len(t, s.ChangedSince(8).Sessions, 1, "expected the page to be told of s1")
		})
	}
}

func TestState_CheckClosing(t *testing.T) {
	t.Parallel()
	notStarted := &log.RefusalError{Kind: log.Conflict, Text: "Docket did not start this session, so it cannot land it."}
	tab := []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1")}
	cases := []struct {
		name  string
		lines []log.Line
		want  error
	}{
		{"an unknown session", nil, notStarted},
		{"a session docket did not start", []log.Line{asked(1, "s1", "c1")}, notStarted},
		{"a session with no typed land", tab, &log.RefusalError{Kind: log.Conflict, Text: "session s1 is not landing"}},
		{"a session whose land was typed", append(tab, requested(3, "s1"), typed(4, "s1")), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, c.lines...)

			err := s.CheckClosing("s1")

			require.Equal(t, c.want, err, "expected the answer to closing s1")
		})
	}
}
