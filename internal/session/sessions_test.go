package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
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
