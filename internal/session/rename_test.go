package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/session"
)

func renamed(seq int, session, change, name string) log.Line {
	return line(seq, "p1", "session.renamed", `{"change":"`+change+`","format":"change","session":"`+session+`","name":"`+name+`"}`)
}

// renameSettled is the line of the session having run the rename.
func renameSettled(seq int, session, change string) log.Line {
	return line(seq, session, "session.rename-settled", `{"change":"`+change+`"}`)
}

func TestState_Apply_refuses_a_rename_line_that_does_not_fit_the_state(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		line log.Line
		want log.RefusalKind
	}{
		{"a rename with an empty session", renamed(2, "", "k2", "Scheduler"), log.Invalid},
		{"a rename with an empty name", renamed(2, "s1", "k2", ""), log.Invalid},
		{"a rename with an empty change", renamed(2, "s1", "", "Scheduler"), log.Invalid},
		{"a settling of a change that does not wait", renameSettled(2, "s1", "k9"), log.Conflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, renamed(1, "s1", "k1", "Beads order"))

			err := s.Apply(c.line)

			var got *log.RefusalError
			require.ErrorAs(t, err, &got, "expected Apply to refuse the line")
			require.Equal(t, c.want, got.Kind, "expected the refusal kind")
		})
	}
}

func TestState_NextInLine_hands_out_what_is_due(t *testing.T) {
	type given struct {
		prompt *session.Prompt
		rename *session.Rename
	}
	first, second := messaged(1, "s1", "b1", "Continue"), messaged(2, "s1", "b2", "Push it")
	tests := []struct {
		name    string
		lines   []log.Line
		renames bool
		want    given
	}{
		{name: "the oldest waiting prompt while a rename waits too",
			lines: []log.Line{first, second, renamed(3, "s1", "k1", "Scheduler")}, renames: true,
			want: given{prompt: &session.Prompt{ID: "b1", Text: "Continue", Kind: "message"}}},
		{name: "the rename once no prompt waits",
			lines: []log.Line{first, renamed(2, "s1", "k1", "Scheduler"), claimedMessage(3, "s1", "b1")}, renames: true,
			want: given{rename: &session.Rename{Change: "k1", Name: "Scheduler"}}},
		{name: "no rename to a session that does not run renames",
			lines: []log.Line{renamed(1, "s1", "k1", "Scheduler")}, renames: false, want: given{}},
		{name: "nothing when nothing waits", lines: nil, renames: true, want: given{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, tt.lines...)

			prompt, rename := s.NextInLine("s1", s.Prompts, tt.renames)

			require.Equal(t, tt.want, given{prompt, rename}, "expected what NextInLine gives s1")
		})
	}
}
