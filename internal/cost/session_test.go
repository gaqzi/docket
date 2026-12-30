// Which bead a session outside a bead's worktree is on, from what its rows say.

package cost_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"docket/internal/cost"

	"github.com/stretchr/testify/require"
)

// standing is the message docket puts first in many sessions.
const standing = "From now on, put every ask for me on the docket."

// said is a row of a message of the person, typed or sent by docket.
func said(content string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":%q}}`, stamp("10:00"), content)
}

// mainSession is a session of the main checkout, labelled s1, that has the
// standing message and these rows.
func mainSession(lines ...string) map[string]string {
	all := append([]string{said(standing)}, lines...)
	all = append(all, reply("10:00", "m-s1", "s1", 1, 0, 0, 1))
	return map[string]string{rootFolder + "/s1.jsonl": rows(all...)}
}

// in is n rows of a session that was in the folder, given from the project's
// root: "" for the root itself.
func in(n int, folder string) string {
	row := fmt.Sprintf(`{"type":"system","cwd":%q}`, root+folder)
	return strings.TrimSuffix(strings.Repeat(row+"\n", n), "\n")
}

func TestFind_places_a_session_outside_a_beads_worktree_by_its_rows(t *testing.T) {
	beads := []cost.Bead{bead("al-1"), bead("al-2"), openBead("al-3")}
	tests := []struct {
		name  string
		files map[string]string
		want  map[string][]string
	}{
		{
			name:  "on the bead its prompt ends with",
			files: mainSession(said("go\n\nBeads: al-1")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name: "an agent that names no bead is its session's",
			files: files(
				mainSession(said("go\n\nBeads: al-1")),
				agent(rootFolder+"/s1", "a1", "Find the caller", ""),
				agent(rootFolder+"/s1", "a2", "Review al-2", ""),
			),
			want: map[string][]string{"al-1": {"a1", "s1"}, "al-2": {"a2"}},
		},
		{
			name:  "a prompt of that line alone",
			files: mainSession(said("Beads: al-2")),
			want:  map[string][]string{"al-2": {"s1"}},
		},
		{
			name:  "on none of two beads named",
			files: mainSession(said("go\n\nBeads: al-1, al-2")),
			want:  map[string][]string{"": {"s1"}},
		},
		{
			name:  "on none for a bead the project does not have",
			files: mainSession(said("go\n\nBeads: zz-9")),
			want:  map[string][]string{"": {"s1"}},
		},
		{
			name:  "on the one bead the project has of those named",
			files: mainSession(said("go\n\nBeads: al-1, zz-9")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "not on a bead named above the last line",
			files: mainSession(said("Beads: al-1\n\nWhat does this line do?")),
			want:  map[string][]string{"": {"s1"}},
		},
		{
			name: "on the bead a later text block of its prompt names",
			files: mainSession(`{"type":"user","message":{"content":[{"type":"text","text":"go"},` +
				`{"type":"text","text":"Beads: al-1"}]}}`),
			want: map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "on the bead of a prompt that ends in a newline",
			files: mainSession(said("go\n\nBeads: al-1\n")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "a later prompt changes nothing",
			files: mainSession(said("go\n\nBeads: al-1"), said("Beads: al-2")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "not even after a first one that names two",
			files: mainSession(said("Beads: al-1, al-2"), said("Beads: al-2")),
			want:  map[string][]string{"": {"s1"}},
		},
		{
			name:  "a session on an open bead is on no line",
			files: mainSession(said("Beads: al-3")),
			want:  map[string][]string{},
		},
		{
			name: "on the bead of a prompt typed with an image",
			files: mainSession(`{"type":"user","message":{"role":"user","content":[` +
				`{"type":"text","text":"go\n\nBeads: al-1"},{"type":"image","source":{}}]},"origin":{"kind":"human"}}`),
			want: map[string][]string{"al-1": {"s1"}},
		},
		{
			name: "not on a bead another session or the harness names",
			files: mainSession(
				`{"type":"user","isMeta":true,"message":{"content":"Beads: al-1"}}`,
				`{"type":"user","isCompactSummary":true,"message":{"content":"Beads: al-1"}}`,
				`{"type":"user","message":{"content":"Beads: al-1"},"origin":{"kind":"task-notification"}}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":"Beads: al-1"}]}}`,
				said("go\n\nBeads: al-2"),
			),
			want: map[string][]string{"al-2": {"s1"}},
		},
		{
			name: "on the bead of a prompt docket sent for the person",
			files: mainSession(`{"type":"user","message":{"content":"go\n\nBeads: al-1"},` +
				`"origin":{"kind":"plugin","name":"docket","asUser":true}}`),
			want: map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "on the bead of a command's arguments",
			files: mainSession(said("<command-name>/build</command-name>\n<command-args>go\n\nBeads: al-1</command-args>")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "on the bead whose worktree half its rows were in",
			files: mainSession(said("Fix the parser"), in(5, ""), in(3, "/.claude/worktrees/al-1-parser"), in(2, "/.claude/worktrees/al-1/web")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "not on a bead it only looked in on",
			files: mainSession(in(6, ""), in(4, "/.claude/worktrees/al-1-parser")),
			want:  map[string][]string{"": {"s1"}},
		},
		{
			name:  "the bead its prompt names goes before the worktree",
			files: mainSession(said("Beads: al-2"), in(10, "/.claude/worktrees/al-1-parser")),
			want:  map[string][]string{"al-2": {"s1"}},
		},
		{
			name:  "the worktree decides when the prompt names two",
			files: mainSession(said("Beads: al-1, al-2"), in(5, ""), in(5, "/.claude/worktrees/al-1-parser")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "on none with half in each of two beads' worktrees",
			files: mainSession(in(5, "/.claude/worktrees/al-1"), in(5, "/.claude/worktrees/al-2")),
			want:  map[string][]string{"": {"s1"}},
		},
		{
			name: "rows without a cwd are not counted",
			files: mainSession(said("Fix the parser"), said("And the tests"), in(1, ""),
				in(1, "/.claude/worktrees/al-1")),
			want: map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "rows in a worktree of no bead do not stand in a bead's way",
			files: mainSession(in(5, "/.claude/worktrees/spike"), in(5, "/.claude/worktrees/al-1")),
			want:  map[string][]string{"al-1": {"s1"}},
		},
		{
			name: "a session in a worktree of no bead is placed by its rows too",
			files: map[string]string{worktree + "spike/s1.jsonl": rows(said("Beads: al-1"),
				reply("10:00", "m-s1", "s1", 1, 0, 0, 1))},
			want: map[string][]string{"al-1": {"s1"}},
		},
		{
			name:  "a session in a bead's worktree is that bead's whatever it says",
			files: map[string]string{worktree + "al-2-cost/s1.jsonl": rows(said("Beads: al-1"), reply("10:00", "m-s1", "s1", 1, 0, 0, 1))},
			want:  map[string][]string{"al-2": {"s1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, tt.files)

			found, err := cost.Find(dir, root, beads)

			require.NoError(t, err, "expected Find to read the transcripts")
			require.Equal(t, tt.want, attributed(t, found, beads, time.Time{}), "expected each transcript on its line")
		})
	}
}

func TestFind_fails_on_a_session_it_cannot_read(t *testing.T) {
	tests := []struct {
		name   string
		folder string
		spoil  func(*testing.T, string)
	}{
		{name: "unreadable, in the main checkout", folder: rootFolder, spoil: unreadable},
		{name: "a named pipe, in a worktree of no bead", folder: worktree + "spike", spoil: makePipe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, session(tt.folder, "s1"))
			path := filepath.Join(dir, tt.folder, "s1.jsonl")
			tt.spoil(t, path)

			var err error
			endsDespite(t, path, func() { _, err = cost.Find(dir, root, []cost.Bead{bead("al-1")}) })

			require.ErrorContains(t, err, path, "expected Find to fail, naming the file")
		})
	}
}

func TestFind_gives_agents_that_stayed_behind_the_bead_of_their_session(t *testing.T) {
	beads := []cost.Bead{bead("al-1")}
	dir := write(t, files(
		session(worktree+"al-1-cost", "s1"),
		agent(rootFolder+"/s1", "a1", "Find the caller", ""),
	))

	found, err := cost.Find(dir, root, beads)

	require.NoError(t, err, "expected Find to read the transcripts")
	require.Equal(t, map[string][]string{"al-1": {"a1", "s1"}}, attributed(t, found, beads, time.Time{}), "expected the agent with its session")
}
