package main

import (
	"encoding/json/v2"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

var (
	errUnreadable = errors.New("transcript cannot be read")
	errWrite      = errors.New("write failed")
)

// answer is what the stand-in reader says of one bead. The zero answer is a
// bead without a transcript.
type answer struct {
	found   bool
	skipped []cost.Skipped
	err     error
}

// reads stands in for the transcripts, and keeps what it was asked.
type reads struct {
	answers map[string]answer
	asked   map[string]time.Time
}

func newReads(answers map[string]answer) *reads {
	return &reads{answers: answers, asked: map[string]time.Time{}}
}

func (r *reads) Line(id string, changedAfter time.Time) (cost.Line, bool, []cost.Skipped, error) {
	r.asked[id] = changedAfter
	said := r.answers[id]
	if !said.found {
		return cost.Line{}, false, said.skipped, said.err
	}
	return cost.Line{Bead: id}, true, said.skipped, said.err
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

// bare is the line of a bead with nothing but its id, as it reads back.
func bare(id string) cost.Line {
	return cost.Line{Bead: id, Models: map[string]cost.Tokens{}, Roles: []cost.Role{}}
}

// writtenLines decodes the JSON lines written.
func writtenLines(t *testing.T, written string) []cost.Line {
	t.Helper()
	var lines []cost.Line
	for text := range strings.Lines(written) {
		var line cost.Line
		require.NoError(t, json.Unmarshal([]byte(text), &line), "expected a JSON line, got %q", text)
		lines = append(lines, line)
	}
	return lines
}

func TestWriteLines_writes_a_line_for_each_bead_picked_that_has_one(t *testing.T) {
	after := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	transcripts := newReads(map[string]answer{"al-1": {found: true}, "": {found: true}})
	var stdout, stderr strings.Builder

	err := writeLines(&stdout, &stderr, transcripts, selection{ids: []string{"al-1", "al-2", ""}, changedAfter: after})

	require.NoError(t, err, "expected writeLines to succeed")
	require.Equal(t, []cost.Line{bare("al-1"), bare("")}, writtenLines(t, stdout.String()), "expected no line for al-2")
	require.Equal(t, map[string]time.Time{"al-1": after, "al-2": after, "": after}, transcripts.asked, "expected each bead picked to be read from the time picked")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

func TestWriteLines_names_the_files_with_rows_passed_over_and_how_many(t *testing.T) {
	transcripts := newReads(map[string]answer{
		"al-1": {found: true, skipped: []cost.Skipped{{File: "/t/s1.jsonl", Rows: 3}, {File: "/t/s2.jsonl", Rows: 1}}},
	})
	var stdout, stderr strings.Builder

	err := writeLines(&stdout, &stderr, transcripts, selection{ids: []string{"al-1"}})

	require.NoError(t, err, "expected writeLines to succeed")
	require.Equal(t, "cost: passed over 3 rows that are not JSON in /t/s1.jsonl\n"+
		"cost: passed over 1 rows that are not JSON in /t/s2.jsonl\n", stderr.String(), "expected each file and its count")
}

func TestWriteLines_writes_the_other_lines_when_a_bead_cannot_be_read(t *testing.T) {
	transcripts := newReads(map[string]answer{"al-1": {err: errUnreadable}, "al-2": {found: true}})
	var stdout, stderr strings.Builder

	err := writeLines(&stdout, &stderr, transcripts, selection{ids: []string{"al-1", "al-2"}})

	require.ErrorIs(t, err, errUnreadable, "expected the failed read in the error")
	require.Equal(t, []cost.Line{bare("al-2")}, writtenLines(t, stdout.String()), "expected the line of al-2")
}

func TestWriteLines_ends_at_a_write_that_fails(t *testing.T) {
	said := answer{found: true, skipped: []cost.Skipped{{File: "/t/s1.jsonl", Rows: 1}}}
	tests := []struct {
		name   string
		stdout io.Writer
		stderr io.Writer
	}{
		{name: "of a line", stdout: failingWriter{}, stderr: io.Discard},
		{name: "of the rows passed over", stdout: io.Discard, stderr: failingWriter{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			transcripts := newReads(map[string]answer{"al-1": said, "al-2": said})

			err := writeLines(tt.stdout, tt.stderr, transcripts, selection{ids: []string{"al-1", "al-2"}})

			require.ErrorIs(t, err, errWrite, "expected the failed write")
			require.Equal(t, map[string]time.Time{"al-1": {}}, transcripts.asked, "expected no bead to be read after it")
		})
	}
}
