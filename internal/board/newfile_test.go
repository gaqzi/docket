package board_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// loggedActions returns, by package and name, each constant named Action* with a string
// literal in the non-test files of this package and of internal/log.
func loggedActions(t *testing.T) map[string]string {
	t.Helper()
	actions := map[string]string{}
	for pkg, pattern := range map[string]string{"board": "*.go", "log": "../log/*.go"} {
		files, err := filepath.Glob(pattern)
		require.NoError(t, err, "expected to list %s", pattern)
		for _, path := range files {
			if !strings.HasSuffix(path, "_test.go") {
				addActions(t, path, pkg, actions)
			}
		}
	}
	return actions
}

func addActions(t *testing.T, path, pkg string, actions map[string]string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	require.NoError(t, err, "expected %s to parse", path)
	var specs []*ast.ValueSpec
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			specs = append(specs, spec)
		}
		return true
	})
	for _, spec := range specs {
		for i, name := range spec.Names {
			if !strings.HasPrefix(name.Name, "Action") || i >= len(spec.Values) {
				continue
			}
			if literal, ok := spec.Values[i].(*ast.BasicLit); ok && literal.Kind == token.STRING {
				value, err := strconv.Unquote(literal.Value)
				require.NoError(t, err, "expected the value of %s to unquote", name.Name)
				actions[pkg+"."+name.Name] = value
			}
		}
	}
}

// withoutRule is the name of each action NextFile has no rule for.
func withoutRule(actions map[string]string) []string {
	var without []string
	for name, action := range actions {
		if !board.HasRule(action) {
			without = append(without, name)
		}
	}
	return without
}

func TestHasRule_holds_for_every_action_a_line_can_carry(t *testing.T) {
	t.Parallel()
	actions := loggedActions(t)

	without := withoutRule(actions)

	require.Subset(t, actions, map[string]string{"board.ActionStarted": "session.started", "log.ActionStarted": "log.started"}, "expected the constants to be found")
	require.Empty(t, without, "expected a rule for what a new file does with each action")
}

func TestHasRule_does_not_hold_for_an_action_docket_does_not_log(t *testing.T) {
	t.Parallel()

	require.False(t, board.HasRule("session.dreamed"), "expected no rule")
}

func TestNextFile_gives_the_closed_file_its_last_seq_and_the_last_ids_given(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		lines []log.Line
		want  log.Started
	}{
		{"ids given in this file",
			[]log.Line{asked(1, "s1", "c1", "c2"), withdrawn(2, "s1", `["c1"]`), answered(3, "c2", "8080"), sent(4, "s1", "b1"), claimed(5, "s1", "b1"), reportFiled(6, "r1")},
			log.Started{Closed: closingName, Seq: 6, Card: "c2", Batch: "b1", Report: "r1", Projects: []string{"/work/shop"}}},
		{"none given since the file's first line",
			[]log.Line{startedAt41(lastIDs), plain(42, "p1", board.ActionFileOpened)},
			log.Started{Closed: closingName, Seq: 42, Card: "c12", Batch: "b5", Report: "r3"}},
		{"one kind given since the file's first line",
			[]log.Line{startedAt41(lastIDs), asked(42, "s1", "c13"), withdrawn(43, "s1", `["c13"]`)},
			log.Started{Closed: closingName, Seq: 43, Card: "c13", Batch: "b5", Report: "r3", Projects: []string{"/work/shop"}}},
		{"none ever given",
			[]log.Line{plain(1, "p1", board.ActionFileOpened)},
			log.Started{Closed: closingName, Seq: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _, _ := nextFile(t, board.Closing{Name: closingName, Lines: c.lines}, outside{reviewed: []string{"r1"}})

			require.Equal(t, c.want, got, "expected the data of the next file's first line")
		})
	}
}

// The sessions that named a folder may be in none of the rows named.
func TestNextFile_keeps_every_project_folder_docket_knows_each_once(t *testing.T) {
	t.Parallel()
	lines := []log.Line{
		line(1, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":0,"apply":[],"repeats":[],"projects":["/work/docs"]}`),
		asked(2, "s1", "c1"),
		withdrawn(3, "s1", `["c1"]`),
		asked(4, "s2", "c2"),
		withdrawn(5, "s2", `["c2"]`),
	}
	o := outside{projects: []string{"/work/shop", "/work/blog", "/work/docs"}}

	got, _, _ := nextFile(t, board.Closing{Name: closingName, Lines: lines}, o)

	require.Equal(t, []string{"/work/docs", "/work/shop", "/work/blog"}, got.Projects,
		"expected the first line's folders, the sessions' and those from outside the log")
}

func TestNextFile_fails_on_a_line_replay_refuses(t *testing.T) {
	t.Parallel()

	_, err := board.NextFile(board.Closing{Name: closingName, Lines: []log.Line{answered(1, "c1", "8080")}}, outside{}.board())

	require.Error(t, err, "expected NextFile to refuse an answer of a card no line posted")
}

func TestNextFile_names_all_it_takes_to_hand_out_an_answer_not_picked_up(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		lines []log.Line
		apply []int
		want  board.Batch
	}{
		{"with a withdrawal across two ask calls and an undo", []log.Line{
			line(1, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":0,"card":"c10","batch":"b3","apply":[],"repeats":[]}`),
			asked(2, "s1", "c11", "c12"),
			asked(3, "s1", "c13", "c14"),
			asked(4, "s2", "c15"),
			withdrawn(5, "s2", `["c15"]`),
			withdrawn(6, "s1", `["c11","c13"]`),
			answered(7, "c14", "8080"),
			sent(8, "s1", "b4"),
			claimed(9, "s1", "b4"),
			answered(10, "c12", "Port 8080"),
			answered(11, "c12", "Port 9090"),
			undone(12, "c12"),
			sent(13, "s1", "b5"),
		}, []int{2, 3, 6, 7, 8, 9, 10, 11, 12, 13}, board.Batch{ID: "b5", Text: "c12: Port 8080\n"}},
		{"with a park undone after another send", []log.Line{
			line(1, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":0,"batch":"b3","apply":[],"repeats":[]}`),
			asked(4, "s1", "c1", "c2"),
			answered(5, "c1", "Port 8080"),
			later(6, "c1"),
			answered(7, "c2", "9090"),
			sent(8, "s1", "b4"),
			undone(9, "c1"),
			sent(10, "s1", "b5"),
			claimed(11, "s1", "b4"),
		}, []int{4, 5, 6, 7, 8, 9, 10, 11}, board.Batch{ID: "b5", Text: "c1: Port 8080\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _, replayed := nextFile(t, board.Closing{Name: closingName, Lines: c.lines}, outside{})

			batch, ok := replayed.NextBatch("s1")
			require.Equal(t, rowsOf(closingName, c.apply), got.Apply, "expected the rows to apply")
			require.True(t, ok, "expected a batch to claim")
			require.Equal(t, c.want, batch, "expected the batch as it was sent")
		})
	}
}
