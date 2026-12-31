// What scripts read of cost: its lines.

package main

import (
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

// printedLine is what writeLines writes of the one line, without its newline.
func printedLine(t *testing.T, line cost.Line) string {
	t.Helper()
	var stdout, stderr strings.Builder
	err := writeLines(&stdout, &stderr, given{line.Bead: line}, selection{ids: []string{line.Bead}})
	require.NoError(t, err, "expected writeLines to succeed")
	text, ended := strings.CutSuffix(stdout.String(), "\n")
	require.True(t, ended, "expected the line ended by a newline, got %q", stdout.String())
	require.NotContains(t, text, "\n", "expected one line")
	return text
}

func TestWriteLines_writes_a_bead_as_one_line_that_reads_back(t *testing.T) {
	title, kind := "a <b> & c \u2028", "feature"
	minutes := 120
	closed := time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
	models := map[string]cost.Tokens{
		"opus":  {OutputTokens: 500, FreshInputTokens: 3, CachedInputTokens: 4, WrittenInputTokens: 2},
		"haiku": {OutputTokens: 7},
	}
	line := cost.Line{
		Bead: "al-1", Title: &title, Type: &kind, ClosedAt: &closed, DeliveryMinutes: &minutes, WorkingMinutes: 8,
		Models: models,
		Roles:  []cost.Role{{Role: "worker", Runs: 2, WorkingMinutes: 1, Purposes: []string{"Build al-1"}, Models: models}},
	}

	got := printedLine(t, line)

	require.Contains(t, got, `"title":"`+title+`"`, "expected <, >, & and U+2028 as they are")
	require.Equal(t, []cost.Line{line}, writtenLines(t, got), "expected the bead, both models included")
}

func TestWriteLines_writes_a_list_or_a_map_with_nothing_in_it_as_one(t *testing.T) {
	line := cost.Line{Roles: []cost.Role{{Role: "main", Runs: 1}}}

	got := printedLine(t, line)
	bare := printedLine(t, cost.Line{})

	require.Contains(t, got, `"purposes":[],"models":{}`, "expected the role's empty list and map")
	require.Contains(t, bare, `"models":{},"roles":[]`, "expected the bead's empty map and list")
	require.Contains(t, bare, `"title":null`, "expected no title as null")
}

func TestWriteLines_writes_U_FFFD_for_a_byte_that_is_not_UTF_8(t *testing.T) {
	title := "cut \xff"

	got := printedLine(t, cost.Line{Bead: "al-1", Title: &title})

	require.Contains(t, got, "\"title\":\"cut \ufffd\"", "expected U+FFFD in its place")
}
