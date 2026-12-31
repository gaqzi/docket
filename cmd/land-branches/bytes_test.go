// What scripts and docket read of land-branches: the bytes of its outcome line.

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The expected bytes are those encoding/json wrote.
func TestWriteOutcome_writes_a_line_in_the_bytes_it_always_had(t *testing.T) {
	outcomes := []outcome{
		{Outcome: outcomeLanded, Branch: "fix/a&b", Commit: "c0ffee", Tests: 1},
		{Outcome: outcomeConflict, Branch: "<a>\u2028\xff", Onto: "c0ffee", Files: []string{"a&b.txt", "cut \xff"}},
		{Outcome: outcomeFailed, Branch: "fonts", Onto: "c0ffee", Log: "/c/logs/1.log", Files: []string{}, Tests: 2},
	}
	want, err := os.ReadFile("testdata/outcomes.jsonl")
	require.NoError(t, err, "setup: read the expected lines")

	got := written(t, outcomes)

	require.Equal(t, string(want), got, "expected the bytes of the lines")
}

// written is what writeOutcome writes of the outcomes, one after the other.
func written(t *testing.T, outcomes []outcome) string {
	t.Helper()
	var stdout strings.Builder
	for _, got := range outcomes {
		require.NoError(t, writeOutcome(&stdout, got), "expected the line of %s to be written", got.Branch)
	}
	return stdout.String()
}
