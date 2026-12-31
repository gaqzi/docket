// What scripts and docket read of land-branches: its outcome line.

package main

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteOutcome_writes_the_outcome_as_one_line(t *testing.T) {
	tests := []struct {
		name string
		got  outcome
		// holds is what the line says in these characters.
		holds string
		// read is the outcome the line reads back as.
		read outcome
	}{
		{
			"<, >, & and U+2028 as they are",
			outcome{Outcome: outcomeLanded, Branch: "fix&go <a>\u2028", Commit: "c0ffee", Tests: 1},
			"\"branch\":\"fix&go <a>\u2028\"",
			outcome{Outcome: outcomeLanded, Branch: "fix&go <a>\u2028", Commit: "c0ffee", Tests: 1},
		},
		{
			"a byte that is not UTF-8 as U+FFFD",
			outcome{Outcome: outcomeConflict, Branch: "a\xff", Onto: "c0ffee", Files: []string{"cut \xff"}},
			"\"branch\":\"a\ufffd\"",
			outcome{Outcome: outcomeConflict, Branch: "a\ufffd", Onto: "c0ffee", Files: []string{"cut \ufffd"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout strings.Builder

			err := writeOutcome(&stdout, tt.got)

			require.NoError(t, err, "expected the line written")
			line, ended := strings.CutSuffix(stdout.String(), "\n")
			require.True(t, ended && !strings.Contains(line, "\n"), "expected one line, got %q", stdout.String())
			require.Contains(t, line, tt.holds, "expected these characters")
			var read outcome
			require.NoError(t, json.Unmarshal([]byte(line), &read), "expected the line to be JSON")
			require.Equal(t, tt.read, read, "expected what it says")
		})
	}
}
