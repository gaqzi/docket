// What a round does with a project or a bead it cannot read, with a made-up
// docket, git, bd and transcripts.

package costlog_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/cost"
	"docket/internal/server/internal/costlog"
)

// errNotRepository is what a made-up git says of a folder in no repository.
var errNotRepository = errors.New("not a git repository")

type gitAnswer struct {
	out string
	err error
}

type lineAnswer struct {
	line    cost.Line
	skipped []cost.Skipped
	err     error
}

type recorded struct {
	root string
	line cost.Line
}

// madeUp is what a Round is handed.
type madeUp struct {
	t        *testing.T
	projects []string
	git      map[string]gitAnswer
	// due holds the beads of each main checkout, all of them due.
	due map[string][]string
	// lines is what the transcripts say of each bead.
	lines map[string]lineAnswer
	// findErr fails each look for transcripts.
	findErr  error
	recorded []recorded
	stderr   bytes.Buffer
}

// newMadeUp is one project, /work/alpha, in no repository.
func newMadeUp(t *testing.T) *madeUp {
	t.Helper()
	return &madeUp{
		t:        t,
		projects: []string{"/work/alpha"},
		git:      map[string]gitAnswer{"/work/alpha": {err: errNotRepository}},
		due:      map[string][]string{},
		lines:    map[string]lineAnswer{},
	}
}

func (m *madeUp) round() costlog.Round {
	return costlog.Round{
		Ended:         func(context.Context) bool { return false },
		Projects:      func(context.Context) []string { return m.projects },
		GitCommonDir:  m.gitCommonDir,
		NotRepository: func(err error) bool { return errors.Is(err, errNotRepository) },
		Beads:         m.beads,
		Due:           func(root string, _ []cost.Bead) []string { return m.due[root] },
		Find:          func(string, []cost.Bead) (costlog.Transcripts, error) { return m, m.findErr },
		Record:        m.record,
		Stderr:        &m.stderr,
	}
}

func (m *madeUp) gitCommonDir(_ context.Context, dir string) (string, error) {
	m.t.Helper()
	answer, ok := m.git[dir]
	if !ok {
		m.t.Errorf("expected git to be asked of a known project, got %q", dir)
	}
	return answer.out, answer.err
}

func (m *madeUp) beads(_ context.Context, root string) ([]cost.Bead, error) {
	m.t.Helper()
	ids, ok := m.due[root]
	if !ok {
		m.t.Errorf("expected bd to be asked in a main checkout, got %q", root)
	}
	beads := make([]cost.Bead, len(ids))
	for i, id := range ids {
		beads[i] = cost.Bead{ID: id}
	}
	return beads, nil
}

// Line makes madeUp the transcripts of every project.
func (m *madeUp) Line(id string, _ time.Time) (cost.Line, bool, []cost.Skipped, error) {
	m.t.Helper()
	answer, ok := m.lines[id]
	if !ok {
		m.t.Errorf("expected the line of a due bead to be read, got %q", id)
	}
	return answer.line, answer.err == nil, answer.skipped, answer.err
}

func (m *madeUp) record(_ context.Context, root string, line cost.Line) error {
	m.recorded = append(m.recorded, recorded{root: root, line: line})
	return nil
}

func readable(id string) lineAnswer { return lineAnswer{line: cost.Line{Bead: id}} }

func alphas(id string) recorded { return recorded{root: "/work/alpha", line: cost.Line{Bead: id}} }

func TestRound_Run_stops_before_a_bead_whose_transcripts_cannot_be_read_and_does_the_rest_next_round(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-2", "al-3", "al-1"}
	m.lines = map[string]lineAnswer{"al-1": readable("al-1"), "al-2": readable("al-2"), "al-3": {err: errors.New("read the meta file a1.meta.json: bad")}}

	m.round().Run(t.Context())

	require.Equal(t, []recorded{alphas("al-2")}, m.recorded, "expected the round to stop before al-3")
	require.Equal(t, "cannot log the cost of bead al-3 of /work/alpha: read the meta file a1.meta.json: bad\n", m.stderr.String(), "expected the error named")

	m.due["/work/alpha"] = []string{"al-3", "al-1"}
	m.lines["al-3"] = readable("al-3")
	m.round().Run(t.Context())

	require.Equal(t, []recorded{alphas("al-2"), alphas("al-3"), alphas("al-1")}, m.recorded, "expected the rest at the next round")
}

func TestRound_Run_logs_a_bead_with_rows_that_are_not_JSON_and_says_how_many_it_passed_over(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-1"}
	m.lines["al-1"] = lineAnswer{line: cost.Line{Bead: "al-1"}, skipped: []cost.Skipped{{File: "/t/s.jsonl", Rows: 2}}}

	m.round().Run(t.Context())

	require.Equal(t, []recorded{alphas("al-1")}, m.recorded, "expected al-1 logged")
	require.Equal(t, "passed over 2 rows that are not JSON in /t/s.jsonl\n", m.stderr.String(), "expected the rows told")
}

func TestRound_Run_logs_each_main_checkout_once_and_leaves_out_a_project_git_cannot_tell_it_of(t *testing.T) {
	m := newMadeUp(t)
	m.projects = []string{"/work/broken", "/work/plain", "/work/shop", "/work/shop/.claude/worktrees/al-9"}
	m.git = map[string]gitAnswer{
		"/work/broken":                      {err: errors.New("bad config")},
		"/work/plain":                       {err: errNotRepository},
		"/work/shop":                        {out: "/work/shop/.git\n"},
		"/work/shop/.claude/worktrees/al-9": {out: "/work/shop/.git\n"},
	}
	m.due = map[string][]string{"/work/plain": {"pl-1"}, "/work/shop": {"sh-1"}}
	m.lines = map[string]lineAnswer{"pl-1": readable("pl-1"), "sh-1": readable("sh-1")}

	m.round().Run(t.Context())

	want := []recorded{{root: "/work/plain", line: cost.Line{Bead: "pl-1"}}, {root: "/work/shop", line: cost.Line{Bead: "sh-1"}}}
	require.Equal(t, want, m.recorded, "expected each main checkout once, without the broken one")
	require.Equal(t, "cannot find the main checkout of /work/broken: bad config\n", m.stderr.String(), "expected the broken one named")
}

func TestRound_Run_names_a_project_whose_transcripts_it_cannot_find(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-1"}
	m.lines["al-1"] = readable("al-1")
	m.findErr = errors.New("list the projects folder: not a directory")

	m.round().Run(t.Context())

	require.Empty(t, m.recorded, "expected nothing logged")
	require.Equal(t, "cannot find the transcripts of /work/alpha: list the projects folder: not a directory\n", m.stderr.String(), "expected alpha named")
}
