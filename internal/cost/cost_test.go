// What a line holds of the transcripts that are its bead's: the roles, the
// working time and the tokens. Which bead a transcript belongs to is in
// attribute_test.go, with the builders of rows and transcripts used here.

package cost_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docket/internal/cost"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// line finds the transcripts written under dir and reads the line of id.
func line(t *testing.T, dir string, beads []cost.Bead, id string) cost.Line {
	t.Helper()
	found, err := cost.Find(dir, root, beads)
	require.NoError(t, err, "expected Find to read the transcripts")
	got, ok, skipped, err := found.Line(id, time.Time{})
	require.NoError(t, err, "expected Line to read the transcripts of %q", id)
	require.True(t, ok, "expected a line for %q", id)
	require.Empty(t, skipped, "expected no row of %q to be skipped", id)
	return got
}

func TestLine_of_a_closed_bead_holds_what_its_transcripts_say(t *testing.T) {
	closed := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	beads := []cost.Bead{{
		ID: "al-1", Title: "Count the cost", Type: "feature",
		Created: time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC),
		Started: time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC),
		Closed:  closed,
	}}
	session := worktree + "al-1-cost/s1"
	dir := write(t, files(
		map[string]string{session + ".jsonl": rows(
			userRow("10:00"),
			reply("10:04", "m1", "opus", 10, 20, 30, 40),
			userRow("11:00"),
			userRow("11:03"),
		)},
		subagent(session, "a9", `{"agentType":"bjornstack:green","description":"Make al-1 pass"}`,
			userRow("10:01"), reply("10:05", "m2", "sonnet", 1, 2, 3, 4)),
		subagent(session, "a1", `{"agentType":"bjornstack:green","description":"Fix the review of al-1"}`,
			userRow("10:02"), reply("10:06", "m3", "sonnet", 10, 20, 30, 40)),
		subagent(session, "a5", `{"agentType":"bjornstack:green","description":"Make al-1 pass"}`,
			userRow("11:01"), userRow("11:03")),
		subagent(session, "b1", `{"agentType":"bjornstack:test-writer","description":"Write tests for al-1"}`,
			userRow("10:01"), reply("10:05", "m4", "haiku", 100, 200, 300, 400)),
	))

	got := line(t, dir, beads, "al-1")

	require.Equal(t, cost.Line{
		Bead:            "al-1",
		Title:           new("Count the cost"),
		Type:            new("feature"),
		ClosedAt:        new(closed),
		DeliveryMinutes: new(120),
		WorkingMinutes:  9,
		Models: map[string]cost.Tokens{
			"opus":   {OutputTokens: 40, FreshInputTokens: 30, WrittenInputTokens: 20, CachedInputTokens: 30},
			"sonnet": {OutputTokens: 44, FreshInputTokens: 33, WrittenInputTokens: 22, CachedInputTokens: 33},
			"haiku":  {OutputTokens: 400, FreshInputTokens: 300, WrittenInputTokens: 200, CachedInputTokens: 300},
		},
		Roles: []cost.Role{
			{
				Role: "main", Runs: 1, WorkingMinutes: 7, Purposes: []string{},
				Models: map[string]cost.Tokens{"opus": {OutputTokens: 40, FreshInputTokens: 30, WrittenInputTokens: 20, CachedInputTokens: 30}},
			},
			{
				Role: "bjornstack:green", Runs: 3, WorkingMinutes: 10,
				Purposes: []string{"Make al-1 pass", "Fix the review of al-1"},
				Models:   map[string]cost.Tokens{"sonnet": {OutputTokens: 44, FreshInputTokens: 33, WrittenInputTokens: 22, CachedInputTokens: 33}},
			},
			{
				Role: "bjornstack:test-writer", Runs: 1, WorkingMinutes: 4,
				Purposes: []string{"Write tests for al-1"},
				Models:   map[string]cost.Tokens{"haiku": {OutputTokens: 400, FreshInputTokens: 300, WrittenInputTokens: 200, CachedInputTokens: 300}},
			},
		},
	}, got, "expected the line of al-1")
}

func TestLine_of_the_work_of_no_bead_holds_nothing_of_a_bead(t *testing.T) {
	dir := write(t, map[string]string{rootFolder + "/s1.jsonl": rows(
		userRow("10:00"),
		reply("10:02", "m1", "opus", 1, 0, 0, 5),
	)})
	tokens := map[string]cost.Tokens{"opus": {OutputTokens: 5, FreshInputTokens: 1}}

	got := line(t, dir, nil, "")

	require.Equal(t, cost.Line{
		WorkingMinutes: 2,
		Models:         tokens,
		Roles:          []cost.Role{{Role: "main", Runs: 1, WorkingMinutes: 2, Purposes: []string{}, Models: tokens}},
	}, got, "expected the line of no bead")
}

func TestLine_calls_a_subagent_without_an_agent_type_unknown(t *testing.T) {
	session := worktree + "al-1-cost/s1"
	dir := write(t, files(
		subagent(session, "a1", "", reply("10:00", "m1", "opus", 1, 0, 0, 1)),
		subagent(session, "a2", `{"description":"Look around"}`, reply("10:00", "m2", "opus", 1, 0, 0, 1)),
	))
	tokens := map[string]cost.Tokens{"opus": {OutputTokens: 2, FreshInputTokens: 2}}

	got := line(t, dir, []cost.Bead{bead("al-1")}, "al-1")

	require.Equal(t, []cost.Role{
		{Role: "unknown", Runs: 2, Purposes: []string{"Look around"}, Models: tokens},
	}, got.Roles, "expected both runs under unknown")
}

func TestLine_delivery_time_is_from_start_to_close(t *testing.T) {
	closed := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		started time.Time
		want    *int
	}{
		{name: "rounded to whole minutes", started: time.Date(2026, 3, 2, 11, 58, 20, 0, time.UTC), want: new(2)},
		{name: "nil for a bead never started", started: time.Time{}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, session(worktree+"al-1-cost", "s1"))
			beads := []cost.Bead{{ID: "al-1", Started: tt.started, Closed: closed}}

			got := line(t, dir, beads, "al-1")

			require.Equal(t, tt.want, got.DeliveryMinutes, "expected the delivery time of al-1")
		})
	}
}

// working is the working time of a line and of each of its roles.
type working struct {
	bead  int
	roles map[string]int
}

func workingOf(got cost.Line) working {
	roles := map[string]int{}
	for _, r := range got.Roles {
		roles[r.Role] = r.WorkingMinutes
	}
	return working{bead: got.WorkingMinutes, roles: roles}
}

func TestLine_working_time_is_the_gaps_of_five_minutes_or_less(t *testing.T) {
	const s = worktree + "al-1-cost/s1"
	const red = `{"agentType":"red"}`
	tests := []struct {
		name  string
		files map[string]string
		want  working
	}{
		{
			name:  "a gap of exactly five minutes counts",
			files: map[string]string{s + ".jsonl": rows(userRow("10:00"), userRow("10:05"))},
			want:  working{bead: 5, roles: map[string]int{"main": 5}},
		},
		{
			name:  "a gap a second longer does not",
			files: map[string]string{s + ".jsonl": rows(userRow("10:00"), userRow("10:05:01"))},
			want:  working{bead: 0, roles: map[string]int{"main": 0}},
		},
		{
			name:  "the sum is rounded, not each gap",
			files: map[string]string{s + ".jsonl": rows(userRow("10:00"), userRow("10:00:20"), userRow("10:00:40"), userRow("10:01"))},
			want:  working{bead: 1, roles: map[string]int{"main": 1}},
		},
		{
			name:  "to the nearest minute, upwards too",
			files: map[string]string{s + ".jsonl": rows(userRow("10:00"), userRow("10:01:40"))},
			want:  working{bead: 2, roles: map[string]int{"main": 2}},
		},
		{
			name:  "rows are put in order of time",
			files: map[string]string{s + ".jsonl": rows(userRow("10:08"), userRow("10:00"), userRow("10:04"))},
			want:  working{bead: 8, roles: map[string]int{"main": 8}},
		},
		{
			name: "a row of any type with a timestamp counts, one without does not",
			files: map[string]string{s + ".jsonl": rows(
				userRow("10:00"), `{"type":"system","timestamp":"2026-03-02T10:04:00.000Z"}`, `{"type":"summary","summary":"Work"}`,
			)},
			want: working{bead: 4, roles: map[string]int{"main": 4}},
		},
		{
			name: "runs side by side count once for the bead and each for the role",
			files: files(
				subagent(s, "a1", red, userRow("10:00"), userRow("10:04")),
				subagent(s, "a2", red, userRow("10:00"), userRow("10:04")),
			),
			want: working{bead: 4, roles: map[string]int{"red": 8}},
		},
		{
			name: "rows of another transcript close a gap for the bead only",
			files: files(
				map[string]string{s + ".jsonl": rows(userRow("10:00"), userRow("10:08"))},
				subagent(s, "a1", red, userRow("10:04")),
			),
			want: working{bead: 8, roles: map[string]int{"main": 0, "red": 0}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.files)

			got := line(t, dir, []cost.Bead{bead("al-1")}, "al-1")

			require.Equal(t, tt.want, workingOf(got), "expected the working time of al-1 and its roles")
		})
	}
}

func TestLine_counts_the_tokens_of_each_message_once(t *testing.T) {
	const one = worktree + "al-1-cost/s1.jsonl"
	const two = worktree + "al-1-cost/s2.jsonl"
	plain := reply("10:00", "m1", "opus", 1, 0, 0, 2)
	tests := []struct {
		name  string
		files map[string]string
		want  map[string]cost.Tokens
	}{
		{
			name: "a message on several rows counts once, by the row of its highest output",
			files: map[string]string{one: rows(
				reply("10:00", "m1", "opus", 7, 0, 0, 1),
				reply("10:00", "m1", "opus", 8, 0, 0, 500),
				reply("10:00", "m1", "opus", 9, 0, 0, 300),
			)},
			want: map[string]cost.Tokens{"opus": {OutputTokens: 500, FreshInputTokens: 8}},
		},
		{
			name:  "two messages add up",
			files: map[string]string{one: rows(plain, reply("10:01", "m2", "opus", 3, 0, 0, 4))},
			want:  map[string]cost.Tokens{"opus": {OutputTokens: 6, FreshInputTokens: 4}},
		},
		{
			name:  "a message id counts in each transcript that has it",
			files: map[string]string{one: rows(plain), two: rows(plain)},
			want:  map[string]cost.Tokens{"opus": {OutputTokens: 4, FreshInputTokens: 2}},
		},
		{
			name: "a row that is not an assistant's adds nothing",
			files: map[string]string{one: rows(
				plain,
				`{"type":"user","message":{"id":"m2","model":"opus","usage":{"input_tokens":50,"output_tokens":60}}}`,
			)},
			want: map[string]cost.Tokens{"opus": {OutputTokens: 2, FreshInputTokens: 1}},
		},
		{
			name:  "a model whose counts are all zero is not listed",
			files: map[string]string{one: rows(plain, reply("10:01", "m2", "<synthetic>", 0, 0, 0, 0))},
			want:  map[string]cost.Tokens{"opus": {OutputTokens: 2, FreshInputTokens: 1}},
		},
		{
			name: "a row of a megabyte is read like any other",
			files: map[string]string{one: rows(
				`{"type":"user","message":{"content":"`+strings.Repeat("a", 1<<20)+`"}}`, plain,
			)},
			want: map[string]cost.Tokens{"opus": {OutputTokens: 2, FreshInputTokens: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.files)

			got := line(t, dir, []cost.Bead{bead("al-1")}, "al-1")

			require.Equal(t, tt.want, got.Models, "expected the tokens of al-1")
		})
	}
}

func TestLine_passes_over_and_counts_the_rows_of_its_bead_that_are_not_JSON(t *testing.T) {
	broken := worktree + "al-1-cost/s1.jsonl"
	dir := write(t, map[string]string{
		broken:                          rows("not JSON", reply("10:00", "m1", "opus", 1, 0, 0, 2), `{"type":"assist`),
		worktree + "al-1-cost/s2.jsonl": rows(userRow("10:00")),
		worktree + "al-2-cost/s3.jsonl": rows("not JSON"),
	})
	found, err := cost.Find(dir, root, []cost.Bead{bead("al-1"), bead("al-2")})
	require.NoError(t, err, "expected Find to read the transcripts")

	got, _, skipped, err := found.Line("al-1", time.Time{})

	require.NoError(t, err, "expected Line to pass over the broken rows")
	require.Equal(t, []cost.Skipped{{File: filepath.Join(dir, broken), Rows: 2}}, skipped, "expected the broken rows of al-1's transcripts")
	require.Equal(t, map[string]cost.Tokens{"opus": {OutputTokens: 2, FreshInputTokens: 1}}, got.Models, "expected the other rows to count")
}

func TestLine_names_the_transcript_it_cannot_read(t *testing.T) {
	dir := write(t, session(worktree+"al-1-cost", "s1"))
	path := filepath.Join(dir, worktree+"al-1-cost/s1.jsonl")
	testsetup.MakeUnreadable(t, path)
	found, err := cost.Find(dir, root, []cost.Bead{bead("al-1")})
	require.NoError(t, err, "expected Find to read no transcript")

	_, _, _, err = found.Line("al-1", time.Time{})

	require.ErrorContains(t, err, path, "expected Line to name the file")
}

func TestLine_names_a_transcript_gone_since_it_was_found(t *testing.T) {
	dir := write(t, files(session(worktree+"al-1-cost", "s1"), session(worktree+"al-1-cost", "s2")))
	gone := filepath.Join(dir, worktree+"al-1-cost/s2.jsonl")
	found, err := cost.Find(dir, root, []cost.Bead{bead("al-1")})
	require.NoError(t, err, "expected Find to list the transcripts")
	require.NoError(t, os.Remove(gone), "setup: remove a transcript")

	_, _, _, err = found.Line("al-1", time.Time{})

	require.ErrorContains(t, err, gone, "expected Line to name the transcript that is gone")
}

// linkToNothing puts at path, under dir, a file that is listed and cannot be
// opened as it is not there, as one that disappears during a look.
func linkToNothing(t *testing.T, dir, path string) string {
	t.Helper()
	full := filepath.Join(dir, path)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o700), "setup: make the folder")
	require.NoError(t, os.Symlink(filepath.Join(dir, "gone"), full), "setup: link to nothing")
	return full
}

func TestFind_names_a_session_it_has_to_read_that_is_gone_since_it_was_listed(t *testing.T) {
	dir := write(t, session(rootFolder, "s2"))
	gone := linkToNothing(t, dir, rootFolder+"/s1.jsonl")

	_, err := cost.Find(dir, root, []cost.Bead{bead("al-1")})

	require.ErrorContains(t, err, gone, "expected Find to name the session that is gone")
}

func TestFind_names_the_projects_folder_that_does_not_exist(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "projects")

	_, err := cost.Find(missing, root, []cost.Bead{bead("al-1")})

	require.ErrorContains(t, err, missing, "expected Find to name the missing folder")
}
