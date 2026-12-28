package report_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/report"
)

func TestCheckOutcome_refuses_a_bead_id_with_other_text(t *testing.T) {
	tests := []struct {
		name, outcome, quoted string
	}{
		{name: "text before it", outcome: "see dk-1", quoted: `"see dk-1"`},
		{name: "text after it", outcome: "dk-1 done", quoted: `"dk-1 done"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := report.CheckOutcome(tt.outcome)

			requireOutcomeError(t, err, tt.outcome, []string{"bead id", tt.quoted})
		})
	}
}

func TestParseOutcome_cuts_only_trailing_newlines(t *testing.T) {
	tests := []struct {
		name, content string
	}{
		{name: "a space before a bead id", content: " dk-1\n"},
		{name: "a space after a bead id", content: "dk-1 \n"},
		{name: "a space before dropped", content: " dropped: duplicate\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bead, reviewed := report.ParseOutcome(tt.content)

			require.False(t, reviewed, "expected ParseOutcome(%q) to take it as not reviewed", tt.content)
			require.Empty(t, bead, "expected ParseOutcome(%q) to name no bead", tt.content)
		})
	}
}
