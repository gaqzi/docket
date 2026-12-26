package log_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"docket/internal/log"

	"github.com/stretchr/testify/require"
)

// day is the name of the file closed on the nth of March 2026.
func day(n int) string {
	return fmt.Sprintf("log-2026-03-%02d.jsonl", n)
}

// days are the names of the files closed from the from-th to the to-th.
func days(from, to int) []string {
	var names []string
	for n := from; n <= to; n++ {
		names = append(names, day(n))
	}
	return names
}

// rowOf names the second row of day(n), in a folder whose first file is day(1).
func rowOf(n int) []log.Rows {
	return []log.Rows{{File: day(n), Seqs: []int{2 * n}}}
}

// pointing is the rows a file's first line names.
type pointing struct{ apply, repeats []log.Rows }

// dailyLogs is the content, by name, of the closed files, oldest first, and of
// log.jsonl after them. Each holds two lines and the seqs run on. The first
// file is from before daily files: it has no log.started line.
func dailyLogs(t *testing.T, closed []string, names map[string]pointing) map[string]string {
	t.Helper()
	list := func(rows []log.Rows) string {
		if rows == nil {
			rows = []log.Rows{}
		}
		text, err := json.Marshal(rows)
		require.NoError(t, err, "setup: encode the named rows")
		return string(text)
	}
	files := map[string]string{}
	for i, name := range append(append([]string(nil), closed...), "log.jsonl") {
		seq := 2*i + 1
		first := logLine(seq)
		if i > 0 {
			first = startedLine(seq, seq-1, list(names[name].apply), list(names[name].repeats))
		}
		files[name] = first + "\n" + logLine(seq+1) + "\n"
	}
	return files
}

// chainOfPointers is daily files to day(9) and log.jsonl, each pointing to the
// one before.
func chainOfPointers() map[string]pointing {
	chain := map[string]pointing{"log.jsonl": {apply: rowOf(9)}}
	for n := 2; n <= 9; n++ {
		chain[day(n)] = pointing{apply: rowOf(n - 1)}
	}
	return chain
}

// addOthers adds to files, under each name, a file that is not docket's.
func addOthers(files map[string]string, names []string) {
	for _, name := range names {
		files[name] = "not docket's closed file\n"
	}
}

// only is what filesUnder returns for a folder holding just these of files.
func only(folder string, files map[string]string, names ...string) map[string]string {
	kept := map[string]string{}
	for _, name := range names {
		kept[filepath.Join(folder, name)] = files[name]
	}
	return kept
}

func TestLog_DeleteOld_keeps_the_last_8_files_and_those_they_point_to(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		closed []string
		names  map[string]pointing
		want   []string
	}{
		{name: "seven closed files are all kept", closed: days(3, 9), names: nil, want: days(3, 9)},
		{name: "an eighth closed file goes", closed: days(2, 9), names: nil, want: days(3, 9)},
		{name: "every older file goes", closed: days(1, 9), names: nil, want: days(3, 9)},
		{name: "a file the current one points to stays", closed: days(1, 9), names: map[string]pointing{"log.jsonl": {apply: rowOf(1)}}, want: append(days(3, 9), day(1))},
		{name: "a row named only for its action id counts as pointing", closed: days(1, 9), names: map[string]pointing{"log.jsonl": {repeats: rowOf(1)}}, want: append(days(3, 9), day(1))},
		{name: "a file named with no row is not pointed to", closed: days(1, 9), names: map[string]pointing{"log.jsonl": {apply: []log.Rows{{File: day(1), Seqs: []int{}}}}}, want: days(3, 9)},
		{name: "a file pointed to only by an older one than the 8 goes with it", closed: days(1, 9), names: map[string]pointing{day(2): {apply: rowOf(1)}}, want: days(3, 9)},
		{name: "files that each point to the one before do not all stay", closed: days(1, 9), names: chainOfPointers(), want: days(2, 9)},
		{name: "the age of a file is its first seq, not the date in its name", closed: append([]string{day(30)}, days(2, 8)...), names: nil, want: days(2, 8)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			files := dailyLogs(t, tt.closed, tt.names)
			writeFiles(t, folder, files)
			l := openLog(t, filepath.Join(folder, "log.jsonl"))

			_, err := l.DeleteOld(os.Remove, nil)

			require.NoError(t, err, "expected DeleteOld to succeed")
			require.Equal(t, only(folder, files, append(tt.want, "log.jsonl")...), filesUnder(t, folder), "expected these files to be left, unchanged")
		})
	}
}

func TestLog_DeleteOld_keeps_the_file_of_each_line_still_needed_and_tells_which_files_are_left(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		needed []int
		names  map[string]pointing
		want   []string
		starts []int
	}{
		{name: "no line", needed: nil, names: nil, want: days(3, 9), starts: []int{5, 7, 9, 11, 13, 15, 17, 19}},
		{name: "the first line of a file", needed: []int{3}, names: nil, want: days(2, 9), starts: []int{3, 5, 7, 9, 11, 13, 15, 17, 19}},
		{name: "the last line of a file", needed: []int{2}, names: nil, want: append(days(3, 9), day(1)), starts: []int{1, 5, 7, 9, 11, 13, 15, 17, 19}},
		{name: "a line of the current file", needed: []int{20}, names: nil, want: days(3, 9), starts: []int{5, 7, 9, 11, 13, 15, 17, 19}},
		{name: "a line of a file in the old form, which points to another", needed: []int{4}, names: map[string]pointing{day(2): {apply: rowOf(1)}}, want: days(1, 9),
			starts: []int{1, 3, 5, 7, 9, 11, 13, 15, 17, 19}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			files := dailyLogs(t, days(1, 9), tt.names)
			writeFiles(t, folder, files)
			l := openLog(t, filepath.Join(folder, "log.jsonl"))

			starts, err := l.DeleteOld(os.Remove, tt.needed)

			require.NoError(t, err, "expected DeleteOld to succeed")
			require.Equal(t, only(folder, files, append(tt.want, "log.jsonl")...), filesUnder(t, folder), "expected these files to be left, unchanged")
			require.Equal(t, tt.starts, starts, "expected the seq of the first line of each file left")
		})
	}
}

func TestLog_DeleteOld_counts_the_names_of_a_file_as_one(t *testing.T) {
	t.Parallel()
	const second = "log-2026-03-09-2.jsonl"
	toSecond := map[string]pointing{"log.jsonl": {apply: []log.Rows{{File: second, Seqs: []int{2}}}}}
	tests := []struct {
		name   string
		closed []string
		names  map[string]pointing
		// of is the file that second is another name of, by a hard link or by a
		// symlink.
		of   string
		link func(t *testing.T, folder, of string)
		want []string
	}{
		{name: "seven closed files, one under two names, are all kept", closed: days(3, 9), names: nil, of: day(3), link: hardLink(second), want: append(days(3, 9), second)},
		{name: "an old file loses both its hard linked names", closed: days(1, 9), names: nil, of: day(1), link: hardLink(second), want: days(3, 9)},
		{name: "an old file loses its symlink with it", closed: days(1, 9), names: nil, of: day(1), link: symlink(second), want: days(3, 9)},
		{name: "a pointer to the second name keeps both", closed: days(1, 9), names: toSecond, of: day(1), link: hardLink(second), want: append(days(3, 9), day(1), second)},
		{name: "a symlink to FILE is neither counted nor deleted", closed: days(3, 9), names: nil, of: "log.jsonl", link: symlink(second), want: append(days(3, 9), second)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			files := dailyLogs(t, tt.closed, tt.names)
			writeFiles(t, folder, files)
			tt.link(t, folder, tt.of)
			files[second] = files[tt.of]
			l := openLog(t, filepath.Join(folder, "log.jsonl"))

			_, err := l.DeleteOld(os.Remove, nil)

			require.NoError(t, err, "expected DeleteOld to succeed")
			require.Equal(t, only(folder, files, append(tt.want, "log.jsonl")...), filesUnder(t, folder), "expected these names to be left")
		})
	}
}

// hardLink returns a func that gives the file of, in folder, the second name.
func hardLink(name string) func(t *testing.T, folder, of string) {
	return func(t *testing.T, folder, of string) {
		t.Helper()
		link(t, folder, map[string]string{name: of}, nil)
	}
}

// symlink returns a func that makes name, in folder, a symlink that leads to of.
func symlink(name string) func(t *testing.T, folder, of string) {
	return func(t *testing.T, folder, of string) {
		t.Helper()
		link(t, folder, nil, map[string]string{name: of})
	}
}

func TestLog_DeleteOld_keeps_what_a_closed_file_of_the_last_8_points_to(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	files := dailyLogs(t, days(1, 9), map[string]pointing{day(5): {apply: rowOf(1)}})
	writeFiles(t, folder, files)
	l := openLog(t, filepath.Join(folder, "log.jsonl"))

	_, err := l.DeleteOld(os.Remove, nil)

	require.NoError(t, err, "expected DeleteOld to succeed")
	require.Equal(t, only(folder, files, append(days(3, 9), day(1), "log.jsonl")...), filesUnder(t, folder), "expected the pointed to file to stay")
	copies := t.TempDir()
	writeFiles(t, copies, map[string]string{day(5): readFile(t, filepath.Join(folder, day(5))), day(1): readFile(t, filepath.Join(folder, day(1)))})
	_, err = log.Open(filepath.Join(copies, day(5)), ignoreDropped)
	require.NoError(t, err, "expected docket to start on copies of the two files")
}

func TestLog_DeleteOld_deletes_at_once_what_an_earlier_new_file_left_and_Open_nothing(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	files := dailyLogs(t, days(1, 10), nil)
	writeFiles(t, folder, files)

	l := openLog(t, filepath.Join(folder, "log.jsonl"))
	opened := filesUnder(t, folder)
	_, err := l.DeleteOld(os.Remove, nil)

	require.Equal(t, only(folder, files, append(days(1, 10), "log.jsonl")...), opened, "expected Open to delete nothing")
	require.NoError(t, err, "expected DeleteOld to succeed")
	require.Equal(t, only(folder, files, append(days(4, 10), "log.jsonl")...), filesUnder(t, folder), "expected every old file deleted in one call")
}

func TestLog_DeleteOld_deletes_only_docket_s_own_closed_files(t *testing.T) {
	t.Parallel()
	const (
		closedNameFolder = "log-2026-02-01.jsonl/kept"
		secondName       = "log-2026-02-02.jsonl"
	)
	folder := t.TempDir()
	files := dailyLogs(t, days(1, 9), nil)
	others := []string{"log-old.jsonl", "log.jsonl.bak", "other-2026-03-01.jsonl", "reports/r1/page.json", closedNameFolder}
	addOthers(files, others)
	writeFiles(t, folder, files)
	require.NoError(t, os.Link(filepath.Join(folder, "log.jsonl"), filepath.Join(folder, secondName)), "setup: link the log")
	files[secondName] = files["log.jsonl"]
	l := openLog(t, filepath.Join(folder, "log.jsonl"))

	_, err := l.DeleteOld(os.Remove, nil)

	require.NoError(t, err, "expected DeleteOld to succeed")
	want := append(append(days(3, 9), others...), secondName, "log.jsonl")
	require.Equal(t, only(folder, files, want...), filesUnder(t, folder), "expected none of the others counted or deleted")
}

func TestLog_DeleteOld_deletes_the_others_when_a_file_cannot_be_deleted_and_that_one_later(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	files := dailyLogs(t, days(1, 10), nil)
	writeFiles(t, folder, files)
	l := openLog(t, filepath.Join(folder, "log.jsonl"))
	failFirstTwo := func(path string) error {
		switch filepath.Base(path) {
		case day(1):
			return errors.New("the first is busy")
		case day(2):
			return errors.New("the second is busy")
		}
		return os.Remove(path)
	}

	_, failed := l.DeleteOld(failFirstTwo, nil)
	afterFailure := filesUnder(t, folder)
	_, err := l.DeleteOld(os.Remove, nil)

	require.ErrorContains(t, failed, day(1), "expected the error to name the first file")
	require.ErrorContains(t, failed, "the first is busy", "expected the error to give the first cause")
	require.ErrorContains(t, failed, day(2), "expected the error to name the second file")
	require.ErrorContains(t, failed, "the second is busy", "expected the error to give the second cause")
	require.Equal(t, only(folder, files, append(days(4, 10), day(1), day(2), "log.jsonl")...), afterFailure, "expected the other old file deleted")
	require.NoError(t, err, "expected the next DeleteOld to succeed")
	require.Equal(t, only(folder, files, append(days(4, 10), "log.jsonl")...), filesUnder(t, folder), "expected the two files deleted by the next call")
}

func TestLog_DeleteOld_deletes_nothing_while_a_first_line_cannot_be_read(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		// unquoted is text of the line that the error must not hold.
		unquoted string
	}{
		{name: "a line that is not JSON", content: "private ask\n", unquoted: "private"},
		{name: "JSON of the wrong shape", content: `{"seq":31337.5}` + "\n", unquoted: "31337.5"},
		{name: "an empty file", content: "", unquoted: "private"},
		{name: "a started line whose data does not decode", content: `{"seq":9,"action":"log.started","data":"private ask"}` + "\n", unquoted: "private"},
		{name: "a started line whose seq is not one past the seq it follows", content: startedLine(31337313373, 7, "[]", "[]") + "\n", unquoted: "31337313373"},
		{name: "another first line whose seq is not 1", content: logLine(31337313373) + "\n", unquoted: "31337313373"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := t.TempDir()
			files := dailyLogs(t, days(1, 9), nil)
			files[day(5)] = tt.content
			writeFiles(t, folder, files)
			before := filesUnder(t, folder)
			l := openLog(t, filepath.Join(folder, "log.jsonl"))

			_, err := l.DeleteOld(os.Remove, nil)

			require.ErrorContains(t, err, day(5), "expected the error to name the file")
			require.NotContains(t, err.Error(), tt.unquoted, "expected the error not to quote the line")
			require.Equal(t, before, filesUnder(t, folder), "expected no file deleted")
		})
	}
}

func TestLog_DeleteOld_deletes_nothing_while_a_closed_file_cannot_be_opened(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	files := dailyLogs(t, days(1, 9), nil)
	delete(files, day(5))
	writeFiles(t, folder, files)
	symlink(day(5))(t, folder, "gone")
	l := openLog(t, filepath.Join(folder, "log.jsonl"))
	var removed []string
	remove := func(path string) error {
		removed = append(removed, path)
		return nil
	}

	_, err := l.DeleteOld(remove, nil)

	require.ErrorContains(t, err, day(5), "expected the error to name the file")
	require.Equal(t, []string(nil), removed, "expected remove not to be called")
}

func TestLog_DeleteOld_has_dropped_a_cut_off_last_line_before_it_deletes(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	path := filepath.Join(folder, "log.jsonl")
	files := dailyLogs(t, days(1, 9), nil)
	whole := files["log.jsonl"]
	files["log.jsonl"] = whole + logLine(21)[:40]
	writeFiles(t, folder, files)
	l := openLog(t, path)
	var atRemove []string
	remove := func(string) error {
		atRemove = append(atRemove, readFile(t, path))
		return nil
	}

	_, err := l.DeleteOld(remove, nil)

	require.NoError(t, err, "expected DeleteOld to succeed")
	require.Equal(t, []string{whole, whole}, atRemove, "expected FILE mended at each call of remove")
}

func TestLog_DeleteOld_deletes_nothing_when_the_current_file_cannot_be_mended(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	path := filepath.Join(folder, "log.jsonl")
	files := dailyLogs(t, days(1, 9), nil)
	whole := files["log.jsonl"]
	files["log.jsonl"] = whole + logLine(21)[:40]
	writeFiles(t, folder, files)
	l := openLog(t, path)
	writeFiles(t, folder, map[string]string{"log.jsonl": whole + logLine(21) + "\n"})
	var removed []string
	remove := func(path string) error {
		removed = append(removed, path)
		return nil
	}

	_, err := l.DeleteOld(remove, nil)

	require.ErrorContains(t, err, "the log changed", "expected DeleteOld to fail as Mend does")
	require.Equal(t, []string(nil), removed, "expected remove not to be called")
}
