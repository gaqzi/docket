// What each transcript did, and which of them are due to be read. Which bead a
// transcript belongs to is in attribute_test.go and session_test.go, with the
// builders used here.

package cost_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docket/internal/cost"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// changed reads the transcripts under dir that are due, in a project whose
// beads are the open al-1 and al-2, with days in UTC.
func changed(t *testing.T, dir string, kept map[cost.Ref]cost.Kept) cost.Changes {
	t.Helper()
	got, err := cost.Changed(dir, root, []cost.Bead{openBead("al-1"), openBead("al-2")}, kept, time.UTC,
		func() bool { return false })
	require.NoError(t, err, "expected Changed to read the transcripts")
	return got
}

// at is a time of 2026-03-02.
func at(hour, minute int) time.Time {
	return time.Date(2026, time.March, 2, hour, minute, 0, 0, time.UTC)
}

// sizeOf is the size of a transcript under dir.
func sizeOf(t *testing.T, dir, path string) int64 {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, path))
	require.NoError(t, err, "setup: stat a transcript")
	return info.Size()
}

func TestChanged_tells_what_a_session_and_its_agent_did(t *testing.T) {
	s1 := rootFolder + "/s1.jsonl"
	a1 := rootFolder + "/s1/subagents/agent-a1.jsonl"
	dir := write(t, map[string]string{
		s1: rows(userRow("10:00"),
			reply("10:01", "m1", "opus", 4, 40, 100, 5),
			reply("10:02", "m2", "opus", 3, 0, 60, 10),
			// The message goes on: its last row counts, once.
			reply("10:03", "m2", "opus", 3, 0, 60, 15),
			reply("10:05", "m3", "haiku", 3, 0, 40, 10)),
		rootFolder + "/s1/subagents/agent-a1.meta.json": `{"agentType":"bjornstack:implementer","description":"Build al-1"}`,
		a1: rows(userRow("11:00"), reply("11:02", "a-m1", "opus", 1, 2, 3, 4)),
	})

	got := changed(t, dir, nil)

	require.Equal(t, cost.Changes{Transcripts: []cost.Transcript{
		{
			ID: "s1", Session: "s1", Role: "main", StartedAt: at(10, 0), EndedAt: at(10, 5),
			Turns: 3, WorkingMinutes: 5, Size: sizeOf(t, dir, s1),
			Did:  &cost.Did{Roles: []string{"bjornstack:implementer"}},
			Days: []cost.Day{{Day: "2026-03-02", Tokens: cost.Tokens{FreshInputTokens: 50, WrittenInputTokens: 40, CachedInputTokens: 200, OutputTokens: 30}}},
		},
		{
			ID: "a1", Session: "s1", Bead: "al-1", Role: "bjornstack:implementer", Description: "Build al-1",
			StartedAt: at(11, 0), EndedAt: at(11, 2), Turns: 1, WorkingMinutes: 2, Size: sizeOf(t, dir, a1),
			Days: []cost.Day{{Day: "2026-03-02", Tokens: cost.Tokens{FreshInputTokens: 3, WrittenInputTokens: 2, CachedInputTokens: 3, OutputTokens: 4}}},
		},
	}}, got, "expected both transcripts")
}

// turnsAndDays is what a transcript's turns add up to.
type turnsAndDays struct {
	turns int
	days  []cost.Day
}

func output(n int64) cost.Tokens { return cost.Tokens{OutputTokens: n} }

func TestChanged_counts_the_turns_of_a_transcript_and_their_tokens_by_day(t *testing.T) {
	// reply3 is a reply of the day after.
	reply3 := func(clock, id string, out int) string {
		return strings.Replace(reply(clock, id, "opus", 0, 0, 0, out), "2026-03-02", "2026-03-03", 1)
	}
	tests := []struct {
		name string
		zone *time.Location
		rows []string
		want turnsAndDays
	}{
		{
			name: "each day in order",
			zone: time.UTC,
			rows: []string{reply3("00:01", "m2", 20), reply("23:59", "m1", "opus", 0, 0, 0, 10)},
			want: turnsAndDays{turns: 2, days: []cost.Day{{Day: "2026-03-02", Tokens: output(10)}, {Day: "2026-03-03", Tokens: output(20)}}},
		},
		{
			name: "the day of the zone given",
			zone: time.FixedZone("east", 3600),
			rows: []string{reply("22:59", "m1", "opus", 0, 0, 0, 10), reply("23:00", "m2", "opus", 0, 0, 0, 20)},
			want: turnsAndDays{turns: 2, days: []cost.Day{{Day: "2026-03-02", Tokens: output(10)}, {Day: "2026-03-03", Tokens: output(20)}}},
		},
		{
			name: "none for a message that took nothing, which no model wrote",
			zone: time.UTC,
			rows: []string{reply("10:00", "m1", "opus", 0, 0, 0, 10), reply("10:00", "e1", "<synthetic>", 0, 0, 0, 0)},
			want: turnsAndDays{turns: 1, days: []cost.Day{{Day: "2026-03-02", Tokens: output(10)}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, map[string]string{rootFolder + "/s1.jsonl": rows(tt.rows...)})

			got, err := cost.Changed(dir, root, nil, nil, tt.zone, func() bool { return false })

			require.NoError(t, err, "expected Changed to read the transcript")
			require.Len(t, got.Transcripts, 1, "expected s1")
			require.Equal(t, tt.want, turnsAndDays{got.Transcripts[0].Turns, got.Transcripts[0].Days}, "expected the turns and days")
		})
	}
}

func TestChanged_leaves_out_a_transcript_without_a_turn(t *testing.T) {
	dir := write(t, map[string]string{rootFolder + "/s1.jsonl": rows(userRow("10:00"))})

	got := changed(t, dir, nil)

	require.Empty(t, got, "expected nothing")
}

// keptOf is what docket keeps once it has logged what was found.
func keptOf(found cost.Changes) map[cost.Ref]cost.Kept {
	kept := map[cost.Ref]cost.Kept{}
	for _, t := range found.Transcripts {
		of := cost.Kept{Bead: t.Bead, Size: t.Size}
		// Docket works out a purpose of what a session did.
		if t.Did != nil {
			of.Purpose = "other"
		}
		kept[cost.Ref{Session: t.Session, ID: t.ID}] = of
	}
	return kept
}

// beadsOf is the bead of each transcript found, by id.
func beadsOf(found cost.Changes) map[string]string {
	of := map[string]string{}
	for _, t := range found.Transcripts {
		of[t.ID] = t.Bead
	}
	return of
}

// appendRows adds rows to a transcript under dir.
func appendRows(t *testing.T, dir, path, more string) {
	t.Helper()
	full := filepath.Join(dir, path)
	held, err := os.ReadFile(full)
	require.NoError(t, err, "setup: read a transcript")
	require.NoError(t, os.WriteFile(full, append(held, more...), 0o600), "setup: add rows")
}

// move moves files or folders under dir from one folder under it to another.
func move(t *testing.T, dir, from, to string, names ...string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, to), 0o700), "setup: make the folder")
	for _, name := range names {
		require.NoError(t, os.Rename(filepath.Join(dir, from, name), filepath.Join(dir, to, name)), "setup: move %s", name)
	}
}

// sessionAndAgent is s1 of the main checkout with its agent a1, whose
// description names no bead, and its agent a2, which names al-2.
func sessionAndAgent() map[string]string {
	return files(
		session(rootFolder, "s1"),
		agent(rootFolder+"/s1", "a1", "Find the caller", ""),
		agent(rootFolder+"/s1", "a2", "Review al-2", ""),
	)
}

func TestChanged_reads_a_transcript_whose_file_has_another_size_than_kept(t *testing.T) {
	dir := write(t, sessionAndAgent())
	kept := keptOf(changed(t, dir, nil))

	require.Empty(t, changed(t, dir, kept), "expected nothing new")

	appendRows(t, dir, rootFolder+"/s1.jsonl", rows(reply("10:01", "m2", "opus", 0, 0, 0, 1)))
	got := changed(t, dir, kept)

	require.Len(t, got.Transcripts, 1, "expected s1 alone")
	require.Equal(t, []any{"s1", 2}, []any{got.Transcripts[0].ID, got.Transcripts[0].Turns}, "expected s1 with both turns")
}

func TestChanged_does_not_open_a_transcript_kept_at_its_size(t *testing.T) {
	dir := write(t, sessionAndAgent())
	kept := keptOf(changed(t, dir, nil))
	testsetup.MakeUnreadable(t, filepath.Join(dir, rootFolder+"/s1.jsonl"))
	testsetup.MakeUnreadable(t, filepath.Join(dir, rootFolder+"/s1/subagents/agent-a1.jsonl"))

	got := changed(t, dir, kept)

	require.Empty(t, got, "expected nothing read and nothing named")
}

func TestChanged_gives_a_new_agent_the_bead_kept_for_its_session(t *testing.T) {
	dir := write(t, session(rootFolder, "s1"))
	kept := keptOf(changed(t, dir, nil))
	// The session's rows, which are not read again, would place it elsewhere.
	kept[cost.Ref{Session: "s1", ID: "s1"}] = cost.Kept{Bead: "al-2", Size: sizeOf(t, dir, rootFolder+"/s1.jsonl")}
	testsetup.WriteFiles(t, dir, agent(rootFolder+"/s1", "a1", "Find the caller", ""))

	got := changed(t, dir, kept)

	require.Equal(t, map[string]string{"a1": "al-2"}, beadsOf(got), "expected the agent on al-2")
}

func TestChanged_reads_a_session_that_moved_to_a_beads_worktree_and_the_agents_that_took_its_bead(t *testing.T) {
	to := worktree + "al-1-cost"
	tests := []struct {
		name  string
		moved []string
	}{
		{name: "its transcript alone", moved: []string{"s1.jsonl"}},
		{name: "with its agents", moved: []string{"s1.jsonl", "s1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, sessionAndAgent())
			kept := keptOf(changed(t, dir, nil))
			move(t, dir, rootFolder, to, tt.moved...)

			got := changed(t, dir, kept)

			require.Equal(t, map[string]string{"s1": "al-1", "a1": "al-1"}, beadsOf(got),
				"expected the session and the agent that names no bead, not the one on al-2")
		})
	}
}

// forgetPurposes leaves kept as a docket from before the purposes kept it.
func forgetPurposes(kept map[cost.Ref]cost.Kept) {
	for ref, of := range kept {
		kept[ref] = cost.Kept{Bead: of.Bead, Size: of.Size}
	}
}

func TestChanged_reads_again_a_session_on_no_bead_that_is_kept_without_a_purpose(t *testing.T) {
	dir := write(t, files(sessionAndAgent(), session(worktree+"al-1-cost", "s2")))
	kept := keptOf(changed(t, dir, nil))
	forgetPurposes(kept)

	got := changed(t, dir, kept)

	require.Equal(t, map[string]*cost.Did{"s1": {Roles: []string{"worker", "worker"}}}, didsOf(got),
		"expected s1 alone, not its agents or the session on a bead")
	maps.Copy(kept, keptOf(got))
	require.Empty(t, changed(t, dir, kept), "expected nothing once it has its purpose")
}

func TestChanged_leaves_a_session_without_a_purpose_whose_transcript_is_gone(t *testing.T) {
	dir := write(t, sessionAndAgent())
	kept := keptOf(changed(t, dir, nil))
	kept[cost.Ref{Session: "s1", ID: "s1"}] = cost.Kept{Size: sizeOf(t, dir, rootFolder+"/s1.jsonl")}
	require.NoError(t, os.Remove(filepath.Join(dir, rootFolder+"/s1.jsonl")), "setup: delete the transcript")

	got := changed(t, dir, kept)

	require.Empty(t, got, "expected nothing read and nothing named")
}

// halfRow is a row of an assistant's message that is not yet written whole.
const halfRow = `{"type":"assistant","timestamp":"2026-03-02T10:01:00Z","message":{"id":"m2","mod`

func TestChanged_passes_over_a_last_row_that_is_half_written_without_counting_it(t *testing.T) {
	path := rootFolder + "/s1.jsonl"
	dir := write(t, map[string]string{path: labelled("s1") + halfRow})

	got := changed(t, dir, nil)

	require.Empty(t, got.Skipped, "expected the half row not told of")
	require.Len(t, got.Transcripts, 1, "expected s1")
	require.Equal(t, 1, got.Transcripts[0].Turns, "expected s1 without the half row")

	appendRows(t, dir, path, `el":"opus","usage":{"output_tokens":1}}}`+"\n")
	got = changed(t, dir, keptOf(got))

	require.Len(t, got.Transcripts, 1, "expected s1 again")
	require.Equal(t, 2, got.Transcripts[0].Turns, "expected the row once it is whole")
}

func TestChanged_tells_of_the_rows_that_are_not_JSON_in_a_transcript(t *testing.T) {
	path := rootFolder + "/s1.jsonl"
	dir := write(t, map[string]string{path: "not JSON\n" + labelled("s1")})

	got := changed(t, dir, nil)

	require.Equal(t, []cost.Skipped{{File: filepath.Join(dir, path), Rows: 1}}, got.Skipped, "expected the broken row told of")
}

// unreadNames says of each error of Unread which of the paths under dir it
// names, "" for none.
func unreadNames(dir string, found cost.Changes, paths ...string) []string {
	var named []string
	for _, err := range found.Unread {
		of := ""
		for _, path := range paths {
			if strings.Contains(err.Error(), filepath.Join(dir, path)) {
				of = path
			}
		}
		named = append(named, of)
	}
	return named
}

func TestChanged_holds_back_an_unreadable_session_and_the_agents_that_take_its_bead(t *testing.T) {
	tests := []struct {
		name   string
		folder string
		// want is the bead of each transcript found.
		want map[string]string
	}{
		{name: "of the main checkout", folder: rootFolder, want: map[string]string{"a2": "al-2", "s2": ""}},
		{name: "of a bead's worktree", folder: worktree + "al-1-cost", want: map[string]string{"a2": "al-2", "s2": "al-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.folder + "/s1.jsonl"
			dir := write(t, files(
				session(tt.folder, "s1"),
				session(tt.folder, "s2"),
				agent(tt.folder+"/s1", "a1", "Find the caller", ""),
				agent(tt.folder+"/s1", "a2", "Review al-2", ""),
			))
			testsetup.MakeUnreadable(t, filepath.Join(dir, path))

			got := changed(t, dir, nil)

			require.Equal(t, tt.want, beadsOf(got), "expected all but s1 and a1")
			require.Equal(t, []string{path}, unreadNames(dir, got, path), "expected s1's file named")

			require.NoError(t, os.Chmod(filepath.Join(dir, path), 0o600), "setup: make s1 readable")
			require.Contains(t, beadsOf(changed(t, dir, keptOf(got))), "s1", "expected s1 once it can be read")
		})
	}
}

func TestChanged_names_an_agent_whose_meta_file_cannot_be_read_and_leaves_it_for_later(t *testing.T) {
	meta := rootFolder + "/s1/subagents/agent-a1.meta.json"
	dir := write(t, sessionAndAgent())
	testsetup.MakeUnreadable(t, filepath.Join(dir, meta))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]string{"s1": "", "a2": "al-2"}, beadsOf(got), "expected all but a1")
	require.Equal(t, []string{meta}, unreadNames(dir, got, meta), "expected a1's meta file named")

	require.NoError(t, os.Chmod(filepath.Join(dir, meta), 0o600), "setup: make the meta file readable")
	require.Equal(t, map[string]string{"s1": "", "a1": ""}, beadsOf(changed(t, dir, keptOf(got))),
		"expected a1 once it can be read, and s1 with its purpose")
}

func TestChanged_names_the_meta_file_of_an_agent_of_a_session_that_cannot_be_read(t *testing.T) {
	path := rootFolder + "/s1.jsonl"
	meta := rootFolder + "/s1/subagents/agent-a1.meta.json"
	dir := write(t, files(session(rootFolder, "s1"), agent(rootFolder+"/s1", "a1", "Find the caller", "")))
	testsetup.MakeUnreadable(t, filepath.Join(dir, path))
	testsetup.MakeUnreadable(t, filepath.Join(dir, meta))

	got := changed(t, dir, nil)

	require.Equal(t, []string{path, meta}, unreadNames(dir, got, path, meta), "expected both files named")
}

func TestChanged_names_a_folder_of_a_session_it_cannot_list_and_reads_the_rest(t *testing.T) {
	agents := rootFolder + "/s1/subagents"
	dir := write(t, files(sessionAndAgent(), session(rootFolder, "s2")))
	testsetup.MakeUnreadable(t, filepath.Join(dir, agents))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]string{"s1": "", "s2": ""}, beadsOf(got), "expected the sessions")
	require.Equal(t, []string{agents}, unreadNames(dir, got, agents), "expected the folder named")
}

func TestChanged_takes_the_bead_of_the_worktree_for_agents_whose_session_has_no_transcript(t *testing.T) {
	dir := write(t, agent(worktree+"al-1-cost/s1", "a1", "Find the caller", ""))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]string{"a1": "al-1"}, beadsOf(got), "expected the agent on the folder's bead")
}

func TestChanged_reads_the_longer_of_two_transcripts_of_one_session(t *testing.T) {
	longer := rows(reply("10:00", "m1", "opus", 0, 0, 0, 1), reply("10:01", "m2", "opus", 0, 0, 0, 1))
	tests := []struct {
		name  string
		files map[string]string
		want  map[string]string
	}{
		{
			name:  "in the worktree",
			files: map[string]string{rootFolder + "/s1.jsonl": labelled("s1"), worktree + "al-1-cost/s1.jsonl": longer},
			want:  map[string]string{"s1": "al-1"},
		},
		{
			name:  "in the main checkout",
			files: map[string]string{rootFolder + "/s1.jsonl": longer, worktree + "al-1-cost/s1.jsonl": labelled("s1")},
			want:  map[string]string{"s1": ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.files)

			got := changed(t, dir, nil)

			require.Len(t, got.Transcripts, 1, "expected s1 once")
			require.Equal(t, tt.want, beadsOf(got), "expected the bead of the longer one")
			require.Empty(t, changed(t, dir, keptOf(got)), "expected nothing new at the next look")
		})
	}
}

func TestChanged_reads_nothing_more_once_ended(t *testing.T) {
	dir := write(t, files(session(rootFolder, "s1"), session(rootFolder, "s2")))
	asked := 0

	got, err := cost.Changed(dir, root, nil, nil, time.UTC, func() bool { asked++; return asked > 1 })

	require.NoError(t, err, "expected an end to be no failure")
	require.Len(t, got.Transcripts, 1, "expected s1 alone")
}

func TestChanged_names_the_projects_folder_that_does_not_exist(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "projects")

	_, err := cost.Changed(missing, root, nil, nil, time.UTC, func() bool { return false })

	require.ErrorContains(t, err, missing, "expected Changed to name the missing folder")
}

// untimed is a reply of a message in a row without a timestamp.
func untimed(id string, out int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"id":%q,"model":"opus","usage":{"output_tokens":%d}}}`, id, out)
}

func TestChanged_leaves_out_the_turns_without_a_time_and_says_how_many(t *testing.T) {
	tests := []struct {
		name string
		rows []string
		// want is what the turns of s1 add up to, none for a session left out,
		// and untimed how many are told of as left out.
		want    []turnsAndDays
		untimed int
	}{
		{name: "no row has a time", rows: []string{untimed("m1", 5)}, untimed: 1},
		{
			name:    "some rows have none",
			rows:    []string{reply("10:00", "m1", "opus", 0, 0, 0, 10), untimed("m2", 5), untimed("m3", 5)},
			want:    []turnsAndDays{{turns: 1, days: []cost.Day{{Day: "2026-03-02", Tokens: output(10)}}}},
			untimed: 2,
		},
		{
			name: "a message with a time in an earlier row has one",
			rows: []string{reply("10:00", "m1", "opus", 0, 0, 0, 10), untimed("m1", 15)},
			want: []turnsAndDays{{turns: 1, days: []cost.Day{{Day: "2026-03-02", Tokens: output(15)}}}},
		},
		{
			name: "a message with a time in a later row of fewer tokens has one",
			rows: []string{untimed("m1", 15), reply("10:00", "m1", "opus", 0, 0, 0, 10)},
			want: []turnsAndDays{{turns: 1, days: []cost.Day{{Day: "2026-03-02", Tokens: output(15)}}}},
		},
		{
			name: "a later row of fewer tokens does not move a message that has a time",
			rows: []string{reply("10:00", "m1", "opus", 0, 0, 0, 15),
				strings.Replace(reply("10:00", "m1", "opus", 0, 0, 0, 10), "2026-03-02", "2026-03-03", 1)},
			want: []turnsAndDays{{turns: 1, days: []cost.Day{{Day: "2026-03-02", Tokens: output(15)}}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, files(map[string]string{rootFolder + "/s1.jsonl": rows(tt.rows...)}, session(rootFolder, "s2")))

			got := changed(t, dir, nil)

			require.Equal(t, tt.want, turnsOf(got, "s1"), "expected the turns of s1 that have a time")
			require.Equal(t, tt.untimed, untimedIn(got, filepath.Join(dir, rootFolder+"/s1.jsonl")), "expected those without told of")
			require.Contains(t, beadsOf(got), "s2", "expected the other session logged")
		})
	}
}

// turnsOf is what the turns add up to of each transcript found with the id.
func turnsOf(found cost.Changes, id string) []turnsAndDays {
	var of []turnsAndDays
	for _, t := range found.Transcripts {
		if t.ID == id {
			of = append(of, turnsAndDays{turns: t.Turns, days: t.Days})
		}
	}
	return of
}

// untimedIn is how many turns of the file are told of as left out for lacking a
// time.
func untimedIn(found cost.Changes, path string) int {
	turns := 0
	for _, u := range found.Untimed {
		if u.File == path {
			turns += u.Rows
		}
	}
	return turns
}

func TestChanged_leaves_out_a_file_that_names_no_session_or_agent(t *testing.T) {
	dir := write(t, files(
		session(rootFolder, "s1"),
		map[string]string{
			rootFolder + "/.jsonl":                    labelled("none"),
			rootFolder + "/s1/subagents/agent-.jsonl": labelled("none"),
		},
	))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]string{"s1": ""}, beadsOf(got), "expected s1 alone")
}

func TestChanged_reads_an_agent_once_the_bead_named_for_it_is_another_than_kept(t *testing.T) {
	meta := rootFolder + "/s1/subagents/agent-a1.meta.json"
	dir := write(t, files(
		session(rootFolder, "s1"),
		agent(rootFolder+"/s1", "a1", "Review al-2", ""),
		agent(rootFolder+"/s1", "a2", "Find the caller", "a1"),
	))
	testsetup.MakeUnreadable(t, filepath.Join(dir, meta))
	first := changed(t, dir, nil)
	require.Equal(t, map[string]string{"s1": "", "a2": ""}, beadsOf(first), "setup: expected a2 on no bead")
	require.NoError(t, os.Chmod(filepath.Join(dir, meta), 0o600), "setup: make the meta file readable")

	got := changed(t, dir, keptOf(first))

	require.Equal(t, map[string]string{"s1": "", "a1": "al-2", "a2": "al-2"}, beadsOf(got),
		"expected a2 on the bead its parent names, and s1 with its purpose")
}

func TestChanged_reads_a_kept_transcript_whose_file_got_smaller(t *testing.T) {
	dir := write(t, session(rootFolder, "s1"))
	kept := keptOf(changed(t, dir, nil))
	s1 := cost.Ref{Session: "s1", ID: "s1"}
	kept[s1] = cost.Kept{Size: kept[s1].Size + 1, Purpose: "other"}

	got := changed(t, dir, kept)

	require.Equal(t, map[string]string{"s1": ""}, beadsOf(got), "expected s1 read again")
}

func TestChanged_takes_the_times_of_rows_in_any_order(t *testing.T) {
	dir := write(t, map[string]string{rootFolder + "/s1.jsonl": rows(
		reply("10:05", "m2", "opus", 0, 0, 0, 1),
		reply("10:01", "m1", "opus", 0, 0, 0, 1))})

	got := changed(t, dir, nil)

	require.Len(t, got.Transcripts, 1, "expected s1")
	s1 := got.Transcripts[0]
	require.Equal(t, []any{at(10, 1), at(10, 5), 4}, []any{s1.StartedAt, s1.EndedAt, s1.WorkingMinutes},
		"expected the earliest, the latest and the time between")
}

func TestChanged_leaves_a_session_on_no_bead_whose_agents_alone_are_in_a_beads_worktree(t *testing.T) {
	dir := write(t, files(session(rootFolder, "s1"), agent(worktree+"al-1-cost/s1", "a1", "Find the caller", "")))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]string{"s1": "", "a1": ""}, beadsOf(got), "expected both on no bead")
}

func TestFind_gives_the_agents_of_a_session_in_two_folders_the_bead_of_its_longer_transcript(t *testing.T) {
	dir := write(t, files(
		map[string]string{
			rootFolder + "/s1.jsonl":             rows(said("Beads: al-2"), reply("10:00", "m-long", "long", 1, 0, 0, 1)),
			worktree + "al-1-cost" + "/s1.jsonl": labelled("short"),
		},
		agent(rootFolder+"/s1", "a1", "Find the caller", ""),
	))
	beads := []cost.Bead{bead("al-1"), bead("al-2")}

	found, err := cost.Find(dir, root, beads)

	require.NoError(t, err, "expected Find to read the folders")
	require.Equal(t, map[string][]string{"al-1": {"short"}, "al-2": {"a1", "long"}}, attributed(t, found, beads, time.Time{}),
		"expected the agent with the longer transcript")
}

func TestChanged_keeps_on_its_bead_what_is_kept_on_one_that_bd_no_longer_lists(t *testing.T) {
	tests := []struct {
		name string
		// beads are those bd lists, none without a beads database.
		beads []cost.Bead
		// folder holds the session's transcript.
		folder string
	}{
		{name: "in the main checkout", beads: []cost.Bead{openBead("al-1"), openBead("al-2")}, folder: rootFolder},
		{name: "in another bead's worktree", beads: []cost.Bead{openBead("al-1")}, folder: worktree + "al-1-cost"},
		{name: "with no beads database", folder: rootFolder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.folder + "/s1.jsonl"
			dir := write(t, files(session(tt.folder, "s1"), agent(tt.folder+"/s1", "a1", "Review al-2", "")))
			// Both were logged on al-9, which bd lists no more.
			kept := map[cost.Ref]cost.Kept{
				{Session: "s1", ID: "s1"}: {Bead: "al-9", Size: sizeOf(t, dir, path)},
				{Session: "s1", ID: "a1"}: {Bead: "al-9", Size: sizeOf(t, dir, tt.folder+"/s1/subagents/agent-a1.jsonl")},
			}
			look := func() cost.Changes {
				got, err := cost.Changed(dir, root, tt.beads, kept, time.UTC, func() bool { return false })
				require.NoError(t, err, "expected Changed to read the transcripts")
				return got
			}

			require.Empty(t, look(), "expected neither due")

			appendRows(t, dir, path, rows(reply("10:01", "m2", "opus", 0, 0, 0, 1)))
			appendRows(t, dir, tt.folder+"/s1/subagents/agent-a1.jsonl", rows(reply("10:01", "a-m2", "opus", 0, 0, 0, 1)))
			testsetup.WriteFiles(t, dir, agent(tt.folder+"/s1", "a3", "Find the caller", ""))
			got := look()

			require.Equal(t, map[string]string{"s1": "al-9", "a1": "al-9", "a3": "al-9"}, beadsOf(got),
				"expected what grew to stay on al-9, and a new agent of the session on it")
			require.Nil(t, didsOf(got)["s1"], "expected no purpose for a session on a bead")
		})
	}
}

func TestChanged_names_a_transcript_that_disappears_while_it_looks(t *testing.T) {
	tests := []struct {
		name string
		gone string
		// want is the bead of each transcript found.
		want map[string]string
	}{
		{name: "a session's", gone: rootFolder + "/s1.jsonl", want: map[string]string{"a2": "al-2"}},
		{name: "an agent's", gone: rootFolder + "/s1/subagents/agent-a1.jsonl", want: map[string]string{"s1": "", "a2": "al-2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, sessionAndAgent())
			gone := filepath.Join(dir, tt.gone)
			// Changed asks whether it has ended before each transcript it reads,
			// and has listed them all by then.
			remove := func() bool {
				if err := os.Remove(gone); err != nil {
					assert.ErrorIs(t, err, os.ErrNotExist, "setup: remove the transcript")
				}
				return false
			}

			got, err := cost.Changed(dir, root, []cost.Bead{openBead("al-2")}, nil, time.UTC, remove)

			require.NoError(t, err, "expected the rest to be read")
			require.Equal(t, tt.want, beadsOf(got), "expected all but what is gone, and what waits for it")
			require.Equal(t, []string{tt.gone}, unreadNames(dir, got, tt.gone), "expected the transcript named")
		})
	}
}

// parentAndChild is s1 on no bead, its agent a1, which names al-2, and a1's
// agent a2, which names no bead.
func parentAndChild() map[string]string {
	return files(
		session(rootFolder, "s1"),
		agent(rootFolder+"/s1", "a1", "Review al-2", ""),
		agent(rootFolder+"/s1", "a2", "Find the caller", "a1"),
	)
}

// remove deletes files under dir.
func remove(t *testing.T, dir string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.Remove(filepath.Join(dir, path)), "setup: delete %s", path)
	}
}

func TestChanged_leaves_a_kept_agent_on_its_bead_without_the_meta_file_that_named_it(t *testing.T) {
	a1 := rootFolder + "/s1/subagents/agent-a1"
	tests := []struct {
		name string
		lose func(t *testing.T, dir string)
	}{
		{name: "the parent's meta file is deleted", lose: func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, a1+".meta.json")
		}},
		{name: "both the parent's files are deleted", lose: func(t *testing.T, dir string) {
			t.Helper()
			remove(t, dir, a1+".meta.json", a1+".jsonl")
		}},
		{name: "the parent's meta file cannot be read", lose: func(t *testing.T, dir string) {
			t.Helper()
			testsetup.MakeUnreadable(t, filepath.Join(dir, a1+".meta.json"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, parentAndChild())
			kept := keptOf(changed(t, dir, nil))
			tt.lose(t, dir)

			got := changed(t, dir, kept)

			require.Empty(t, got, "expected neither agent read again")

			appendRows(t, dir, rootFolder+"/s1/subagents/agent-a2.jsonl", rows(reply("10:01", "a-m2", "opus", 0, 0, 0, 1)))
			got = changed(t, dir, kept)

			require.Equal(t, map[string]string{"a2": "al-2"}, beadsOf(got), "expected a2, which grew, still on al-2")
		})
	}
}

func TestChanged_has_an_agent_without_a_meta_file_follow_its_session_only_when_it_took_its_bead(t *testing.T) {
	dir := write(t, parentAndChild())
	testsetup.WriteFiles(t, dir, subagent(rootFolder+"/s1", "a3", "", reply("10:00", "m-a3", "opus", 0, 0, 0, 1)))
	kept := keptOf(changed(t, dir, nil))
	remove(t, dir, rootFolder+"/s1/subagents/agent-a1.meta.json")
	move(t, dir, rootFolder, worktree+"al-1-cost", "s1.jsonl", "s1")

	got := changed(t, dir, kept)

	require.Equal(t, map[string]string{"s1": "al-1", "a3": "al-1"}, beadsOf(got),
		"expected the agent that took its session's bead to follow, not those on al-2")
}

func TestChanged_does_not_hold_an_agent_that_stays_on_its_bead_back_for_its_unreadable_session(t *testing.T) {
	s1 := rootFolder + "/s1.jsonl"
	dir := write(t, parentAndChild())
	kept := keptOf(changed(t, dir, nil))
	remove(t, dir, rootFolder+"/s1/subagents/agent-a1.meta.json")
	grow(t, dir, s1, rootFolder+"/s1/subagents/agent-a2.jsonl")
	testsetup.MakeUnreadable(t, filepath.Join(dir, s1))

	got := changed(t, dir, kept)

	require.Equal(t, map[string]string{"a2": "al-2"}, beadsOf(got), "expected a2 logged on al-2")
}

func TestChanged_holds_back_for_an_unreadable_session_only_the_agents_on_its_unlisted_bead(t *testing.T) {
	s1, s2 := rootFolder+"/s1.jsonl", rootFolder+"/s2.jsonl"
	a1, a2 := rootFolder+"/s1/subagents/agent-a1.jsonl", rootFolder+"/s2/subagents/agent-a2.jsonl"
	dir := write(t, files(
		session(rootFolder, "s1"),
		agent(rootFolder+"/s1", "a1", "Review al-9", ""),
		session(rootFolder, "s2"),
		agent(rootFolder+"/s2", "a2", "Review al-9", ""),
	))
	// bd lists al-9 no more. s1 is on no bead, its agent a1 is on al-9, and s2
	// and its agent a2 are both on al-9.
	kept := map[cost.Ref]cost.Kept{
		{Session: "s1", ID: "s1"}: {Size: sizeOf(t, dir, s1)},
		{Session: "s1", ID: "a1"}: {Bead: "al-9", Size: sizeOf(t, dir, a1)},
		{Session: "s2", ID: "s2"}: {Bead: "al-9", Size: sizeOf(t, dir, s2)},
		{Session: "s2", ID: "a2"}: {Bead: "al-9", Size: sizeOf(t, dir, a2)},
	}
	grow(t, dir, s1, a1, s2, a2)
	testsetup.MakeUnreadable(t, filepath.Join(dir, s1))
	testsetup.MakeUnreadable(t, filepath.Join(dir, s2))

	got := changed(t, dir, kept)

	require.Equal(t, map[string]string{"a1": "al-9"}, beadsOf(got), "expected a1 alone, logged on al-9")
}
