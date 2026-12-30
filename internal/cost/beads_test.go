// What is read of the beads as bd lists them.

package cost_test

import (
	"testing"
	"time"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

func TestReadBeads_gives_only_a_closed_bead_a_time_of_closing(t *testing.T) {
	list := []byte(`[
		{"id":"al-1","title":"Count","issue_type":"feature","status":"closed","parent":"al-9",
		 "created_at":"2026-12-01T09:00:00Z","started_at":"2026-12-02T10:00:00Z","closed_at":"2026-12-02T12:00:00Z"},
		{"id":"al-2","title":"Reopened","issue_type":"bug","status":"open",
		 "created_at":"2026-12-01T09:00:00Z","started_at":"2026-12-02T10:00:00Z","closed_at":"2026-12-02T12:00:00Z"},
		{"id":"al-3","title":"Never started","issue_type":"task","status":"closed",
		 "created_at":"2026-12-01T09:00:00Z","closed_at":"2026-12-02T12:00:00Z"}
	]`)
	created := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	started := time.Date(2026, time.December, 2, 10, 0, 0, 0, time.UTC)
	closed := time.Date(2026, time.December, 2, 12, 0, 0, 0, time.UTC)

	got, err := cost.ReadBeads(list)

	require.NoError(t, err, "expected ReadBeads to read the list")
	require.Equal(t, []cost.Bead{
		{ID: "al-1", Title: "Count", Type: "feature", Parent: "al-9", Created: created, Started: started, Closed: closed},
		{ID: "al-2", Title: "Reopened", Type: "bug", Created: created, Started: started},
		{ID: "al-3", Title: "Never started", Type: "task", Created: created, Closed: closed},
	}, got, "expected the beads of the list")
}

func TestReadBeads_refuses_a_bead_with_no_id(t *testing.T) {
	cases := []struct {
		name string
		list string
	}{
		{name: "when the id is empty", list: `[{"id":"","status":"closed"}]`},
		{name: "when there is no id field", list: `[{"status":"closed"}]`},
		{name: "when the bead is not closed", list: `[{"id":"","status":"open"}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cost.ReadBeads([]byte(tc.list))

			require.Error(t, err, "expected ReadBeads to refuse a bead with no id")
		})
	}
}
