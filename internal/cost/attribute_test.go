// Which bead a transcript belongs to, and which transcripts a line reads.

package cost_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"docket/internal/cost"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

const (
	// root is the project's main checkout, and rootFolder the name Claude
	// Code gives its transcripts' folder.
	root       = "/home/u/caf\u00e9_shop.v2"
	rootFolder = "-home-u-caf--shop-v2"
	// worktree starts the folder of a worktree's transcripts.
	worktree = rootFolder + "--claude-worktrees-"
)

// bead is a closed bead.
func bead(id string) cost.Bead {
	return cost.Bead{ID: id, Closed: time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)}
}

func openBead(id string) cost.Bead { return cost.Bead{ID: id} }

func rows(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// stamp is the timestamp of a row at a time of 2026-03-02, as 10:04 or
// 10:00:20.
func stamp(clock string) string {
	if len(clock) == len("10:04") {
		clock += ":00"
	}
	return "2026-03-02T" + clock + ".000Z"
}

func userRow(clock string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":"Go on"}}`, stamp(clock))
}

// reply is a row of an assistant's message.
func reply(clock, id, model string, input, cacheWrite, cacheRead, output int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":%q,"usage":`+
		`{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d}}}`,
		stamp(clock), id, model, input, cacheWrite, cacheRead, output)
}

// labelled is a transcript that shows on its line as the model label.
func labelled(label string) string { return rows(reply("10:00", "m-"+label, label, 1, 0, 0, 1)) }

// session is the transcript of a session, labelled by its id.
func session(folder, id string) map[string]string {
	return map[string]string{folder + "/" + id + ".jsonl": labelled(id)}
}

// subagent is the transcript of a subagent of the session at sessionPath, with
// its meta file unless meta is empty. The id may start with folders under
// subagents/.
func subagent(sessionPath, id, meta string, lines ...string) map[string]string {
	path := filepath.Join(sessionPath, "subagents", filepath.Dir(id), "agent-"+filepath.Base(id))
	written := map[string]string{path + ".jsonl": rows(lines...)}
	if meta != "" {
		written[path+".meta.json"] = meta
	}
	return written
}

// agent is a subagent labelled by its id, whose meta holds the description and,
// unless empty, the parent's id.
func agent(sessionPath, id, description, parent string) map[string]string {
	meta := fmt.Sprintf(`{"agentType":"worker","description":%q}`, description)
	if parent != "" {
		meta = fmt.Sprintf(`{"agentType":"worker","description":%q,"parentAgentId":%q}`, description, parent)
	}
	return subagent(sessionPath, id, meta, reply("10:00", "m-"+filepath.Base(id), filepath.Base(id), 1, 0, 0, 1))
}

func files(sets ...map[string]string) map[string]string {
	all := map[string]string{}
	for _, set := range sets {
		maps.Copy(all, set)
	}
	return all
}

// write makes a projects folder holding the transcripts.
func write(t *testing.T, transcripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	testsetup.WriteFiles(t, dir, transcripts)
	return dir
}

// attributed is, for each line there is, the labels of the transcripts on it.
func attributed(t *testing.T, found *cost.Transcripts, beads []cost.Bead, changedAfter time.Time) map[string][]string {
	t.Helper()
	ids := []string{""}
	for _, b := range beads {
		ids = append(ids, b.ID)
	}
	return labelsOn(t, found, changedAfter, ids...)
}

// labelsOn is, for each of the ids that has a line, the labels of the
// transcripts on it.
func labelsOn(t *testing.T, found *cost.Transcripts, changedAfter time.Time, ids ...string) map[string][]string {
	t.Helper()
	lines := map[string][]string{}
	for _, id := range ids {
		got, ok, _, err := found.Line(id, changedAfter)
		require.NoError(t, err, "expected Line to read the transcripts of %q", id)
		if ok {
			lines[id] = slices.Sorted(maps.Keys(got.Models))
		}
	}
	return lines
}

func TestFind_attributes_each_transcript_to_a_bead_or_to_none(t *testing.T) {
	const main = rootFolder + "/s1"
	tests := []struct {
		name  string
		beads []cost.Bead
		files map[string]string
		want  map[string][]string
	}{
		{
			name:  "a subagent whose description names one bead is that bead's, wherever it ran",
			beads: []cost.Bead{bead("al-1"), bead("al-2")},
			files: agent(worktree+"al-2-cost/s1", "a1", "Build al-1", ""),
			want:  map[string][]string{"al-1": {"a1"}},
		},
		{
			name:  "a description that names two beads names none",
			beads: []cost.Bead{bead("al-1"), bead("al-2"), bead("al-3")},
			files: files(
				agent(worktree+"al-3-cost/s2", "a1", "Compare al-1 with al-2", ""),
				agent(main, "a2", "Compare al-1 with al-2", ""),
			),
			want: map[string][]string{"al-3": {"a1"}, "": {"a2"}},
		},
		{
			name:  "an id named twice is one bead named",
			beads: []cost.Bead{bead("al-1")},
			files: agent(main, "a1", "Fix al-1 as al-1 asks", ""),
			want:  map[string][]string{"al-1": {"a1"}},
		},
		{
			name:  "an id is not found inside a longer one",
			beads: []cost.Bead{bead("al-1"), bead("al-10"), bead("al-1.2")},
			files: files(
				agent(main, "a1", "Build al-10", ""),
				agent(main, "a2", "Build al-1.2", ""),
				agent(main, "a3", "Build al-1.", ""),
			),
			want: map[string][]string{"al-10": {"a1"}, "al-1.2": {"a2"}, "al-1": {"a3"}},
		},
		{
			name:  "nor inside one that is no bead of the project",
			beads: []cost.Bead{bead("al-1")},
			files: files(agent(main, "a1", "Build al-10", ""), agent(main, "a2", "Build al-1.2", "")),
			want:  map[string][]string{"": {"a1", "a2"}},
		},
		{
			name:  "a subagent naming no bead is its parent's, two deep",
			beads: []cost.Bead{bead("al-1")},
			files: files(
				session(rootFolder, "s1"),
				agent(main, "a1", "Build al-1", ""),
				agent(main, "a2", "Make the tests pass", "a1"),
				agent(main, "a3", "Look it up", "a2"),
			),
			want: map[string][]string{"al-1": {"a1", "a2", "a3"}, "": {"s1"}},
		},
		{
			name:  "the parent's bead goes before the worktree's",
			beads: []cost.Bead{bead("al-1"), bead("al-2")},
			files: files(
				session(worktree+"al-2-cost", "s1"),
				agent(worktree+"al-2-cost/s1", "a1", "Build al-1", ""),
				agent(worktree+"al-2-cost/s1", "a2", "Make the tests pass", "a1"),
			),
			want: map[string][]string{"al-1": {"a1", "a2"}, "al-2": {"s1"}},
		},
		{
			name:  "the bead a description names goes before the parent's",
			beads: []cost.Bead{bead("al-1"), bead("al-2")},
			files: files(agent(main, "a1", "Build al-1", ""), agent(main, "a2", "Review al-2", "a1")),
			want:  map[string][]string{"al-1": {"a1"}, "al-2": {"a2"}},
		},
		{
			name:  "a parent without a transcript leaves the worktree's bead",
			beads: []cost.Bead{bead("al-1")},
			files: agent(worktree+"al-1-cost/s1", "a2", "Make the tests pass", "gone"),
			want:  map[string][]string{"al-1": {"a2"}},
		},
		{
			name:  "a parent is one of the same session",
			beads: []cost.Bead{bead("al-1")},
			files: files(
				agent(main, "a1", "Build al-1", ""),
				agent(rootFolder+"/s2", "a2", "Make the tests pass", "a1"),
			),
			want: map[string][]string{"al-1": {"a1"}, "": {"a2"}},
		},
		{
			name:  "subagents and their parents are found in folders under subagents",
			beads: []cost.Bead{bead("al-1")},
			files: files(
				agent(main, "workflows/w1/a1", "Build al-1", ""),
				agent(main, "a2", "Make the tests pass", "a1"),
				agent(main, "workflows/w2/a3", "Make the tests pass", "a1"),
				map[string]string{main + "/subagents/workflows/w1/journal.jsonl": labelled("journal")},
			),
			want: map[string][]string{"al-1": {"a1", "a2", "a3"}},
		},
		{
			name:  "a worktree named by an id alone is that bead's",
			beads: []cost.Bead{bead("al-1")},
			files: session(worktree+"al-1", "s1"),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "of several ids a worktree starts with, the longest",
			beads: []cost.Bead{bead("al-1.2"), bead("al-1")},
			files: files(session(worktree+"al-1-2-cost", "s1"), session(worktree+"al-1-cost", "s2")),
			want:  map[string][]string{"al-1.2": {"s1"}, "al-1": {"s2"}},
		},
		{
			name:  "a worktree of no bead's is work of none",
			beads: []cost.Bead{bead("al-1")},
			files: files(session(worktree+"al-10-cost", "s1"), session(worktree+"agent-a7", "s2")),
			want:  map[string][]string{"": {"s1", "s2"}},
		},
		{
			name:  "what belongs to an open bead is on no line",
			beads: []cost.Bead{bead("al-1"), openBead("al-1.2")},
			files: files(
				session(worktree+"al-1-2-cost", "s1"),
				agent(main, "a1", "Build al-1.2", ""),
				agent(main, "a2", "Make the tests pass", "a1"),
			),
			want: map[string][]string{},
		},
		{
			name:  "another project's folders are not this project's",
			beads: []cost.Bead{bead("al-1")},
			files: files(
				session(rootFolder+"-other", "s1"),
				session(rootFolder+"-other--claude-worktrees-al-1-cost", "s2"),
				session("-home-u-elsewhere", "s3"),
			),
			want: map[string][]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.files)

			found, err := cost.Find(dir, root, tt.beads)

			require.NoError(t, err, "expected Find to read the transcripts")
			require.Equal(t, tt.want, attributed(t, found, tt.beads, time.Time{}), "expected each transcript on its line")
		})
	}
}

// dateTranscripts sets when each transcript under dir was last changed.
func dateTranscripts(t *testing.T, dir string, changed map[string]time.Time) {
	t.Helper()
	for path, at := range changed {
		require.NoError(t, os.Chtimes(filepath.Join(dir, path), at, at), "setup: date %s", path)
	}
}

func TestLine_reads_only_the_transcripts_changed_after_the_time_given(t *testing.T) {
	const s = rootFolder + "/s1"
	after := time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)
	beads := []cost.Bead{bead("al-1")}
	dir := write(t, files(
		agent(s, "a1", "Build al-1", ""),
		agent(s, "a2", "Make the tests pass", "a1"),
		session(worktree+"al-1-cost", "s2"),
	))
	changed := map[string]time.Time{
		s + "/subagents/agent-a1.jsonl": after,
		s + "/subagents/agent-a2.jsonl": after.Add(time.Second),
		worktree + "al-1-cost/s2.jsonl": after.Add(-time.Hour),
	}
	dateTranscripts(t, dir, changed)
	found, err := cost.Find(dir, root, beads)
	require.NoError(t, err, "expected Find to read the transcripts")

	got := attributed(t, found, beads, after)

	require.Equal(t, map[string][]string{"al-1": {"a2"}}, got, "expected only the one changed later, still its parent's bead")
}

// halfWritten leaves the file as one caught while it is written.
func halfWritten(t *testing.T, path string) {
	t.Helper()
	testsetup.WriteFile(t, path, `{"agentType":"work`)
}

func unreadable(t *testing.T, path string) {
	t.Helper()
	testsetup.MakeUnreadable(t, path)
}

func TestLine_fails_only_for_the_bead_of_the_folder_with_a_meta_file_it_cannot_take(t *testing.T) {
	beads := []cost.Bead{bead("al-1"), bead("al-2")}
	withoutAl2 := map[string][]string{"al-1": {"a3", "s1"}, "": {"s2"}}
	withoutNone := map[string][]string{"al-1": {"a3", "s1"}, "al-2": {"s3"}}
	tests := []struct {
		name     string
		folder   string
		spoil    func(*testing.T, string)
		affected string
		others   []string
		want     map[string][]string
	}{
		{
			name: "not JSON, in a bead's worktree", folder: worktree + "al-2-cost", spoil: halfWritten,
			affected: "al-2", others: []string{"al-1", ""}, want: withoutAl2,
		},
		{
			name: "unreadable, in a bead's worktree", folder: worktree + "al-2-cost", spoil: unreadable,
			affected: "al-2", others: []string{"al-1", ""}, want: withoutAl2,
		},
		{
			name: "not JSON, in the main checkout", folder: rootFolder, spoil: halfWritten,
			affected: "", others: []string{"al-1", "al-2"}, want: withoutNone,
		},
		{
			name: "unreadable, in a worktree of no bead", folder: worktree + "agent-a7", spoil: unreadable,
			affected: "", others: []string{"al-1", "al-2"}, want: withoutNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			broken := tt.folder + "/s9"
			dir := write(t, files(
				session(worktree+"al-1-cost", "s1"),
				session(rootFolder, "s2"),
				session(worktree+"al-2-cost", "s3"),
				agent(broken, "a1", "Build al-1", ""),
				agent(broken, "a2", "Make the tests pass", "a1"),
				agent(broken, "a3", "Review al-1", "a1"),
			))
			meta := filepath.Join(dir, broken, "subagents", "agent-a1.meta.json")
			tt.spoil(t, meta)

			found, err := cost.Find(dir, root, beads)

			require.NoError(t, err, "expected Find to go on past the meta file")
			_, _, _, err = found.Line(tt.affected, time.Time{})
			require.ErrorContains(t, err, meta, "expected the line of %q to fail, naming the file", tt.affected)
			require.Equal(t, tt.want, labelsOn(t, found, time.Time{}, tt.others...), "expected the other lines as they were")
		})
	}
}

func TestHasFolder_names_the_folder_of_transcripts_that_is_not_there(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		// under is where the projects folder is, under the one written.
		under string
		// missing is what the error names, "" for no error.
		missing string
	}{
		{name: "a project with its main checkout's", files: session(rootFolder, "s1")},
		{name: "a project with a worktree's alone", files: session(worktree+"al-1-cost", "s1")},
		{name: "a project with none, beside one whose name starts alike",
			files: session(rootFolder+"-2", "s1"), missing: rootFolder},
		{name: "no projects folder", under: "projects", missing: "projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.files)

			err := cost.HasFolder(filepath.Join(dir, tt.under), root)

			requireNames(t, err, dir, tt.missing)
		})
	}
}

// requireNames requires no error for no missing path, and else one that names
// it under dir.
func requireNames(t *testing.T, err error, dir, missing string) {
	t.Helper()
	if missing == "" {
		require.NoError(t, err, "expected the folder to be found")
		return
	}
	require.ErrorContains(t, err, filepath.Join(dir, missing), "expected the missing folder named")
}

func TestCheckProjectsDir_names_a_projects_folder_that_cannot_be_listed(t *testing.T) {
	tests := []struct {
		name  string
		under string
		// missing is what the error names, "" for no error.
		missing string
	}{
		{name: "one with no project's folder in it"},
		{name: "none there", under: "projects", missing: "projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			err := cost.CheckProjectsDir(filepath.Join(dir, tt.under))

			requireNames(t, err, dir, tt.missing)
		})
	}
}
