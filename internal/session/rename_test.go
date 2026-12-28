package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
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
