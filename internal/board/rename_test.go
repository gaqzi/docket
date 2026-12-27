package board_test

import (
	"testing"

	"docket/internal/board"
	"docket/internal/log"

	"github.com/stretchr/testify/require"
)

func TestState_Apply_refuses_a_rename_line_that_does_not_fit_the_state(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		line log.Line
		want board.Kind
	}{
		{"a rename with an empty session", renamed(2, "", "k2", "Scheduler"), board.Invalid},
		{"a rename with an empty name", renamed(2, "s1", "k2", ""), board.Invalid},
		{"a rename with an empty change", renamed(2, "s1", "", "Scheduler"), board.Invalid},
		{"a settling of a change that does not wait", renameSettled(2, "s1", "k9"), board.Conflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, renamed(1, "s1", "k1", "Beads order"))

			err := s.Apply(c.line)

			var got *board.RefusalError
			require.ErrorAs(t, err, &got, "expected Apply to refuse the line")
			require.Equal(t, c.want, got.Kind, "expected the refusal kind")
		})
	}
}

func TestState_Apply_refuses_a_rename_settled_line_of_a_format_it_cannot_read(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, data, want string
	}{
		{"a format it does not know", `{"change":"k1","format":"nope"}`, `data of session.rename-settled has an unknown format "nope"`},
		{"the format of another line", `{"change":"k1","format":"change"}`, `data of session.rename-settled has an unknown format "change"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, renamed(1, "s1", "k1", "Beads order"))

			err := s.Apply(line(2, "s1", board.ActionRenameSettled, c.data))

			require.ErrorContains(t, err, c.want, "expected the line refused")
		})
	}
}
