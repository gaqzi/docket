// What a session on no bead did, which tells what it was for. The builders of
// transcripts are in attribute_test.go.

package cost_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"docket/internal/cost"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// calls is a row of an assistant's message that calls the tool with the input.
func calls(tool, input string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":"m-call","model":"opus",`+
		`"content":[{"type":"text","text":"Now."},{"type":"tool_use","name":%q,"input":%s}],"usage":{"output_tokens":1}}}`,
		stamp("10:01"), tool, input)
}

// command is what Claude Code writes of a command the person typed.
func command(name string) string {
	return "<command-message>" + name[1:] + "</command-message>\n<command-name>" + name + "</command-name>"
}

// didOf is what s1 of the main checkout, with these rows, is told to have done.
func didOf(t *testing.T, lines ...string) cost.Did {
	t.Helper()
	all := append(lines, reply("10:02", "m-s1", "opus", 0, 0, 0, 1))
	got := changed(t, write(t, map[string]string{rootFolder + "/s1.jsonl": rows(all...)}), nil)
	require.Len(t, got.Transcripts, 1, "expected s1")
	require.NotNil(t, got.Transcripts[0].Did, "expected what s1 did")
	return *got.Transcripts[0].Did
}

func TestChanged_tells_what_a_session_on_no_bead_did(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  cost.Did
	}{
		{
			name:  "the skills it loaded",
			lines: []string{calls("Skill", `{"skill":"bjornstack:feature-design"}`)},
			want:  cost.Did{Skills: []string{"bjornstack:feature-design"}},
		},
		{
			name:  "the command the person typed",
			lines: []string{said(command("/review-reports"))},
			want:  cost.Did{Skills: []string{"/review-reports"}},
		},
		{
			name: "the command of a row of text blocks",
			lines: []string{`{"type":"user","message":{"content":[{"type":"text","text":` +
				`"<command-name>/review-reports</command-name>"}]}}`},
			want: cost.Did{Skills: []string{"/review-reports"}},
		},
		{
			name: "no command that stands in what a tool gave back, in a row Claude Code wrote or in what the model said",
			lines: []string{
				`{"type":"user","message":{"content":[{"type":"tool_result","content":"<command-name>/review-reports</command-name>"}]}}`,
				`{"type":"user","isMeta":true,"message":{"content":"<command-name>/review-reports</command-name>"}}`,
				`{"type":"assistant","message":{"content":[{"type":"text","text":"<command-name>/review-reports</command-name>"}]}}`,
			},
			want: cost.Did{},
		},
		{
			name: "the files it edited and wrote, not those it read",
			lines: []string{
				calls("Edit", `{"file_path":"/w/a.go"}`),
				calls("Write", `{"file_path":"/w/b.go"}`),
				calls("Read", `{"file_path":"/w/c.go"}`),
			},
			want: cost.Did{Files: []string{"/w/a.go", "/w/b.go"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := didOf(t, tt.lines...)

			require.Equal(t, tt.want, got, "expected what s1 did")
		})
	}
}

func TestChanged_tells_the_roles_of_the_agents_a_session_ran_and_nothing_else_they_did(t *testing.T) {
	dir := write(t, files(
		map[string]string{rootFolder + "/s1.jsonl": labelled("s1")},
		subagent(rootFolder+"/s1", "a1", `{"agentType":"workflow:worker","description":"Look"}`,
			calls("Skill", `{"skill":"feature-design"}`), calls("Bash", `{"command":"git commit -m x"}`), calls("Edit", `{"file_path":"/w/a.go"}`)),
		subagent(rootFolder+"/s1", "a2", `{"agentType":"implementer","description":"Build"}`, reply("10:00", "m-a2", "opus", 0, 0, 0, 1)),
	))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]*cost.Did{
		"s1": {Roles: []string{"workflow:worker", "implementer"}}, "a1": nil, "a2": nil,
	}, didsOf(got), "expected the roles on the session alone")
}

func TestChanged_tells_all_that_a_session_that_grew_did(t *testing.T) {
	path := rootFolder + "/s1.jsonl"
	dir := write(t, map[string]string{path: rows(calls("Skill", `{"skill":"feature-design"}`))})
	kept := keptOf(changed(t, dir, nil))
	appendRows(t, dir, path, rows(reply("10:02", "m2", "opus", 0, 0, 0, 1)))
	testsetup.WriteFiles(t, dir, subagent(rootFolder+"/s1", "a1", `{"agentType":"implementer","description":"Build"}`,
		reply("10:00", "m-a1", "opus", 0, 0, 0, 1)))

	got := changed(t, dir, kept)

	require.Equal(t, &cost.Did{Skills: []string{"feature-design"}, Roles: []string{"implementer"}}, didsOf(got)["s1"],
		"expected what it did before it grew, and since")
}

// didsOf is what each transcript found is told to have done, by id.
func didsOf(found cost.Changes) map[string]*cost.Did {
	of := map[string]*cost.Did{}
	for _, t := range found.Transcripts {
		of[t.ID] = t.Did
	}
	return of
}

func TestChanged_tells_nothing_a_session_on_a_bead_did(t *testing.T) {
	dir := write(t, session(worktree+"al-1-cost", "s1"))

	got := changed(t, dir, nil)

	require.Equal(t, map[string]*cost.Did{"s1": nil}, didsOf(got), "expected nothing of what s1 did")
}

func TestChanged_tells_whether_a_session_committed(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    bool
	}{
		{name: "a commit", command: `git commit -m "Fix it"`, want: true},
		{name: "in a work tree", command: `git --work-tree /w/shop commit`, want: true},
		{name: "in a folder", command: `git -C /w/shop commit`, want: true},
		{name: "after other options", command: `git -c user.name="A B" --no-pager --git-dir /w/.git commit -a`, want: true},
		{name: "after other commands", command: "git add . && git commit -m x", want: true},
		{name: "on a later line", command: "cd /w\ngit commit", want: true},
		{name: "with no space before what follows", command: `(git commit);ls`, want: true},
		{name: "run by another command", command: `nix develop --command git commit`, want: true},
		{name: "after a comment with a quote", command: "# don't amend\ngit commit", want: true},
		{name: "after a heredoc with a quote", command: "cat > /tmp/m <<'EOF'\nDon't\nEOF\ngit commit -F /tmp/m", want: true},
		{name: "after a here-string", command: "grep -q x <<<\"$out\"\ngit commit", want: true},
		{name: "on a line that goes on", command: "git add -A && \\\ngit commit -m x", want: true},
		{name: "after a line that goes on before the subcommand", command: "git -C /w \\\n  commit -m x", want: true},
		{name: "on a line that goes on inside quotes", command: "x=\"$(git \\\ncommit)\"", want: true},
		{name: "with its output sent away", command: `git commit>/dev/null`, want: true},
		{name: "git named by its path", command: `/usr/bin/git commit`, want: true},
		{name: "in a substitution in quotes", command: `x="$(git commit -m y)"`, want: true},
		{name: "in a folder a substitution gives", command: `git -C "$(pwd)" commit`, want: true},
		{name: "after a substitution whose heredoc has quotes",
			command: "bd comment \"$(cat <<'EOF'\nsay \"hi\" it's 5\" wide\nEOF\n)\" && git commit -m x", want: true},
		{name: "after a shift in a sum", command: "x=$((1<<4))\ngit commit", want: true},
		{name: "after a variable is set", command: `GIT_EDITOR=true git commit`, want: true},
		{name: "as what a condition runs", command: "if true; then git commit; fi", want: true},
		{name: "as what a loop runs", command: "for f in a b; do git commit $f; done", want: true},
		{name: "as what a condition runs else", command: "if ls; then ls; else git commit; fi", want: true},
		{name: "as what a loop waits for", command: "while git commit; do ls; done", want: true},
		{name: "words nix is handed with no command to run", command: `nix log git commit`},
		{name: "as a condition", command: "if ! git commit; then ls; fi", want: true},
		{name: "in a group", command: "{ git commit; }", want: true},
		{name: "run with a time limit", command: `timeout 60 git commit`, want: true},
		{name: "run with options and variables", command: `time env -i A=1 git commit`, want: true},
		{name: "as another condition", command: `if ls; then ls; elif git commit; then ls; fi`, want: true},
		{name: "as what a loop waits to succeed", command: `until git commit; do ls; done`, want: true},
		{name: "run as a command", command: `command git commit`, want: true},
		{name: "run in place of the shell", command: `exec git commit`, want: true},
		{name: "run to outlast the shell", command: `nohup git commit`, want: true},
		{name: "run as root", command: `sudo git commit`, want: true},
		{name: "run as another user", command: `sudo -u bob git commit`, want: true},
		{name: "run with a variable unset", command: `env -u GIT_DIR git commit -m x`, want: true},
		{name: "run in another folder", command: `env -C /w git commit`, want: true},
		{name: "run with a signal for its time limit", command: `timeout -s KILL 60 git commit`, want: true},
		{name: "run with a second time limit", command: `timeout -k 5s 60 git commit`, want: true},
		{name: "with its errors sent away first", command: `2>/dev/null git commit`, want: true},
		{name: "with its output added to a file first", command: `>> log git commit`, want: true},
		{name: "with its input taken first", command: `</dev/null git commit`, want: true},
		{name: "in a substitution that is read", command: `diff <(git commit) log`, want: true},
		{name: "run with what another program reads", command: `xargs git commit`},
		{name: "a file output is sent to", command: `ls > git commit`},
		{name: "words another program is handed", command: `echo git commit`},
		{name: "words searched for", command: `rg -n git commit`},
		{name: "words of a title", command: `bd create --title git commit`},
		{name: "words a command in a shell of the project is handed", command: `nix develop --command rg git commit`},
		{name: "another subcommand", command: `git log --grep commit`},
		{name: "a subcommand that starts alike", command: `git commit-tree HEAD`},
		{name: "a folder named commit", command: `git -C commit status`},
		{name: "quoted words", command: `echo "then run git commit"`},
		{name: "words after an escaped quote", command: `echo "say \"git commit\" then"`},
		{name: "in a comment", command: `ls # git commit`},
		{name: "in a heredoc", command: "cat > notes <<-END\n\tgit commit\n\tEND\nls"},
		{name: "no git at all", command: `commit`},
		{name: "a hundred substitutions deep",
			command: strings.Repeat("$(", 100) + "git commit" + strings.Repeat(")", 100), want: true},
		{name: "a substitution deeper, as no commit",
			command: "git commit " + strings.Repeat("$(", 101) + strings.Repeat(")", 101)},
		{name: "substitutions without end, as no commit", command: strings.Repeat(`"$(`, 2_000_000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := didOf(t, calls("Bash", fmt.Sprintf(`{"command":%q}`, tt.command)))

			require.Equal(t, cost.Did{Committed: tt.want}, got, "expected whether %.80q commits", tt.command)
		})
	}
}

func TestChanged_counts_an_agent_started_by_an_agent_of_the_session_as_one_it_ran(t *testing.T) {
	dir := write(t, files(
		map[string]string{rootFolder + "/s1.jsonl": labelled("s1")},
		subagent(rootFolder+"/s1", "a1", `{"agentType":"worker","description":"Look"}`, reply("10:00", "m-a1", "opus", 0, 0, 0, 1)),
		subagent(rootFolder+"/s1", "a2", `{"agentType":"implementer","description":"Build","parentAgentId":"a1"}`,
			reply("10:00", "m-a2", "opus", 0, 0, 0, 1)),
	))

	got := changed(t, dir, nil)

	require.Equal(t, []string{"worker", "implementer"}, didsOf(got)["s1"].Roles, "expected the role of the agent of the agent")
}

func TestChanged_tells_nothing_a_session_did_while_one_of_its_agents_cannot_be_read(t *testing.T) {
	agents := rootFolder + "/s1/subagents"
	tests := []struct {
		name       string
		unreadable string
	}{
		{name: "an agent's meta file", unreadable: agents + "/agent-a1.meta.json"},
		{name: "the agents' folder", unreadable: agents},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, files(session(rootFolder, "s1"),
				subagent(rootFolder+"/s1", "a1", `{"agentType":"implementer","description":"Build"}`, reply("10:00", "m-a1", "opus", 0, 0, 0, 1))))
			path := filepath.Join(dir, tt.unreadable)
			readableMode := modeOf(t, path)
			testsetup.MakeUnreadable(t, path)

			first := changed(t, dir, nil)
			again := changed(t, dir, keptOf(first))

			require.Contains(t, didsOf(first), "s1", "expected s1 logged")
			require.Nil(t, didsOf(first)["s1"], "expected nothing of what it did")
			require.Empty(t, again.Transcripts, "expected nothing new while it cannot be read")
			require.Len(t, again.Unread, 1, "expected what cannot be read named again")
			require.NoError(t, os.Chmod(path, readableMode), "setup: make it readable")
			require.Equal(t, &cost.Did{Roles: []string{"implementer"}}, didsOf(changed(t, dir, keptOf(first)))["s1"],
				"expected what it did once all can be read")
		})
	}
}

// modeOf is the mode of the file or folder at path.
func modeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err, "setup: stat %s", path)
	return info.Mode().Perm()
}

func TestChanged_logs_a_session_kept_without_a_purpose_once_it_is_on_a_bead(t *testing.T) {
	dir := write(t, map[string]string{rootFolder + "/s1.jsonl": rows(said("Beads: al-1"), reply("10:00", "m1", "opus", 0, 0, 0, 1))})
	kept := map[cost.Ref]cost.Kept{{Session: "s1", ID: "s1"}: {Size: sizeOf(t, dir, rootFolder+"/s1.jsonl")}}

	got := changed(t, dir, kept)

	require.Equal(t, map[string]string{"s1": "al-1"}, beadsOf(got), "expected s1 on the bead it now names")
}

func TestChanged_names_once_the_meta_file_that_holds_back_a_sessions_purpose(t *testing.T) {
	s1 := rootFolder + "/s1.jsonl"
	a1 := rootFolder + "/s1/subagents/agent-a1"
	tests := []struct {
		name string
		// grown are the transcripts that grew since they were kept.
		grown []string
	}{
		{name: "of an agent that is not due", grown: []string{s1}},
		{name: "of an agent that is due too", grown: []string{s1, a1 + ".jsonl"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := write(t, files(session(rootFolder, "s1"), agent(rootFolder+"/s1", "a1", "Find the caller", "")))
			kept := keptOf(changed(t, dir, nil))
			testsetup.MakeUnreadable(t, filepath.Join(dir, a1+".meta.json"))
			grow(t, dir, tt.grown...)

			got := changed(t, dir, kept)

			require.Equal(t, []string{a1 + ".meta.json"}, unreadNames(dir, got, a1+".meta.json"), "expected a1's meta file named once")
			require.Equal(t, map[string]*cost.Did{"s1": nil}, didsOf(got), "expected s1 alone, without what it did")
		})
	}
}

// grow adds a turn to each of the transcripts under dir.
func grow(t *testing.T, dir string, paths ...string) {
	t.Helper()
	for _, path := range paths {
		appendRows(t, dir, path, rows(reply("10:01", "m2", "opus", 0, 0, 0, 1)))
	}
}
