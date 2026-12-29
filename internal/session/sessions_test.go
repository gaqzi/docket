package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session"
)

const briefing = "the server story; the docs carry on"

func posted(seq int, session, source, asks string) log.Line {
	return line(seq, session, "asks.posted", `{"project":"/work/shop","source":"`+source+`","briefing":"`+briefing+`","asks":`+asks+`}`)
}

func ask(id, question string) string {
	return `{"id":"` + id + `","question":"` + question + `","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.",` +
		`"details":[{"title":"Today","body":"We log everything at info."}]}`
}

func TestState_Projects_lists_those_of_a_started_line_each_once_before_the_sessions(t *testing.T) {
	s := apply(t,
		line(41, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":40,"apply":[],"repeats":[],"projects":["/work/docs","/work/blog","/work/docs"]}`),
		posted(42, "s1", "story-1", `[`+ask("c1", "Which port?")+`]`))

	got := s.Projects()

	require.Equal(t, []string{"/work/docs", "/work/blog", "/work/shop"}, got, "expected the listed folders, then the session's")
}

// A successor's tab is opened before its session reports in.
func TestState_a_tab_no_session_uses_goes_with_the_second_new_file(t *testing.T) {
	t.Parallel()
	s := apply(t, opened(1, "p1", "dk-1"), line(2, "", log.ActionOpened, `{}`))
	afterOne := s.Check(linked(0, "s1", "dk-1"))
	require.NoError(t, s.Apply(line(3, "", log.ActionOpened, `{}`)), "expected a second new file")

	afterTwo := s.Check(linked(0, "s1", "dk-1"))

	require.NoError(t, afterOne, "expected the tab known after one new file")
	require.Error(t, afterTwo, "expected the tab gone after two")
}

func TestState_Unlinked_reports_a_session_that_still_has_to_be_linked_to_the_tab(t *testing.T) {
	tests := []struct {
		name    string
		lines   []log.Line
		arrived int
		want    bool
	}{
		{name: "a session not linked to the tab", lines: []log.Line{opened(1, "p1", "dk-1")}, arrived: 1, want: true},
		{name: "a session linked to the tab", lines: []log.Line{opened(1, "p1", "dk-1"), linked(2, "s1", "dk-1")},
			arrived: 2, want: false},
		{name: "a session that ended after the report arrived",
			lines:   []log.Line{opened(1, "p1", "dk-1"), plain(2, "s1", logline.ActionEnded)},
			arrived: 1, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			got := s.Unlinked("s1", "dk-1", tt.arrived)

			require.Equal(t, tt.want, got, "expected whether Unlinked has s1 still to link to dk-1")
		})
	}
}

func TestIsTabUnknown_is_true_for_the_refusal_of_a_link_to_a_tab_no_line_started(t *testing.T) {
	refusal := newState().Check(linked(1, "s1", "dk-1"))

	got := session.IsTabUnknown(refusal)

	require.True(t, got, "expected IsTabUnknown to know the refusal %v", refusal)
}

func TestIsTabUnknown_is_false_for_another_error(t *testing.T) {
	refusal := newState().Check(line(1, "p1", logline.ActionStarted, `{"token":"dk-1"}`))
	require.Error(t, refusal, "expected a start without a dir to be refused")

	got := session.IsTabUnknown(refusal)

	require.False(t, got, "expected IsTabUnknown not to take the refusal %v", refusal)
}

func TestRunning_counts_a_session_as_alive(t *testing.T) {
	tests := []struct {
		name string
		held map[string]bool
		last log.Line
		want bool
	}{
		{name: "one a process holds", held: map[string]bool{"s1": true}, last: plain(1, "s2", logline.ActionSessionState), want: true},
		{name: "the one whose line is the latest", held: map[string]bool{}, last: plain(1, "s1", logline.ActionSessionState), want: true},
		{name: "the latest line is its end and no process holds it",
			held: map[string]bool{}, last: plain(1, "s1", logline.ActionEnded), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := session.Running("s1", tt.held, tt.last)

			require.Equal(t, tt.want, got, "expected whether Running counts s1")
		})
	}
}
