package log_test

import (
	"os"
	"path/filepath"
	"testing"

	"docket/internal/log"

	"github.com/stretchr/testify/require"
)

// logFolder is a folder that holds an empty file of each name, and returns it.
func logFolder(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o600), "setup: write %s", name)
	}
	return dir
}

func TestClosedFiles_returns_the_closed_files_beside_the_log_by_day_then_number(t *testing.T) {
	t.Parallel()
	dir := logFolder(t,
		"log.jsonl", "log.jsonl.new", "docket-2026-03-07.jsonl",
		"log-2026-03-10-10.jsonl", "log-2026-03-10-2.jsonl", "log-2026-03-10.jsonl",
		"log-2026-03-11.jsonl", "log-2026-03-09.jsonl",
	)
	path := filepath.Join(dir, "log.jsonl")
	// A crash leaves the log under a dated name too.
	require.NoError(t, os.Link(path, filepath.Join(dir, "log-2026-03-12.jsonl")), "setup: link the log")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "log-2026-03-08.jsonl"), 0o700), "setup: make a folder of a closed name")

	got, err := log.ClosedFiles(path)

	require.NoError(t, err, "expected ClosedFiles to read the folder")
	require.Equal(t, []string{
		filepath.Join(dir, "log-2026-03-09.jsonl"),
		filepath.Join(dir, "log-2026-03-10.jsonl"),
		filepath.Join(dir, "log-2026-03-10-2.jsonl"),
		filepath.Join(dir, "log-2026-03-10-10.jsonl"),
		filepath.Join(dir, "log-2026-03-11.jsonl"),
	}, got, "expected the closed files of log.jsonl")
}

// link gives, in folder, each name of hard as a second name of the file it maps
// to, and makes each name of symlinks a symlink that leads to what it maps to.
func link(t *testing.T, folder string, hard, symlinks map[string]string) {
	t.Helper()
	for name, of := range hard {
		require.NoError(t, os.Link(filepath.Join(folder, of), filepath.Join(folder, name)), "setup: link %s as %s", of, name)
	}
	for name, to := range symlinks {
		require.NoError(t, os.Symlink(to, filepath.Join(folder, name)), "setup: make %s lead to %s", name, to)
	}
}

func TestClosedFiles_returns_one_path_for_each_file(t *testing.T) {
	t.Parallel()
	const first, second, third = "log-2026-03-01.jsonl", "log-2026-03-02.jsonl", "log-2026-03-03.jsonl"
	tests := []struct {
		name     string
		files    []string
		hard     map[string]string
		symlinks map[string]string
		want     []string
	}{
		{name: "a hard link is a second name of its file", files: []string{first, third}, hard: map[string]string{second: first}, symlinks: nil, want: []string{first, third}},
		{name: "a symlink is a second name of the file it leads to", files: []string{first}, hard: nil, symlinks: map[string]string{second: first}, want: []string{first}},
		{name: "the first of the names by day is listed, even a symlink", files: []string{second}, hard: nil, symlinks: map[string]string{first: second}, want: []string{first}},
		{name: "a symlink that leads to the log is left out", files: []string{first}, hard: nil, symlinks: map[string]string{second: "log.jsonl"}, want: []string{first}},
		{name: "each symlink that leads nowhere is a file of its own", files: nil, hard: nil, symlinks: map[string]string{first: "gone", second: "gone"}, want: []string{first, second}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			folder := logFolder(t, append([]string{"log.jsonl"}, tt.files...)...)
			link(t, folder, tt.hard, tt.symlinks)

			got, err := log.ClosedFiles(filepath.Join(folder, "log.jsonl"))

			require.NoError(t, err, "expected ClosedFiles to read the folder")
			require.Equal(t, pathsIn(folder, tt.want), got, "expected one path for each closed file")
		})
	}
}

// pathsIn is the path of each name in folder.
func pathsIn(folder string, names []string) []string {
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = filepath.Join(folder, name)
	}
	return paths
}

func TestLog_Before_is_nil_when_the_nearest_older_closed_file_does_not_end_just_before_the_line(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	// The file that held lines 3 and 4 is gone.
	writeFiles(t, folder, map[string]string{
		"log-2026-03-01.jsonl": logLine(1) + "\n" + logLine(2) + "\n",
		"log.jsonl":            startedLine(5, 4, "[]", "[]") + "\n",
	})
	l := openLog(t, filepath.Join(folder, "log.jsonl"))

	got, err := l.Before(5)

	require.NoError(t, err, "expected Before to read the folder")
	require.Nil(t, got, "expected no file to lead up to line 5")
}

func TestClosedFiles_fails_when_it_cannot_look(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// path returns the log to ask about.
		path func(t *testing.T) string
	}{
		{"at the log, which is missing", func(t *testing.T) string {
			t.Helper()
			return filepath.Join(logFolder(t, "log-2026-03-10.jsonl"), "log.jsonl")
		}},
		{"at its folder, which cannot be listed", func(t *testing.T) string {
			t.Helper()
			if os.Geteuid() == 0 {
				t.Skip("root lists every folder")
			}
			dir := logFolder(t, "log.jsonl")
			require.NoError(t, os.Chmod(dir, 0o100), "setup: forbid listing the folder")
			t.Cleanup(func() { require.NoError(t, os.Chmod(dir, 0o700), "cleanup: allow listing the folder") })
			return filepath.Join(dir, "log.jsonl")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := tt.path(t)

			_, err := log.ClosedFiles(path)

			require.Error(t, err, "expected ClosedFiles(%s) to fail", path)
		})
	}
}

func TestLog_Before_fails_when_the_first_line_of_a_closed_file_cannot_be_read(t *testing.T) {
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
			const unread = "log-2026-02-01.jsonl"
			folder := t.TempDir()
			writeFiles(t, folder, map[string]string{
				unread:                 tt.content,
				"log-2026-03-01.jsonl": logLine(1) + "\n" + logLine(2) + "\n",
				"log.jsonl":            startedLine(3, 2, "[]", "[]") + "\n",
			})
			l := openLog(t, filepath.Join(folder, "log.jsonl"))

			_, err := l.Before(3)

			require.ErrorContains(t, err, unread, "expected the error to name the file")
			require.NotContains(t, err.Error(), tt.unquoted, "expected the error not to quote the line")
		})
	}
}

func TestLog_Before_fails_when_a_closed_file_cannot_be_opened(t *testing.T) {
	t.Parallel()
	const unread = "log-2026-02-01.jsonl"
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"log.jsonl": startedLine(3, 2, "[]", "[]") + "\n"})
	link(t, folder, nil, map[string]string{unread: "gone"})
	l := openLog(t, filepath.Join(folder, "log.jsonl"))

	_, err := l.Before(3)

	require.ErrorContains(t, err, unread, "expected the error to name the file")
}
