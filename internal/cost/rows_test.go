// How a row that is not quite as expected is taken: a transcript is another
// program's file, and what can be read of it still counts.

package cost_test

import (
	"testing"
	"time"

	"docket/internal/cost"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// counted is what a line says of its rows.
type counted struct {
	outputTokens   int64
	workingMinutes int
	skippedRows    int
}

// countedOf is what the line of al-1 says of these transcripts' rows.
func countedOf(t *testing.T, transcript string) counted {
	t.Helper()
	dir := write(t, map[string]string{worktree + "al-1-cost/s1.jsonl": transcript})
	found, err := cost.Find(dir, root, []cost.Bead{bead("al-1")})
	require.NoError(t, err, "expected Find to succeed")
	line, ok, skipped, err := found.Line("al-1", time.Time{})
	require.NoError(t, err, "expected Line to read the transcript")
	require.True(t, ok, "expected a line of al-1")
	got := counted{outputTokens: line.Models["opus"].OutputTokens, workingMinutes: line.WorkingMinutes}
	for _, s := range skipped {
		got.skippedRows += s.Rows
	}
	return got
}

// oddReply is an assistant's row at 10:04 whose message is as given.
func oddReply(message string) string {
	return `{"type":"assistant","timestamp":"2026-03-02T10:04:00Z","message":` + message + `}`
}

// Each row follows a message of 1 output token at 10:00.
func TestLine_counts_what_it_can_read_of_a_row(t *testing.T) {
	tests := []struct {
		name string
		row  string
		want counted
	}{
		{
			name: "a text for a number leaves the numbers after it",
			row:  oddReply(`{"id":"m2","model":"opus","usage":{"input_tokens":"x","output_tokens":7}}`),
			want: counted{outputTokens: 8, workingMinutes: 4},
		},
		{
			name: "a number that is not whole leaves the numbers after it",
			row:  oddReply(`{"id":"m2","model":"opus","usage":{"input_tokens":1.5,"output_tokens":7}}`),
			want: counted{outputTokens: 8, workingMinutes: 4},
		},
		{
			name: "a number for a text leaves the rest of the message",
			row:  oddReply(`{"id":2,"model":"opus","usage":{"output_tokens":7}}`),
			want: counted{outputTokens: 8, workingMinutes: 4},
		},
		{
			name: "a usage that is no object leaves the row's time",
			row:  oddReply(`{"id":"m2","model":"opus","usage":"x"}`),
			want: counted{outputTokens: 1, workingMinutes: 4},
		},
		{
			name: "a message that is no object leaves the row's time",
			row:  oddReply(`"x"`),
			want: counted{outputTokens: 1, workingMinutes: 4},
		},
		{
			name: "a time that is no text leaves the message",
			row:  `{"type":"assistant","timestamp":5,"message":{"id":"m2","model":"opus","usage":{"output_tokens":7}}}`,
			want: counted{outputTokens: 8},
		},
		{
			name: "a row that is no object says nothing and is JSON",
			row:  `[1]`,
			want: counted{outputTokens: 1},
		},
		{
			name: "a text that is no time is a row that cannot be read",
			row:  `{"type":"assistant","timestamp":"yesterday","message":{"id":"m2","model":"opus","usage":{"output_tokens":7}}}`,
			want: counted{outputTokens: 1, skippedRows: 1},
		},
		{
			name: "a row cut off after a value of another shape is passed over",
			row:  `{"type":"assistant","message":{"usage":{"input_tokens":"x","output_tokens":`,
			want: counted{outputTokens: 1, skippedRows: 1},
		},
		{
			name: "a name twice is a row that is not JSON",
			row:  oddReply(`{"id":"m2","model":"opus","usage":{"output_tokens":7,"output_tokens":9}}`),
			want: counted{outputTokens: 1, skippedRows: 1},
		},
		{
			name: "a byte that is not UTF-8 in the text does not lose the row",
			row:  oddReply(`{"id":"m2","model":"opus","content":"cut ` + "\xff" + `","usage":{"output_tokens":7}}`),
			want: counted{outputTokens: 8, workingMinutes: 4},
		},
		{
			name: "a character cut in two does not lose the row",
			row:  oddReply(`{"id":"m2","model":"opus","content":"cut \ud83d","usage":{"output_tokens":7}}`),
			want: counted{outputTokens: 8, workingMinutes: 4},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countedOf(t, rows(reply("10:00", "m1", "opus", 0, 0, 0, 1), tt.row))

			require.Equal(t, tt.want, got, "expected what is counted of the rows")
		})
	}
}

// cutPrompt is the row of a person's prompt, with this content as JSON.
func cutPrompt(content string) string {
	return `{"type":"user","message":{"role":"user","content":` + content + `}}`
}

func TestFind_places_a_session_by_a_prompt_with_a_character_cut_in_two(t *testing.T) {
	tests := []struct {
		name string
		row  string
	}{
		{name: "in a content that is a text", row: cutPrompt(`"cut \ud83d\n\nBeads: al-1"`)},
		{name: "in a content that is a list", row: cutPrompt(`[{"type":"text","text":"cut \ud83d\n\nBeads: al-1"}]`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, mainSession(tt.row))
			beads := []cost.Bead{bead("al-1")}
			found, err := cost.Find(dir, root, beads)
			require.NoError(t, err, "expected Find to succeed")

			got := attributed(t, found, beads, time.Time{})

			require.Equal(t, map[string][]string{"al-1": {"s1"}}, got, "expected the session on al-1")
		})
	}
}

func TestFind_reads_a_meta_file_with_a_character_cut_in_two(t *testing.T) {
	dir := write(t, subagent(rootFolder+"/s1", "a1", `{"agentType":"worker","description":"Build al-1 \ud83d"}`,
		reply("10:00", "m-a1", "a1", 1, 0, 0, 1)))
	testsetup.WriteFiles(t, dir, session(rootFolder, "s1"))
	beads := []cost.Bead{bead("al-1")}
	found, err := cost.Find(dir, root, beads)
	require.NoError(t, err, "expected Find to succeed")

	got := attributed(t, found, beads, time.Time{})

	require.Equal(t, map[string][]string{"al-1": {"a1"}, "": {"s1"}}, got, "expected the agent on the bead its description names")
}

func TestChanged_tells_what_a_session_did_by_rows_with_a_character_cut_in_two(t *testing.T) {
	dir := write(t, map[string]string{rootFolder + "/s1.jsonl": rows(
		cutPrompt(`"cut \ud83d <command-name>/land</command-name>"`),
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Edit","input":{"file_path":"a \ud83d"}}]}}`,
		reply("10:00", "m1", "opus", 0, 0, 0, 1),
	)})

	got := changed(t, dir, nil)

	require.Equal(t, map[string]*cost.Did{"s1": {Skills: []string{"/land"}, Files: []string{"a \ufffd"}}}, didsOf(got),
		"expected the command and the file of the session")
}

func TestReadBeads_reads_a_title_with_a_character_cut_in_two(t *testing.T) {
	got, err := cost.ReadBeads([]byte(`[{"id":"al-1","title":"cut \ud83d"}]`))

	require.NoError(t, err, "expected ReadBeads to read the list")
	require.Equal(t, []cost.Bead{{ID: "al-1", Title: "cut \ufffd"}}, got, "expected the bead")
}
