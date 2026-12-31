// Black-box tests of script/cost: the real script, run in a scratch project
// with generated transcripts in a folder named by CLAUDE_CONFIG_DIR and a
// stand-in bd on PATH. The scenarios of dk-m7i2.1 are here, with the exit
// statuses, the main checkout's worktrees and a session started on a bead. Which
// bead a transcript belongs to, the working time and the tokens are unit tests
// in internal/cost, so this file stays small.

package script_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stretchr/testify/require"
)

// costProject is a scratch project, its Claude Code config folder, the folder of
// the stand-in bd and the state folder, where docket keeps its log.
type costProject struct {
	root, config, bin, state string
}

func newCostProject(t *testing.T) costProject {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err, "setup: resolve the temporary directory")
	p := costProject{root: filepath.Join(dir, "shop"), config: filepath.Join(dir, "claude"), bin: filepath.Join(dir, "bin"), state: filepath.Join(dir, "state")}
	require.NoError(t, os.MkdirAll(p.root, 0o755), "setup: create the project")
	require.NoError(t, os.MkdirAll(p.state, 0o755), "setup: create the state folder")
	git(t, "-C", p.root, "init", "-q")
	git(t, "-C", p.root, "-c", "user.name=Cost", "-c", "user.email=cost@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "--allow-empty", "-m", "start")
	writeFile(t, filepath.Join(p.bin, "bd"), "#!/bin/sh\n"+
		`echo "$(pwd -P) $*" >>"${0%/*}/calls"`+"\n"+
		`[ "$*" = "list --all --limit 0 --json" ] || exit 3`+"\n"+
		`exec cat "${0%/*}/records"`+"\n", "setup: write the stand-in bd")
	return p
}

// giveBeads makes these the records bd lists.
func (p costProject) giveBeads(t *testing.T, beads ...map[string]string) {
	t.Helper()
	records, err := json.Marshal(beads)
	require.NoError(t, err, "setup: encode the beads")
	require.NoError(t, os.WriteFile(filepath.Join(p.bin, "records"), records, 0o644), "setup: write the beads")
}

// closedBead is a bead as bd lists a closed one; times are of March 2026, as
// 02T12:00.
func closedBead(id, created, started, closed string) map[string]string {
	return map[string]string{
		"id": id, "title": "Bead " + id, "issue_type": "feature", "status": "closed",
		"created_at": "2026-03-" + created + ":00Z",
		"started_at": "2026-03-" + started + ":00Z",
		"closed_at":  "2026-03-" + closed + ":00Z",
	}
}

func openBeadRecord(id string) map[string]string {
	return map[string]string{"id": id, "title": "Bead " + id, "issue_type": "task", "status": "open", "created_at": "2026-03-01T09:00:00Z"}
}

// encoded is a path as Claude Code names its folder of transcripts.
func encoded(path string) string {
	return strings.Map(func(r rune) rune {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '-'
	}, path)
}

func (p costProject) mainFolder() string { return encoded(p.root) }

func (p costProject) worktreeFolder(name string) string {
	return encoded(p.root) + "--claude-worktrees-" + encoded(name)
}

// transcript writes the rows to the path under the projects folder, last
// changed at the time of its last row, which is given as 02T10:04.
func (p costProject) transcript(t *testing.T, path, lastRow string, rows ...string) {
	t.Helper()
	full := filepath.Join(p.config, "projects", path)
	writeFile(t, full, strings.Join(rows, "\n")+"\n")
	at, err := time.Parse(time.RFC3339, "2026-03-"+lastRow+":00Z")
	require.NoError(t, err, "setup: read the time %s", lastRow)
	require.NoError(t, os.Chtimes(full, at, at), "setup: date %s", path)
}

// worktreeSessions writes a session of one message in a worktree of each bead.
func (p costProject) worktreeSessions(t *testing.T, at string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		p.transcript(t, p.worktreeFolder(id+"-cost")+"/s.jsonl", at, costReply(at, "m1", 1))
	}
}

// costRow is a user's row at a time of March 2026, given as 02T10:04.
func costRow(at string) string {
	return `{"type":"user","timestamp":"2026-03-` + at + `:00.000Z"}`
}

// costPrompt is the row of a message of the person.
func costPrompt(at, text string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":"2026-03-%s:00.000Z","message":{"content":%q}}`, at, text)
}

// costReply is a row of an assistant's message of so many output tokens.
func costReply(at, id string, output int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2026-03-%s:00.000Z","message":{"id":%q,"model":"opus","usage":`+
		`{"input_tokens":1,"cache_creation_input_tokens":2,"cache_read_input_tokens":3,"output_tokens":%d}}}`, at, id, output)
}

type costRun struct {
	code           int
	stdout, stderr string
}

// run runs script/cost in dir.
func (p costProject) run(t *testing.T, dir string, args ...string) costRun {
	t.Helper()
	script, err := filepath.Abs("../../script/cost")
	require.NoError(t, err, "setup: find script/cost")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, script, args...)
	cmd.Dir = dir
	cmd.Env = append(prependPath(cleanEnv(), p.bin), "CLAUDE_CONFIG_DIR="+p.config, "XDG_STATE_HOME="+p.state)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()

	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else {
		require.NoError(t, err, "expected script/cost %v to run", args)
	}
	return costRun{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

type costTokens struct {
	OutputTokens      int `json:"outputTokens"`
	FreshInputTokens  int `json:"freshInputTokens"`
	CachedInputTokens int `json:"cachedInputTokens"`
}

type costRole struct {
	Role           string                `json:"role"`
	Runs           int                   `json:"runs"`
	WorkingMinutes int                   `json:"workingMinutes"`
	Purposes       []string              `json:"purposes"`
	Models         map[string]costTokens `json:"models"`
}

type costLine struct {
	Bead            string                `json:"bead"`
	Title           *string               `json:"title"`
	Type            *string               `json:"type"`
	ClosedAt        *string               `json:"closedAt"`
	DeliveryMinutes *int                  `json:"deliveryMinutes"`
	WorkingMinutes  int                   `json:"workingMinutes"`
	Models          map[string]costTokens `json:"models"`
	Roles           []costRole            `json:"roles"`
}

// costLines reads what a run printed, one JSON value per line.
func costLines(t *testing.T, stdout string) []costLine {
	t.Helper()
	var found []costLine
	for text := range strings.Lines(stdout) {
		var line costLine
		require.NoError(t, json.Unmarshal([]byte(text), &line), "expected a JSON line, got %q", text)
		found = append(found, line)
	}
	return found
}

func beadsOf(lines []costLine) []string {
	var ids []string
	for _, line := range lines {
		ids = append(ids, line.Bead)
	}
	return ids
}

// outputOf is the output tokens of each line, by its bead.
func outputOf(lines []costLine) map[string]int {
	output := map[string]int{}
	for _, line := range lines {
		output[line.Bead] = line.Models["opus"].OutputTokens
	}
	return output
}

// contentsOf is every folder and file under dir, a file with its contents.
func contentsOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	files := os.DirFS(dir)
	err := fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			found[path+"/"] = ""
			return err
		}
		content, err := fs.ReadFile(files, path)
		found[path] = string(content)
		return err
	})
	require.NoError(t, err, "expected to read what is under %s", dir)
	return found
}

func TestCost_prints_what_a_closed_bead_took(t *testing.T) {
	t.Parallel()
	p := newCostProject(t)
	p.giveBeads(t, closedBead("al-1", "01T09:00", "02T10:00", "02T12:00"))
	session := p.worktreeFolder("al-1-cost") + "/s1"
	repeated := costReply("02T10:04", "m1", 500)
	p.transcript(t, session+".jsonl", "02T11:03",
		costRow("02T10:00"), repeated, repeated, repeated, costRow("02T11:00"), "not JSON", costRow("02T11:03"))
	agent := session + "/subagents/agent-a1"
	p.transcript(t, agent+".jsonl", "02T10:05", costRow("02T10:01"), costReply("02T10:05", "m2", 7))
	writeFile(t, filepath.Join(p.config, "projects", agent+".meta.json"),
		`{"agentType":"bjornstack:test-writer","description":"Write tests for al-1"}`)
	config, state := contentsOf(t, p.config), contentsOf(t, p.state)

	got := p.run(t, p.root)

	require.Equal(t, 0, got.code, "expected exit status 0, stderr %q", got.stderr)
	require.Contains(t, got.stderr, filepath.Join(p.config, "projects", session+".jsonl"), "expected the file with a row that is not JSON on stderr")
	mainTokens := map[string]costTokens{"opus": {OutputTokens: 500, FreshInputTokens: 3, CachedInputTokens: 3}}
	require.Equal(t, []costLine{{
		Bead:            "al-1",
		Title:           new("Bead al-1"),
		Type:            new("feature"),
		ClosedAt:        new("2026-03-02T12:00:00Z"),
		DeliveryMinutes: new(120),
		WorkingMinutes:  8,
		Models:          map[string]costTokens{"opus": {OutputTokens: 507, FreshInputTokens: 6, CachedInputTokens: 6}},
		Roles: []costRole{
			{Role: "main", Runs: 1, WorkingMinutes: 7, Purposes: []string{}, Models: mainTokens},
			{
				Role: "bjornstack:test-writer", Runs: 1, WorkingMinutes: 4, Purposes: []string{"Write tests for al-1"},
				Models: map[string]costTokens{"opus": {OutputTokens: 7, FreshInputTokens: 3, CachedInputTokens: 3}},
			},
		},
	}}, costLines(t, got.stdout), "expected the line of al-1")
	require.Equal(t, p.root+" list --all --limit 0 --json\n", realFile(t, filepath.Join(p.bin, "calls")), "expected bd to be asked for the beads and nothing else")
	require.Equal(t, config, contentsOf(t, p.config), "expected Claude Code's folder to be left as it was")
	require.Equal(t, state, contentsOf(t, p.state), "expected nothing to be written where docket keeps its log")
}

func TestCost_gives_a_subagent_of_the_main_checkout_to_its_bead_and_prints_the_rest_last(t *testing.T) {
	t.Parallel()
	p := newCostProject(t)
	p.giveBeads(t,
		closedBead("al-1", "01T09:00", "02T10:00", "02T12:00"),
		closedBead("al-2", "01T09:00", "01T10:00", "01T12:00"),
		closedBead("al-3", "01T09:00", "01T10:00", "01T12:00"),
	)
	p.transcript(t, p.worktreeFolder("al-2-cost")+"/s2.jsonl", "01T11:00", costReply("01T11:00", "m4", 4))
	session := p.mainFolder() + "/s1"
	p.transcript(t, session+".jsonl", "02T10:00", costReply("02T10:00", "m1", 1))
	p.transcript(t, session+"/subagents/agent-a1.jsonl", "02T10:00", costReply("02T10:00", "m2", 20))
	writeFile(t, filepath.Join(p.config, "projects", session+"/subagents/agent-a1.meta.json"),
		`{"agentType":"bjornstack:implementer","description":"Build al-1"}`)
	p.transcript(t, session+"/subagents/agent-a2.jsonl", "02T10:00", costReply("02T10:00", "m3", 300))
	writeFile(t, filepath.Join(p.config, "projects", session+"/subagents/agent-a2.meta.json"),
		`{"agentType":"bjornstack:green","description":"Make the tests pass","parentAgentId":"a1"}`)

	got := p.run(t, p.root)

	require.Equal(t, costRun{stdout: got.stdout}, got, "expected script/cost to succeed")
	lines := costLines(t, got.stdout)
	require.Equal(t, []string{"al-2", "al-1", ""}, beadsOf(lines), "expected the lines by closedAt, the work of no bead last")
	require.Equal(t, map[string]int{"al-2": 4, "al-1": 320, "": 1}, outputOf(lines), "expected each agent's tokens on its line")
	require.Contains(t, got.stdout, `{"bead":"","title":null,"type":null,"closedAt":null,"deliveryMinutes":null,`, "expected nulls on the line of no bead")
}

func TestCost_since_prints_only_the_beads_closed_from_then(t *testing.T) {
	t.Parallel()
	p := newCostProject(t)
	p.giveBeads(t,
		closedBead("al-1", "01T09:00", "01T10:00", "03T23:59"),
		closedBead("al-2", "01T09:00", "03T10:00", "05T12:00"),
		closedBead("al-3", "02T09:00", "02T10:00", "04T00:00"),
	)
	p.worktreeSessions(t, "03T10:05", "al-1", "al-2", "al-3")
	p.transcript(t, p.mainFolder()+"/s.jsonl", "05T10:00", costReply("05T10:00", "m2", 1))

	got := p.run(t, p.root, "--since", "2026-03-04")

	require.Equal(t, costRun{stdout: got.stdout}, got, "expected script/cost to succeed")
	require.Equal(t, []string{"al-3", "al-2"}, beadsOf(costLines(t, got.stdout)), "expected the beads closed since, without the work of no bead")
}

func TestCost_names_the_ids_it_has_no_closed_bead_for_and_prints_the_others(t *testing.T) {
	t.Parallel()
	p := newCostProject(t)
	p.giveBeads(t,
		closedBead("al-1", "01T09:00", "02T10:00", "02T12:00"),
		closedBead("al-2", "01T09:00", "02T10:00", "02T13:00"),
		openBeadRecord("al-3"),
	)
	p.worktreeSessions(t, "02T10:00", "al-1", "al-2", "al-3")

	got := p.run(t, p.root, "al-1", "al-3", "al-9")

	require.Equal(t, 1, got.code, "expected exit status 1, stderr %q", got.stderr)
	require.Contains(t, got.stderr, "al-3", "expected the unclosed bead to be named")
	require.Contains(t, got.stderr, "al-9", "expected the unknown bead to be named")
	require.Equal(t, []string{"al-1"}, beadsOf(costLines(t, got.stdout)), "expected the line of the closed bead asked for alone")
}

func TestCost_refuses_arguments_it_does_not_know_with_the_usage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
	}{
		{name: "an unknown flag", args: []string{"--sinse", "14d"}},
		{name: "a since that is no day", args: []string{"--since", "yesterday"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := newCostProject(t)
			p.giveBeads(t)

			got := p.run(t, p.root, tt.args...)

			require.Equal(t, costRun{code: 2, stderr: got.stderr}, got, "expected exit status 2 and nothing on stdout")
			require.Regexp(t, `(?i)usage`, got.stderr, "expected the usage on stderr")
		})
	}
}

func TestCost_run_from_a_worktree_is_about_the_main_checkouts_project(t *testing.T) {
	t.Parallel()
	p := newCostProject(t)
	p.giveBeads(t, closedBead("al-1", "01T09:00", "02T10:00", "02T12:00"))
	linked := filepath.Join(p.root, ".claude", "worktrees", "x")
	git(t, "-C", p.root, "worktree", "add", "-q", linked)
	p.transcript(t, p.worktreeFolder("al-1-cost")+"/s1.jsonl", "02T10:00", costReply("02T10:00", "m1", 5))
	p.transcript(t, p.mainFolder()+"/s2.jsonl", "02T10:00", costReply("02T10:00", "m2", 6))

	got := p.run(t, linked)

	require.Equal(t, costRun{stdout: got.stdout}, got, "expected script/cost to succeed")
	require.Equal(t, map[string]int{"al-1": 5, "": 6}, outputOf(costLines(t, got.stdout)), "expected the main checkout's transcripts")
	require.Equal(t, p.root+" list --all --limit 0 --json\n", realFile(t, filepath.Join(p.bin, "calls")), "expected bd to run in the main checkout")
}

func TestCost_leaves_out_only_the_line_of_the_bead_with_a_broken_meta_file(t *testing.T) {
	t.Parallel()
	p := newCostProject(t)
	p.giveBeads(t,
		closedBead("al-1", "01T09:00", "02T10:00", "02T12:00"),
		closedBead("al-2", "01T09:00", "02T10:00", "02T13:00"),
	)
	p.worktreeSessions(t, "02T10:00", "al-1", "al-2")
	agent := p.worktreeFolder("al-1-cost") + "/s/subagents/agent-a1"
	p.transcript(t, agent+".jsonl", "02T10:00", costReply("02T10:00", "m2", 1))
	meta := filepath.Join(p.config, "projects", agent+".meta.json")
	writeFile(t, meta, `{"agentType":"bjornstack:gre`)

	got := p.run(t, p.root)

	require.Equal(t, 1, got.code, "expected exit status 1, stderr %q", got.stderr)
	require.Contains(t, got.stderr, meta, "expected the meta file to be named")
	require.Equal(t, []string{"al-2"}, beadsOf(costLines(t, got.stdout)), "expected the line of al-2 alone")
}

func TestCost_counts_a_session_started_on_a_bead_for_that_bead(t *testing.T) {
	p := newCostProject(t)
	p.giveBeads(t, closedBead("al-1", "01T09:00", "02T09:00", "02T12:00"))
	p.transcript(t, p.mainFolder()+"/s1.jsonl", "02T10:04",
		costPrompt("02T10:00", "From now on, put every ask for me on the docket."),
		costPrompt("02T10:00", "go\n\nBeads: al-1"),
		costReply("02T10:04", "m1", 500))

	got := p.run(t, p.root)

	require.Equal(t, 0, got.code, "expected script/cost to succeed, stderr: %s", got.stderr)
	lines := costLines(t, got.stdout)
	require.Equal(t, map[string]int{"al-1": 500}, outputOf(lines), "expected the session on al-1 alone")
	require.Equal(t, []costRole{{
		Role: "main", Runs: 1, WorkingMinutes: 4, Purposes: []string{},
		Models: map[string]costTokens{"opus": {OutputTokens: 500, FreshInputTokens: 3, CachedInputTokens: 3}},
	}}, lines[0].Roles, "expected the session as the main role of al-1")
}
