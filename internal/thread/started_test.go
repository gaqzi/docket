// Which card numbers were given, after a log.started line.

package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
)

// startedAt41 is the first line of a file that follows one ending at seq 40;
// last holds the fields of the last ids given.
func startedAt41(last string) log.Line {
	return line(41, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":40,`+last+`"apply":[],"repeats":[]}`)
}

const lastIDs = `"card":"c12","batch":"b5","report":"r3",`

func TestState_Check_of_a_thread_the_board_does_not_hold_tells_a_given_number_from_an_unknown_one(t *testing.T) {
	gone := func(id string) *log.RefusalError {
		return &log.RefusalError{Kind: log.Conflict, Text: "thread " + id + " was already sent or withdrawn"}
	}
	unknown := &log.RefusalError{Kind: log.NotFound, Text: "unknown thread c13"}
	cases := []struct {
		name string
		line log.Line
		want *log.RefusalError
	}{
		{"an answer of the last number given", answered(42, "c12", "8080"), gone("c12")},
		{"a park of an earlier number", later(42, "c3"), gone("c3")},
		{"a withdrawal of the last number given", withdrawn(42, "s1", `["c12"]`), gone("c12")},
		{"an answer above the last number", answered(42, "c13", "8080"), unknown},
		{"a park above the last number", later(42, "c13"), unknown},
		{"a withdrawal above the last number", withdrawn(42, "s1", `["c13"]`), unknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := apply(t, startedAt41(lastIDs))

			err := s.Check(c.line)

			require.Equal(t, c.want, err, "expected the refusal of the line")
		})
	}
}
