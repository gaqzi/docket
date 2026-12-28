package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/session"
)

func never(string) bool { return false }

func notHidden(string, bool) bool { return false }

func TestState_Shown_lists_a_session_on_the_board(t *testing.T) {
	s := apply(t, posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`))

	got := s.Shown(s.Prompts, never, notHidden)

	want := []session.Part{{Held: s.Find("s1"), Session: "s1", Project: "/work/shop"}}
	require.Equal(t, want, got, "expected the part of s1")
}

func TestState_ChangedSince_lists_a_session_whose_state_changed_after_the_line(t *testing.T) {
	s := apply(t,
		posted(1, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`),
		posted(2, "s2", "story-2", `[`+ask("c2", "Which port?")+`]`),
		said(3, "s2", `{"status":"busy","project":"/work/shop"}`))
	unchangedElsewhere := func(*session.Session) bool { return false }

	got := s.ChangedSince(2, s.Prompts, never, notHidden, unchangedElsewhere)

	want := []session.Part{{Held: s.Find("s2"), Session: "s2", Project: "/work/shop"}}
	require.Equal(t, want, got, "expected the part of s2 alone")
}
