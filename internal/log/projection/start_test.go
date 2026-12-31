package projection_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"

	"github.com/stretchr/testify/require"
)

// The names of the files a test lays out: the current log, the closed files
// before it, and the state files with the copies from the start of log files.
const (
	current = "log.jsonl"
	older   = "log-2026-03-09.jsonl"
	closed  = "log-2026-03-10.jsonl"

	bellNow  = "projection/bell.json"
	gongNow  = "projection/gong.json"
	bellAt3  = "log.from-3/bell.json"
	gongAt3  = "log.from-3/gong.json"
	bellAt5  = "log.from-5/bell.json"
	gongAt5  = "log.from-5/gong.json"
	cutShort = `{"format":2,`
)

// heard is what a made-up projection holds: the seq of each line it took.
type heard struct {
	Seqs []int `json:"seqs"`
}

func hearing(name, kind string, into *heard) projection.Projection {
	take := func(l log.Line) (func(), error) {
		return func() { into.Seqs = append(into.Seqs, l.Seq) }, nil
	}
	return projection.Projection{Name: name, Format: 2, Holds: into, Takes: map[string]projection.Plan{
		kind:              take,
		log.ActionOpened:  projection.Nothing,
		log.ActionStarted: projection.Nothing,
	}}
}

// kept is a Set, and beside it the seq of each line given to Apply and to
// Remember.
type kept struct {
	set               *projection.Set
	bell, gong        heard
	applied, recalled []int
	// open is what its bell says to Open, and gongOpen what its gong does.
	open, gongOpen bool
}

// freshKept knows nothing. Its gong is from a file added later.
func freshKept() *kept {
	k := &kept{}
	bell := hearing("bell", rung, &k.bell)
	bell.Open = func() bool { return k.open }
	gong := hearing("gong", struck, &k.gong)
	gong.Added = true
	gong.Open = func() bool { return k.gongOpen }
	// The last has no Open.
	k.set = projection.New(unchanged, bell, gong, projection.Projection{})
	return k
}

func (k *kept) Set() *projection.Set { return k.set }

func (k *kept) Apply(l log.Line) error {
	if err := k.set.Apply(l); err != nil {
		return err
	}
	k.applied = append(k.applied, l.Seq)
	return nil
}

func (k *kept) CheckSame(other *kept) error { return k.set.CheckSame(other.set) }

func (k *kept) Remember(l log.Line) error {
	k.recalled = append(k.recalled, l.Seq)
	return nil
}

// known is all that a kept knows.
type known struct {
	Bell, Gong, Applied, Recalled []int
}

func knownOf(k *kept) known {
	return known{Bell: k.bell.Seqs, Gong: k.gong.Seqs, Applied: k.applied, Recalled: k.recalled}
}

// entry is the text of a log line in a file.
func entry(seq int, kind string) string {
	return fmt.Sprintf(`{"seq":%d,"at":"2026-03-10T08:00:00Z","session":"s1","action":%q,"data":{}}`+"\n", seq, kind)
}

// stateFile is the text of a state file that has come to seq and holds the seqs.
func stateFile(seq int, seqs string) string {
	return fmt.Sprintf(`{"format":2,"seq":%d,"state":{"seqs":%s}}`, seq, seqs)
}

// openLog writes the files into a folder of their own, and returns its current
// log, opened, and the state files beside it.
func openLog(t *testing.T, files map[string]string) (*log.Log, projection.Folder) {
	t.Helper()
	return openLogIn(t, t.TempDir(), files)
}

// openLogIn is openLog in the folder given.
func openLogIn(t *testing.T, folder string, files map[string]string) (*log.Log, projection.Folder) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(folder, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700), "setup: make the folder of %s", name)
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600), "setup: write %s", name)
	}
	path := filepath.Join(folder, current)
	opened, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	return opened, projection.Beside(path)
}

// The state files of each case hold seqs that no line has, such as 100, where a
// case is to show that they are what was read.
func TestStart_takes_the_state_files_or_says_why_it_built_them_again(t *testing.T) {
	bell, gong := stateFile(4, "[100]"), stateFile(3, "[200]")
	bellStart, gongStart := stateFile(1, "[1]"), stateFile(2, "[2]")
	fromStart := known{Bell: []int{1, 4}, Gong: []int{2, 5}, Applied: []int{3, 4, 5}}
	cases := []struct {
		name    string
		files   map[string]string
		rebuilt []string
		want    known
	}{
		{
			name:    "whole files are kept, and only the lines after them are told",
			files:   map[string]string{bellNow: bell, gongNow: gong, bellAt3: bellStart, gongAt3: gongStart},
			rebuilt: nil,
			want:    known{Bell: []int{100}, Gong: []int{200, 5}, Applied: []int{3, 4, 5}},
		},
		{
			name:    "one file is missing",
			files:   map[string]string{gongNow: gong, bellAt3: bellStart, gongAt3: gongStart},
			rebuilt: []string{"bell.json is missing or empty"},
			want:    fromStart,
		},
		{
			name:    "there are no files",
			files:   map[string]string{bellAt3: bellStart, gongAt3: gongStart},
			rebuilt: []string{"there were none"},
			want:    fromStart,
		},
		{
			name:    "an added file is lost, which its copy holds",
			files:   map[string]string{bellNow: bell, bellAt3: bellStart, gongAt3: gongStart},
			rebuilt: []string{"gong.json is missing or empty"},
			want:    fromStart,
		},
		{
			name:    "a file is from before another was added, as its whole copy lacks it too",
			files:   map[string]string{bellNow: bell, bellAt3: bellStart},
			rebuilt: nil,
			want:    known{Bell: []int{100}, Gong: []int{5}, Applied: []int{3, 4, 5}},
		},
		{
			name:    "an added file is lost, and the copy that lacks it is damaged, so the file before is used",
			files:   map[string]string{bellNow: bell, bellAt3: cutShort},
			rebuilt: []string{"gong.json is missing or empty"},
			want:    known{Bell: []int{1, 4}, Gong: []int{2, 5}, Applied: []int{1, 2, 3, 4, 5}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.files[closed] = entry(1, rung) + entry(2, struck)
			c.files[current] = entry(3, log.ActionOpened) + entry(4, rung) + entry(5, struck)
			from, files := openLog(t, c.files)

			got, rebuilt, err := projection.Start(from, files, freshKept)

			require.NoError(t, err, "expected Start to start")
			require.Equal(t, c.rebuilt, rebuilt, "expected why the files were built again")
			require.Equal(t, c.want, knownOf(got), "expected what Start knows")
		})
	}
}

// noCurrentFiles reads no state file, so that Start builds from the log alone.
type noCurrentFiles struct{ projection.Folder }

func (noCurrentFiles) Read() (map[string][]byte, error) { return nil, nil }

func TestRebuild_goes_back_to_the_newest_log_file_it_can_trust(t *testing.T) {
	cases := []struct {
		name    string
		bellAt3 string
		bellAt5 string
		applied []int
	}{
		{"the current one, whose copy is whole", stateFile(1, "[1]"), stateFile(4, "[1,4]"), []int{5, 6}},
		{"the one before, when that copy is damaged", stateFile(1, "[1]"), cutShort, []int{3, 4, 5, 6}},
		{"the first, when each copy is damaged", cutShort, cutShort, []int{1, 2, 3, 4, 5, 6}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			from, files := openLog(t, map[string]string{
				older:   entry(1, rung) + entry(2, struck),
				closed:  entry(3, log.ActionOpened) + entry(4, rung),
				current: entry(5, log.ActionOpened) + entry(6, struck),
				bellNow: stateFile(6, "[100]"), gongNow: stateFile(6, "[200]"),
				bellAt3: c.bellAt3, gongAt3: stateFile(2, "[2]"),
				bellAt5: c.bellAt5, gongAt5: stateFile(3, "[2]"),
			})

			got, _, err := projection.Start(from, noCurrentFiles{files}, freshKept)

			require.NoError(t, err, "expected Rebuild to build from the log")
			require.Equal(t, known{Bell: []int{1, 4}, Gong: []int{2, 6}, Applied: c.applied}, knownOf(got), "expected what Rebuild knows")
		})
	}
}

func TestRebuild_names_the_closed_file_of_a_line_it_cannot_read(t *testing.T) {
	from, files := openLog(t, map[string]string{
		closed:  entry(1, rung) + entry(2, "drum.beaten"),
		current: entry(3, log.ActionOpened),
		bellAt3: cutShort,
	})

	_, _, err := projection.Start(from, noCurrentFiles{files}, freshKept)

	require.ErrorContains(t, err, `in the closed file log-2026-03-10.jsonl: cannot read log line 2: unknown action "drum.beaten"`, "expected the file and the line of Rebuild's failure")
}

func TestStart_of_a_first_log_file_tells_a_lost_added_file_only_when_a_line_changed_it(t *testing.T) {
	cases := []struct {
		name    string
		log     string
		rebuilt []string
		want    known
	}{
		{
			"a line has changed it",
			entry(1, rung) + entry(2, struck),
			[]string{"gong.json is missing or empty"},
			known{Bell: []int{1}, Gong: []int{2}, Applied: []int{1, 2}},
		},
		{
			"no line has changed it",
			entry(1, rung) + entry(2, rung),
			nil,
			known{Bell: []int{1, 2}, Applied: []int{1, 2}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			from, files := openLog(t, map[string]string{current: c.log, bellNow: stateFile(1, "[1]")})

			got, rebuilt, err := projection.Start(from, files, freshKept)

			require.NoError(t, err, "expected Start to start")
			require.Equal(t, c.rebuilt, rebuilt, "expected why the files were built again")
			require.Equal(t, c.want, knownOf(got), "expected what Start knows")
		})
	}
}

func TestStart_applies_the_rows_a_started_line_names_and_only_remembers_its_repeats(t *testing.T) {
	started := fmt.Sprintf(`{"seq":4,"at":"2026-03-10T08:00:00Z","session":"","action":"log.started","data":{"closed":%[1]q,"seq":3,"apply":[{"file":%[1]q,"seqs":[1]}],"repeats":[{"file":%[1]q,"seqs":[2]}]}}`, closed)
	from, files := openLog(t, map[string]string{
		closed:  entry(1, rung) + entry(2, struck) + entry(3, rung),
		current: started + "\n" + entry(5, struck),
	})

	got, rebuilt, err := projection.Start(from, files, freshKept)

	require.NoError(t, err, "expected Start to start")
	require.Equal(t, []string{"there were none"}, rebuilt, "expected why the files were built again")
	require.Equal(t, known{Bell: []int{1}, Gong: []int{5}, Applied: []int{1, 4, 5}, Recalled: []int{2}}, knownOf(got), "expected what Start knows")
}

func TestStart_fails_for_an_empty_log_beside_state_files(t *testing.T) {
	cases := []struct {
		name string
		left string
	}{
		{"the files as they are", bellNow},
		{"only the copy from the start of a log file", bellAt3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			from, files := openLog(t, map[string]string{current: "", c.left: stateFile(1, "[1]")})

			_, _, err := projection.Start(from, files, freshKept)

			require.ErrorContains(t, err, "the log is empty, but there are state files beside it", "expected Start to fail")
		})
	}
}

// noListOfStarts cannot tell which copies of the state files it kept.
type noListOfStarts struct {
	projection.Folder

	err error
}

func (f noListOfStarts) Starts() ([]int, error) { return nil, f.err }

func TestStart_fails_for_an_empty_log_when_the_copies_cannot_be_listed(t *testing.T) {
	from, folder := openLog(t, map[string]string{current: ""})
	unlisted := errors.New("cannot list the copies")

	_, _, err := projection.Start(from, noListOfStarts{folder, unlisted}, freshKept)

	require.ErrorIs(t, err, unlisted, "expected Start to fail with the error of the list")
}

func TestStart_refuses_to_start_when_the_log_cannot_give_what_the_state_files_held(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			"a file of the copy covers the first line of its log file",
			map[string]string{current: entry(3, log.ActionOpened) + entry(4, rung), bellAt3: stateFile(3, "[3]")},
			"cannot read the copy of the state files from line 3: bell.json covers line 3 and the log stops at line 2",
		},
		{
			"the copy is damaged and the closed file before it is not a log, and both are named",
			map[string]string{closed: "not a log\n", current: entry(3, log.ActionOpened), bellAt3: cutShort},
			"in the copy from the start of the log file at line 3, bell.json is not whole JSON\ncannot read the first line of ",
		},
		{
			"two copies are damaged and no older file is kept, and the newest copy is named",
			map[string]string{closed: entry(3, log.ActionOpened) + entry(4, rung), current: entry(5, log.ActionOpened), bellAt3: cutShort, bellAt5: cutShort},
			"no log file kept leads up to line 3: in the copy from the start of the log file at line 5, bell.json is not whole JSON",
		},
		{
			"an added file is missing and the copy cannot be listed",
			map[string]string{closed: entry(1, rung) + entry(2, struck), current: entry(3, log.ActionOpened) + entry(4, rung), bellNow: stateFile(4, "[4]"), "log.from-3": "not a folder"},
			"cannot list the state files",
		},
		{
			"an added file is missing and the copy that lacks it covers the first line of its log file",
			map[string]string{closed: entry(1, rung) + entry(2, struck), current: entry(3, log.ActionOpened) + entry(4, rung), bellNow: stateFile(4, "[4]"), bellAt3: stateFile(3, "[3]")},
			"cannot read the copy of the state files from line 3: bell.json covers line 3 and the log stops at line 2",
		},
		{
			"a state file covers the line after the last of the log",
			map[string]string{closed: entry(1, rung) + entry(2, struck), current: entry(3, log.ActionOpened) + entry(4, rung) + entry(5, struck), bellNow: stateFile(6, "[6]"), gongNow: stateFile(5, "[5]")},
			"bell.json covers line 6 and the log stops at line 5",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			from, files := openLog(t, c.files)

			_, _, err := projection.Start(from, files, freshKept)

			require.ErrorContains(t, err, c.want, "expected Start to fail")
		})
	}
}
