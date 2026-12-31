package projection_test

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"

	"github.com/stretchr/testify/require"
)

// newFiles returns the files of a made-up log and its state files, in UTC.
func newFiles(from *log.Log, folder projection.Folder) *projection.Files[*kept] {
	return &projection.Files[*kept]{Log: from, State: folder, Saver: projection.NewSaver(folder), Zone: time.UTC, Fresh: freshKept}
}

func TestFiles_Due_once_the_day_of_the_first_line_is_over_and_nothing_is_open(t *testing.T) {
	lastOfTheDay := time.Date(2026, 3, 10, 23, 59, 59, 0, time.UTC)
	nextDay := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		log  string
		open bool
		// gongOpen is that of a projection after one that is not open.
		gongOpen bool
		now      time.Time
		want     bool
	}{
		{"the day is over and nothing is open", entry(1, rung), false, false, nextDay, true},
		{"one that is open holds it back", entry(1, rung), true, false, nextDay, false},
		{"a later one alone that is open holds it back", entry(1, rung), false, true, nextDay, false},
		{"the same day holds it back", entry(1, rung), false, false, lastOfTheDay, false},
		{"never without a line", "", false, false, nextDay, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := newFiles(openLog(t, map[string]string{current: c.log}))
			things := freshKept()
			things.open, things.gongOpen = c.open, c.gongOpen

			got := files.Due(things, c.now)

			require.Equal(t, c.want, got, "expected what Due says")
		})
	}
}

func TestFiles_Due_never_for_a_log_kept_in_one_file(t *testing.T) {
	from, _ := openLog(t, map[string]string{current: entry(1, rung)})
	files := &projection.Files[*kept]{Log: from, Zone: time.UTC, Fresh: freshKept}

	got := files.Due(freshKept(), time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC))

	require.False(t, got, "expected Due without state files")
}

func TestFiles_StartNew_goes_on_in_a_new_file_and_returns_what_a_start_on_it_gives(t *testing.T) {
	dir := t.TempDir()
	lines := entry(1, rung) + entry(2, struck)
	from, folder := openLogIn(t, dir, map[string]string{current: lines})
	things, _, err := projection.Start(from, folder, freshKept)
	require.NoError(t, err, "setup: start on the log")
	now := time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC)

	got, err := newFiles(from, folder).StartNew(things, now)

	require.NoError(t, err, "expected StartNew to start a new file")
	require.Equal(t, known{Bell: []int{1}, Gong: []int{2}, Applied: []int{3}}, knownOf(got), "expected what StartNew returns")
	require.Equal(t, []log.Line{{Seq: 3, At: now, Action: log.ActionOpened, Data: jsontext.Value(`{}`)}}, from.Lines(), "expected the new file's lines")
	requireText(t, filepath.Join(dir, closed), lines)
	require.DirExists(t, filepath.Join(dir, "log.from-3"), "expected the copy of the state files kept")
}

func TestFiles_StartNew_stops_when_the_copy_differs_from_the_log_and_leaves_none(t *testing.T) {
	dir := t.TempDir()
	lines := entry(3, log.ActionOpened)
	from, folder := openLogIn(t, dir, map[string]string{
		closed:  entry(1, rung) + entry(2, struck),
		current: lines,
		bellNow: stateFile(3, "[100]"), gongNow: stateFile(3, "[2]"),
		bellAt3: stateFile(1, "[1]"), gongAt3: stateFile(2, "[2]"),
	})
	things, _, err := projection.Start(from, folder, freshKept)
	require.NoError(t, err, "setup: start on the state files")

	_, err = newFiles(from, folder).StartNew(things, time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC))

	require.ErrorContains(t, err, "the state files would lose or change what is in [bell.json]", "expected StartNew to fail")
	requireText(t, filepath.Join(dir, current), lines)
	require.NoDirExists(t, filepath.Join(dir, "log.from-4"), "expected no copy left")
}

// emptiedCopy keeps a copy of the state files whose bell.json is empty.
type emptiedCopy struct {
	projection.Folder

	dir string
}

func (f emptiedCopy) KeepStart(seq int) error {
	if err := f.Folder.KeepStart(seq); err != nil {
		return err
	}
	// A new file in its place, as the copy is a second name of the state file.
	empty := filepath.Join(f.dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		return err
	}
	return os.Rename(empty, filepath.Join(f.dir, fmt.Sprintf("log.from-%d", seq), "bell.json"))
}

func TestFiles_StartNew_refuses_a_copy_that_is_not_whole_when_read_back(t *testing.T) {
	dir := t.TempDir()
	lines := entry(1, struck)
	from, folder := openLogIn(t, dir, map[string]string{current: lines})
	things, _, err := projection.Start(from, folder, freshKept)
	require.NoError(t, err, "setup: start on the log")
	files := newFiles(from, folder)
	files.State = emptiedCopy{folder, dir}

	_, err = files.StartNew(things, time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC))

	require.ErrorContains(t, err, "the state files, read back, are not whole: bell.json is missing or empty", "expected StartNew to fail")
	requireText(t, filepath.Join(dir, current), lines)
	require.NoDirExists(t, filepath.Join(dir, "log.from-2"), "expected no copy left")
}

// fullDisk writes no state file.
type fullDisk struct {
	projection.Folder

	err error
}

func (f fullDisk) Write(string, []byte) error { return f.err }

func TestFiles_StartNew_fails_when_the_state_files_cannot_be_saved(t *testing.T) {
	dir := t.TempDir()
	lines := entry(1, rung) + entry(2, struck)
	from, folder := openLogIn(t, dir, map[string]string{current: lines, bellNow: stateFile(1, "[1]"), gongNow: stateFile(2, "[2]")})
	things, _, err := projection.Start(from, folder, freshKept)
	require.NoError(t, err, "setup: start on the log")
	full := fullDisk{folder, errors.New("the disk is full")}
	files := newFiles(from, folder)
	files.State, files.Saver = full, projection.NewSaver(full)

	_, err = files.StartNew(things, time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC))

	require.ErrorIs(t, err, full.err, "expected StartNew to fail with the error of the save")
	requireText(t, filepath.Join(dir, current), lines)
	require.NoDirExists(t, filepath.Join(dir, "log.from-3"), "expected no copy left")
}

func requireText(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	require.NoError(t, err, "expected %s to be read", path)
	require.Equal(t, want, string(got), "expected the text of %s", path)
}
