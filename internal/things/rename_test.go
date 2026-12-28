package things_test

import (
	"testing"

	"docket/internal/logline"

	"github.com/stretchr/testify/require"
)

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

			err := s.Apply(line(2, "s1", logline.ActionRenameSettled, c.data))

			require.ErrorContains(t, err, c.want, "expected the line refused")
		})
	}
}
