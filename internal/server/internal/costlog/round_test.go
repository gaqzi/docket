// What a round does with a project, a bead or a transcript it cannot read, with a made-up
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
	// none says that there is no transcript.
	none    bool
	line    cost.Line
	skipped []cost.Skipped
	err     error
}

type recorded struct {
	root    string
	counted costlog.Counted
}

// madeUp is what a Round is handed.
type madeUp struct {
	t        *testing.T
	projects []string
	git      map[string]gitAnswer
	// due holds the beads of each main checkout, all of them due.
	due map[string][]string
	// known holds what bd says of a bead beyond its id.
	known map[string]cost.Bead
	// lines is what the transcripts say of each bead.
	lines map[string]lineAnswer
	// noProjects says why no transcripts at all can be read.
	noProjects error
	// noFolder says of a main checkout why it has no folder of transcripts.
	noFolder map[string]error
	// findErr fails each look for transcripts.
	findErr error
	// recordErr fails each attempt to log.
	recordErr error
	recorded  []recorded
	// changes is what has changed in the transcripts of each main checkout.
	changes map[string]cost.Changes
	// changedErr fails each look for what changed.
	changedErr error
	// keepErr fails each attempt to log transcripts.
	keepErr error
	kept    []keptOf
	stderr  bytes.Buffer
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
		ProjectsDir:   func() error { return m.noProjects },
		Folder:        func(root string) error { return m.noFolder[root] },
		Find:          func(string, []cost.Bead) (costlog.Transcripts, error) { return m, m.findErr },
		Record:        m.record,
		Changed:       m.changed,
		Keep:          m.keep,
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
		if known, ok := m.known[id]; ok {
			beads[i] = known
		}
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
	return answer.line, answer.err == nil && !answer.none, answer.skipped, answer.err
}

func (m *madeUp) record(_ context.Context, root string, counted costlog.Counted) error {
	if m.recordErr != nil {
		return m.recordErr
	}
	m.recorded = append(m.recorded, recorded{root: root, counted: counted})
	return nil
}

func (m *madeUp) changed(_ context.Context, root string, _ []cost.Bead) (cost.Changes, error) {
	return m.changes[root], m.changedErr
}

func (m *madeUp) keep(_ context.Context, root string, transcripts []cost.Transcript) error {
	if m.keepErr != nil {
		return m.keepErr
	}
	m.kept = append(m.kept, keptOf{root: root, transcripts: transcripts})
	return nil
}

// keptOf is the transcripts logged at once of a project.
type keptOf struct {
	root        string
	transcripts []cost.Transcript
}

func readable(id string) lineAnswer { return lineAnswer{line: cost.Line{Bead: id}} }

// took is a bead recorded with a cost.
func took(id string) costlog.Counted {
	return costlog.Counted{Bead: cost.Bead{ID: id}, Line: &cost.Line{Bead: id}}
}

func alphas(id string) recorded { return recorded{root: "/work/alpha", counted: took(id)} }

func TestRound_Run_goes_past_a_bead_whose_transcripts_cannot_be_read_and_logs_it_at_a_later_round(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-2", "al-3", "al-1"}
	m.lines = map[string]lineAnswer{"al-1": readable("al-1"), "al-2": readable("al-2"), "al-3": {err: errors.New("read the meta file a1.meta.json: bad")}}

	m.round().Run(t.Context())

	require.Equal(t, []recorded{alphas("al-2"), alphas("al-1")}, m.recorded, "expected the beads but al-3")
	require.Equal(t, "cannot log the cost of bead al-3 of /work/alpha: read the meta file a1.meta.json: bad\n", m.stderr.String(), "expected the error named")

	m.due["/work/alpha"] = []string{"al-3"}
	m.lines["al-3"] = readable("al-3")
	m.round().Run(t.Context())

	require.Equal(t, []recorded{alphas("al-2"), alphas("al-1"), alphas("al-3")}, m.recorded, "expected al-3 at the next round")
}

func TestRound_Run_leaves_a_projects_other_beads_for_later_when_one_cannot_be_logged(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-1", "al-2"}
	m.lines = map[string]lineAnswer{"al-1": readable("al-1"), "al-2": readable("al-2")}
	m.recordErr = errors.New("disk full")

	m.round().Run(t.Context())

	require.Empty(t, m.recorded, "expected nothing logged")
	require.Equal(t, "cannot log the cost of bead al-1 of /work/alpha: disk full\n", m.stderr.String(), "expected one failure told")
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
	m.changes = map[string]cost.Changes{
		"/work/plain": {Transcripts: []cost.Transcript{{ID: "s1"}}},
		"/work/shop":  {Transcripts: []cost.Transcript{{ID: "s2"}}},
	}

	m.round().Run(t.Context())

	want := []recorded{{root: "/work/plain", counted: took("pl-1")}, {root: "/work/shop", counted: took("sh-1")}}
	require.Equal(t, want, m.recorded, "expected each main checkout once, without the broken one")
	require.Equal(t, []keptOf{
		{root: "/work/plain", transcripts: []cost.Transcript{{ID: "s1"}}},
		{root: "/work/shop", transcripts: []cost.Transcript{{ID: "s2"}}},
	}, m.kept, "expected the transcripts of each")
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

func TestRound_Run_records_no_bead_of_a_project_without_a_folder_of_transcripts_and_tries_again(t *testing.T) {
	const said = "cannot find the transcripts of /work/alpha: no folder of its transcripts: /t/-work-alpha\n"
	tests := []struct {
		name string
		// due are the closed beads of alpha that are to be counted.
		due []string
		// want is what two looks say.
		want string
		// recorded is what is logged of the beads once the folder is there.
		recorded []recorded
	}{
		{name: "saying so while a closed bead is due", due: []string{"al-1"}, want: said + said,
			recorded: []recorded{{root: "/work/alpha", counted: costlog.Counted{Bead: cost.Bead{ID: "al-1"}}}}},
		{name: "in silence while none is due", due: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.due["/work/alpha"] = tt.due
			m.lines["al-1"] = lineAnswer{none: true}
			m.changes = map[string]cost.Changes{"/work/alpha": {Transcripts: []cost.Transcript{{ID: "s1"}}}}
			m.noFolder = map[string]error{"/work/alpha": errors.New("no folder of its transcripts: /t/-work-alpha")}

			m.round().Run(t.Context())
			m.round().Run(t.Context())

			require.Empty(t, m.recorded, "expected no bead logged")
			require.Empty(t, m.kept, "expected no transcripts read")
			require.Equal(t, tt.want, m.stderr.String(), "expected what is said of alpha")

			m.noFolder = nil
			m.round().Run(t.Context())

			require.Len(t, m.kept, 1, "expected alpha read once the folder is there")
			require.Equal(t, tt.recorded, m.recorded, "expected the due bead logged then")
		})
	}
}

func TestRound_Run_says_once_a_look_that_no_transcripts_can_be_read_and_looks_at_no_project(t *testing.T) {
	m := newMadeUp(t)
	m.projects = []string{"/work/alpha", "/work/beta"}
	// Neither git nor bd answers for these, and no bead is due.
	m.git = nil
	m.noProjects = errors.New("list the projects folder: open /t: no such file or directory")

	m.round().Run(t.Context())
	m.round().Run(t.Context())

	const said = "cannot read any transcripts: list the projects folder: open /t: no such file or directory\n"
	require.Equal(t, said+said, m.stderr.String(), "expected it said once at each look")
}

func TestRound_Run_records_a_bead_with_no_transcript_as_one_with_none(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-1"}
	m.lines["al-1"] = lineAnswer{none: true}

	m.round().Run(t.Context())

	want := []recorded{{root: "/work/alpha", counted: costlog.Counted{Bead: cost.Bead{ID: "al-1"}}}}
	require.Equal(t, want, m.recorded, "expected al-1 recorded without a line")
}

func TestRound_Run_records_a_bead_with_the_title_of_its_parent(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-1", "al-9"}
	m.known = map[string]cost.Bead{"al-1": {ID: "al-1", Parent: "al-9"}, "al-9": {ID: "al-9", Title: "Parser"}}
	m.lines = map[string]lineAnswer{"al-1": {none: true}, "al-9": {none: true}}

	m.round().Run(t.Context())

	want := []recorded{
		{root: "/work/alpha", counted: costlog.Counted{Bead: cost.Bead{ID: "al-1", Parent: "al-9"}, ParentTitle: "Parser"}},
		{root: "/work/alpha", counted: costlog.Counted{Bead: cost.Bead{ID: "al-9", Title: "Parser"}}},
	}
	require.Equal(t, want, m.recorded, "expected the title of al-9 with al-1 alone")
}

func TestRound_Run_keeps_at_once_all_that_changed_in_a_project_and_says_what_it_could_not_read(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = nil
	m.changes = map[string]cost.Changes{"/work/alpha": {
		Transcripts: []cost.Transcript{{ID: "s1"}, {ID: "s2"}},
		Skipped:     []cost.Skipped{{File: "/t/s2.jsonl", Rows: 2}},
		Untimed:     []cost.Skipped{{File: "/t/s1.jsonl", Rows: 3}},
		Unread:      []error{errors.New("read a transcript: open /t/s3.jsonl: permission denied")},
	}}

	m.round().Run(t.Context())

	require.Equal(t, []keptOf{{root: "/work/alpha", transcripts: []cost.Transcript{{ID: "s1"}, {ID: "s2"}}}}, m.kept, "expected both at once")
	require.Equal(t, "cannot log a transcript of /work/alpha: read a transcript: open /t/s3.jsonl: permission denied\n"+
		"passed over 2 rows that are not JSON in /t/s2.jsonl\n"+
		"passed over 3 turns without a time in /t/s1.jsonl\n", m.stderr.String(), "expected each told")
}

func TestRound_Run_logs_no_transcripts_line_for_a_project_with_nothing_new(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = nil

	m.round().Run(t.Context())

	require.Empty(t, m.kept, "expected nothing logged")
}

func TestRound_Run_keeps_the_transcripts_of_a_project_whose_beads_transcripts_it_cannot_find(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = []string{"al-1"}
	m.findErr = errors.New("read the session /t/s1.jsonl: denied")
	m.changes = map[string]cost.Changes{"/work/alpha": {Transcripts: []cost.Transcript{{ID: "s2"}}}}

	m.round().Run(t.Context())

	require.Equal(t, []keptOf{{root: "/work/alpha", transcripts: []cost.Transcript{{ID: "s2"}}}}, m.kept, "expected s2 logged")
}

func TestRound_Run_names_a_project_whose_transcripts_it_cannot_read_or_log(t *testing.T) {
	tests := []struct {
		name                string
		changedErr, keepErr error
		want                string
	}{
		{name: "read", changedErr: errors.New("list the projects folder: denied"),
			want: "cannot find the transcripts of /work/alpha: list the projects folder: denied\n"},
		{name: "logged", keepErr: errors.New("disk full"),
			want: "cannot log the transcripts of /work/alpha: disk full\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.due["/work/alpha"] = nil
			m.changes = map[string]cost.Changes{"/work/alpha": {Transcripts: []cost.Transcript{{ID: "s1"}}}}
			m.changedErr, m.keepErr = tt.changedErr, tt.keepErr

			m.round().Run(t.Context())

			require.Empty(t, m.kept, "expected nothing logged")
			require.Equal(t, tt.want, m.stderr.String(), "expected the failure told")
		})
	}
}

func TestRound_Run_logs_nothing_of_a_project_it_is_stopped_in(t *testing.T) {
	m := newMadeUp(t)
	m.due["/work/alpha"] = nil
	round := m.round()
	ended := false
	round.Ended = func(context.Context) bool { return ended }
	round.Changed = func(context.Context, string, []cost.Bead) (cost.Changes, error) {
		ended = true
		return cost.Changes{Transcripts: []cost.Transcript{{ID: "s1"}}}, nil
	}

	round.Run(t.Context())

	require.Empty(t, m.kept, "expected nothing logged")
}
