// What scripts read of cost: the bytes of its lines.

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

// given stands in for the transcripts with a line for each bead.
type given map[string]cost.Line

func (g given) Line(id string, _ time.Time) (cost.Line, bool, []cost.Skipped, error) {
	line, found := g[id]
	return line, found, nil, nil
}

// The expected bytes are those encoding/json wrote.
func TestWriteLines_writes_a_line_in_the_bytes_it_always_had(t *testing.T) {
	title, kind := "a <b> & c \u2028", "feature"
	minutes := 120
	closed := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	models := map[string]cost.Tokens{
		"opus":  {OutputTokens: 500, FreshInputTokens: 3, CachedInputTokens: 4, WrittenInputTokens: 2},
		"haiku": {OutputTokens: 7},
	}
	lines := given{
		"al-1": {
			Bead: "al-1", Title: &title, Type: &kind, ClosedAt: &closed, DeliveryMinutes: &minutes, WorkingMinutes: 8,
			Models: models,
			Roles: []cost.Role{
				{Role: "main", Runs: 1, WorkingMinutes: 7, Purposes: []string{}, Models: models},
				{Role: "worker", Runs: 2, WorkingMinutes: 1, Purposes: []string{"Build al-1"}, Models: models},
				{Role: "reviewer", Runs: 1, Purposes: []string{}, Models: models},
			},
		},
		"": {Models: map[string]cost.Tokens{}, Roles: []cost.Role{{Role: "main", Runs: 1, Purposes: []string{}, Models: map[string]cost.Tokens{}}}},
	}
	want, err := os.ReadFile("testdata/lines.jsonl")
	require.NoError(t, err, "setup: read the expected lines")
	var stdout, stderr strings.Builder

	err = writeLines(&stdout, &stderr, lines, selection{ids: []string{"al-1", ""}})

	require.NoError(t, err, "expected writeLines to succeed")
	require.Equal(t, string(want), stdout.String(), "expected the bytes of the lines")
}
