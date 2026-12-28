package report_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/report"
)

// requireOutcomeError checks that err, from report.CheckOutcome(outcome), names each
// of the facts, and that there is no error where there are none.
func requireOutcomeError(t *testing.T, err error, outcome string, facts []string) {
	t.Helper()
	if len(facts) == 0 {
		require.NoError(t, err, "expected report.CheckOutcome(%q) to pass", outcome)
		return
	}
	for _, fact := range facts {
		require.ErrorContains(t, err, fact, "expected the error of report.CheckOutcome(%q) to name %q", outcome, fact)
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name    string
		outcome string
		names   []string
	}{
		{name: "a bead id", outcome: "dk-5lb.40", names: nil},
		{name: "a bead id with two numeric parts", outcome: "dk-5lb.31.2", names: nil},
		{name: "dropped with a why", outcome: "dropped: duplicate of r1", names: nil},
		{name: "dropped with nothing", outcome: "dropped:", names: []string{"dropped", "needs", "why"}},
		{name: "dropped with only spaces", outcome: "dropped:   ", names: []string{"dropped", "needs", "why"}},
		{name: "neither a bead id nor dropped", outcome: "maybe later", names: []string{"bead id", "dropped", `"maybe later"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := report.CheckOutcome(tt.outcome)

			requireOutcomeError(t, err, tt.outcome, tt.names)
		})
	}
}
