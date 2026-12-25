package log_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	_ "time/tzdata"

	"docket/internal/log"

	"github.com/stretchr/testify/require"
)

func TestDayPassed_holds_once_now_is_on_a_later_date_in_the_zone(t *testing.T) {
	t.Parallel()
	ahead := time.FixedZone("", 2*60*60)
	// Its clocks skip from 02:00 to 03:00 on 2026-03-29.
	stockholm, err := time.LoadLocation("Europe/Stockholm")
	require.NoError(t, err, "setup: load the zone")
	at := func(month time.Month, day, hour, minute, second int) time.Time {
		return time.Date(2026, month, day, hour, minute, second, 0, time.UTC)
	}
	cases := []struct {
		name  string
		first time.Time
		now   time.Time
		zone  *time.Location
		want  bool
	}{
		{"the last second of the first line's day", at(3, 10, 8, 0, 0), at(3, 10, 21, 59, 59), ahead, false},
		{"midnight after it", at(3, 10, 8, 0, 0), at(3, 10, 22, 0, 0), ahead, true},
		{"the last second of a day begun at midnight", at(3, 10, 22, 0, 0), at(3, 11, 21, 59, 59), ahead, false},
		{"days later", at(3, 10, 8, 0, 0), at(3, 14, 9, 0, 0), ahead, true},
		{"00:10 on the day the clocks change, after 23:30 the day before", at(3, 28, 22, 30, 0), at(3, 28, 23, 10, 0), stockholm, true},
		{"23:50 on the day the clocks change, after 00:10 that day", at(3, 28, 23, 10, 0), at(3, 29, 21, 50, 0), stockholm, false},
		{"a now on a date before the first line's", at(3, 11, 8, 0, 0), at(3, 10, 8, 0, 0), ahead, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := log.DayPassed(c.first, c.now, c.zone)

			require.Equal(t, c.want, got, "expected DayPassed(%s, %s)", c.first, c.now)
		})
	}
}

// The closed names of a file whose first line is logLine(1), and of the file
// that follows it at newAt.
const (
	firstClosed  = "log-2026-12-17.jsonl"
	secondClosed = "log-2026-12-18.jsonl"
)

// newAt is when the new file is started, 09:00 UTC.
var newAt = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC).In(time.FixedZone("", 2*60*60))

// The lines of the file that follows threeLines, started with afterThree and
// oneEntry at newAt.
const (
	newFirst = `{"seq":4,"at":"2026-12-18T09:00:00Z","session":"","action":"log.started","data":{"closed":"log-2026-12-17.jsonl","seq":3,"card":"c2","apply":[{"file":"log-2026-12-17.jsonl","seqs":[1,3]}],"repeats":[{"file":"log-2026-12-17.jsonl","seqs":[2]}]}}` + "\n"
	newEntry = `{"seq":5,"at":"2026-12-18T09:00:00Z","session":"","action":"notifications.off","data":{"endpoint":"a"}}` + "\n"
	newLines = newFirst + newEntry
)

func afterThree() log.Started {
	return log.Started{Closed: firstClosed, Seq: 3, Card: "c2",
		Apply:   []log.Rows{{File: firstClosed, Seqs: []int{1, 3}}},
		Repeats: []log.Rows{{File: firstClosed, Seqs: []int{2}}},
	}
}

func oneEntry() []log.Entry {
	return []log.Entry{{Session: "", Action: "notifications.off", Data: map[string]string{"endpoint": "a"}}}
}

func openLog(t *testing.T, path string) *log.Log {
	t.Helper()
	l, err := log.Open(path, ignoreDropped)
	require.NoError(t, err, "expected the log to open")
	return l
}

// startNew closes the file of l under started.Closed, and goes on in a file of
// started and entries.
func startNew(t *testing.T, l *log.Log, started log.Started, entries []log.Entry) log.Next {
	t.Helper()
	next, err := l.Next(newAt, started, entries)
	require.NoError(t, err, "expected Next to build the new file")
	require.NoError(t, l.Start(next), "expected Start to succeed")
	return next
}

// appendedText appends a line to l and returns it with the text it takes in the
// file.
func appendedText(t *testing.T, l *log.Log) (log.Line, string) {
	t.Helper()
	line, err := l.Append("s1", "batch.claimed", map[string]string{"batch": "b9"})
	require.NoError(t, err, "expected Append to succeed")
	text, err := json.Marshal(line)
	require.NoError(t, err, "expected the line to encode")
	return line, string(text) + "\n"
}

func requireOwnerOnly(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err, "expected %s to be there", path)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "expected %s readable by the owner only", path)
}

// chmod sets the mode of the folder, and restores it when the test ends.
func chmod(t *testing.T, folder string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.Chmod(folder, mode), "setup: change the mode of the folder")
	t.Cleanup(func() { require.NoError(t, os.Chmod(folder, 0o700), "expected the folder's mode restored") })
}

// takeNames writes another file under each name, beside the file at path.
func takeNames(t *testing.T, path string, names ...string) {
	t.Helper()
	for _, taken := range names {
		writeFiles(t, filepath.Dir(path), map[string]string{taken: "another file\n"})
	}
}

// leaveNewFile leaves content in the new file of the file at path.
func leaveNewFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path+".new", []byte(content), 0o644), "setup: leave a new file")
}

func TestLog_First_returns_the_file_s_first_line_when_it_has_one(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		content string
		want    log.Line
		wantOK  bool
	}{
		{"a file with lines", threeLines, namedRow("", 1).Line, true},
		{"an empty file", "", log.Line{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := openLog(t, writeLogFile(t, c.content))

			got, ok := l.First()

			require.Equal(t, c.wantOK, ok, "expected First to tell whether there is a line")
			require.Equal(t, c.want, got, "expected the first line")
		})
	}
}

func TestLog_ClosedName_returns_the_free_name_for_the_first_line_s_day(t *testing.T) {
	t.Parallel()
	linked := func(t *testing.T, path string) {
		t.Helper()
		require.NoError(t, os.Link(path, filepath.Join(filepath.Dir(path), firstClosed)), "setup: link the file")
	}
	cases := []struct {
		name   string
		zone   *time.Location
		beside func(*testing.T, string)
		want   string
	}{
		{"no name taken", time.UTC, func(t *testing.T, path string) {
			t.Helper()
			takeNames(t, path)
		}, firstClosed},
		{"the day in the zone, not in UTC", time.FixedZone("", 14*60*60), func(t *testing.T, path string) {
			t.Helper()
			takeNames(t, path)
		}, secondClosed},
		{"the dated name taken", time.UTC, func(t *testing.T, path string) {
			t.Helper()
			takeNames(t, path, firstClosed)
		}, "log-2026-12-17-2.jsonl"},
		{"the first numbered name taken too", time.UTC, func(t *testing.T, path string) {
			t.Helper()
			takeNames(t, path, firstClosed, "log-2026-12-17-2.jsonl")
		}, "log-2026-12-17-3.jsonl"},
		{"the dated name the file itself, a crash's leftover", time.UTC, linked, firstClosed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeLogFile(t, threeLines)
			c.beside(t, path)
			l := openLog(t, path)

			got, err := l.ClosedName(c.zone)

			require.NoError(t, err, "expected ClosedName to find a name")
			require.Equal(t, c.want, got, "expected the free name")
		})
	}
}

func TestLog_ClosedName_fails_when_there_is_no_name_to_give(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		log  func(*testing.T) *log.Log
	}{
		{"a Log made by New, which has no path", func(t *testing.T) *log.Log {
			t.Helper()
			l, _, _ := openOn(t, threeLines, ignoreDropped)
			return l
		}},
		{"a file with no line", func(t *testing.T) *log.Log {
			t.Helper()
			return openLog(t, logPath(t))
		}},
		{"a folder that cannot be looked at", func(t *testing.T) *log.Log {
			t.Helper()
			path := writeLogFile(t, threeLines)
			l := openLog(t, path)
			chmod(t, filepath.Dir(path), 0)
			return l
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := c.log(t)

			_, err := l.ClosedName(time.UTC)

			require.Error(t, err, "expected ClosedName to fail")
		})
	}
}

func TestLog_Next_gives_the_new_file_its_lines_and_named_rows_and_writes_nothing(t *testing.T) {
	t.Parallel()
	path := writeLogFile(t, threeLines)
	l := openLog(t, path)
	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

	next, err := l.Next(newAt, afterThree(), oneEntry())

	require.NoError(t, err, "expected Next to build the new file")
	require.Equal(t, []log.Row{namedRow(firstClosed, 1), namedRow(firstClosed, 3)}, next.Apply, "expected the rows to apply")
	require.Equal(t, []log.Row{namedRow(firstClosed, 2)}, next.Repeats, "expected the rows of repeats")
	require.Equal(t, []log.Line{
		{Seq: 4, At: at, Session: "", Action: "log.started", Data: json.RawMessage(`{"closed":"log-2026-12-17.jsonl","seq":3,"card":"c2","apply":[{"file":"log-2026-12-17.jsonl","seqs":[1,3]}],"repeats":[{"file":"log-2026-12-17.jsonl","seqs":[2]}]}`)},
		{Seq: 5, At: at, Session: "", Action: "notifications.off", Data: json.RawMessage(`{"endpoint":"a"}`)},
	}, next.Lines, "expected the first line and the entries, with the seqs that run on")
	require.Equal(t, map[string]string{path: threeLines}, filesUnder(t, filepath.Dir(path)), "expected nothing written")
}

func TestLog_Next_refuses_a_row_that_neither_the_file_holds_nor_its_first_line_names_to_apply(t *testing.T) {
	t.Parallel()
	const older = "log-2026-12-16.jsonl"
	cases := []struct {
		name string
		rows log.Rows
	}{
		{"a seq the file does not hold", log.Rows{File: firstClosed, Seqs: []int{9}}},
		{"a file it does not name", log.Rows{File: "log-2026-12-15.jsonl", Seqs: []int{1}}},
		{"a row its first line names for repeats only", log.Rows{File: older, Seqs: []int{2}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			folder := t.TempDir()
			writeFiles(t, folder, map[string]string{
				older:       logLines(1, 2),
				"log.jsonl": startedLine(3, 2, `[{"file":"`+older+`","seqs":[1]}]`, `[{"file":"`+older+`","seqs":[2]}]`) + "\n",
			})
			l := openLog(t, filepath.Join(folder, "log.jsonl"))

			_, err := l.Next(newAt, log.Started{Closed: firstClosed, Seq: 3, Apply: []log.Rows{c.rows}}, nil)

			require.Error(t, err, "expected Next to refuse the row")
		})
	}
}

func TestLog_Start_closes_the_file_as_it_was_and_goes_on_in_the_new_one(t *testing.T) {
	t.Parallel()
	path := writeLogFile(t, threeLines)
	folder := filepath.Dir(path)
	l := openLog(t, path)

	next := startNew(t, l, afterThree(), oneEntry())

	require.Equal(t, map[string]string{path: newLines, filepath.Join(folder, firstClosed): threeLines}, filesUnder(t, folder),
		"expected the old lines under the closed name, the new ones under FILE and no other file")
	requireOwnerOnly(t, path)
	requireOwnerOnly(t, filepath.Join(folder, firstClosed))
	apply, repeats := l.Named()
	require.Equal(t, next.Lines, l.Lines(), "expected the Log to hold the new file's lines")
	require.Equal(t, next.Apply, apply, "expected the Log to hold the rows to apply")
	require.Equal(t, next.Repeats, repeats, "expected the Log to hold the rows of repeats")
	first, ok := l.First()
	require.True(t, ok, "expected a first line")
	require.Equal(t, next.Lines[0], first, "expected the new file's first line")
}

func TestLog_Append_after_Start_writes_to_the_new_file_and_a_reopened_log_reads_the_same(t *testing.T) {
	t.Parallel()
	path := writeLogFile(t, threeLines)
	folder := filepath.Dir(path)
	l := openLog(t, path)
	startNew(t, l, afterThree(), oneEntry())

	line, text := appendedText(t, l)
	reopened := openLog(t, path)

	require.Equal(t, 6, line.Seq, "expected the seq to run on")
	require.Equal(t, map[string]string{path: newLines + text, filepath.Join(folder, firstClosed): threeLines}, filesUnder(t, folder),
		"expected the line in FILE and the closed file unchanged")
	apply, repeats := l.Named()
	reApply, reRepeats := reopened.Named()
	require.Equal(t, l.Lines(), reopened.Lines(), "expected the same lines from a reopened log")
	require.Equal(t, apply, reApply, "expected the same rows to apply from a reopened log")
	require.Equal(t, repeats, reRepeats, "expected the same rows of repeats from a reopened log")
}

func TestLog_Start_a_second_time_names_rows_of_both_older_files(t *testing.T) {
	t.Parallel()
	path := writeLogFile(t, threeLines)
	folder := filepath.Dir(path)
	l := openLog(t, path)
	startNew(t, l, afterThree(), oneEntry())
	line, text := appendedText(t, l)
	second := log.Started{Closed: secondClosed, Seq: 6,
		Apply: []log.Rows{{File: firstClosed, Seqs: []int{1}}, {File: secondClosed, Seqs: []int{6}}},
	}

	name, err := l.ClosedName(time.UTC)
	require.NoError(t, err, "expected ClosedName to find a name")
	startNew(t, l, second, nil)
	apply, _ := l.Named()
	reApply, _ := openLog(t, path).Named()

	want := []log.Row{namedRow(firstClosed, 1), {File: secondClosed, Line: line}}
	require.Equal(t, secondClosed, name, "expected the name for the new first line's day")
	require.Equal(t, want, apply, "expected the running Log to hold the rows of both files")
	require.Equal(t, want, reApply, "expected a reopened log to read the rows of both files")
	require.Equal(t, newLines+text, readFile(t, filepath.Join(folder, secondClosed)), "expected the second file closed as it was")
	require.Equal(t, threeLines, readFile(t, filepath.Join(folder, firstClosed)), "expected the first closed file unchanged")
}

func TestLog_Start_mends_the_file_before_it_closes_it(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		content string
		dropped []droppedCall
	}{
		{"a cut-off last line is dropped", threeLines + cutOff, []droppedCall{{line: 4, size: 40}}},
		{"a last line that lacks its newline gets it", unterminated, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeLogFile(t, c.content)
			folder := filepath.Dir(path)
			var dropped []droppedCall
			l, err := log.Open(path, recordDropped(&dropped))
			require.NoError(t, err, "setup: open the log")

			startNew(t, l, afterThree(), oneEntry())
			_, text := appendedText(t, l)

			require.Equal(t, c.dropped, dropped, "expected these dropped lines")
			require.Equal(t, map[string]string{path: newLines + text, filepath.Join(folder, firstClosed): threeLines}, filesUnder(t, folder),
				"expected a closed file of whole lines")
		})
	}
}

func TestLog_Start_that_fails_leaves_the_files_as_they_were_and_the_log_goes_on(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		prevent func(*testing.T, string)
	}{
		{"a folder that refuses new files", func(t *testing.T, folder string) {
			t.Helper()
			chmod(t, folder, 0o500)
		}},
		{"a closed name taken by another file, which is not replaced", func(t *testing.T, folder string) {
			t.Helper()
			writeFiles(t, folder, map[string]string{firstClosed: "another file\n"})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeLogFile(t, threeLines)
			folder := filepath.Dir(path)
			l := openLog(t, path)
			next, err := l.Next(newAt, afterThree(), oneEntry())
			require.NoError(t, err, "setup: build the new file")
			c.prevent(t, folder)
			before := filesUnder(t, folder)

			err = l.Start(next)
			after := filesUnder(t, folder)
			line, text := appendedText(t, l)

			require.Error(t, err, "expected Start to fail")
			require.Equal(t, before, after, "expected no file changed or left behind")
			require.Equal(t, 4, line.Seq, "expected the Log to go on in the current file")
			require.Equal(t, threeLines+text, readFile(t, path), "expected the line after the old ones")
		})
	}
}

// Each case leaves the folder as a crash at one point of Start would.
func TestLog_Start_after_a_crash_loses_and_doubles_no_line(t *testing.T) {
	t.Parallel()
	whole := startedLine(4, 3, "[]", "[]") + "\n"
	cases := []struct {
		name  string
		crash func(*testing.T, string)
	}{
		{"with the new file half written", func(t *testing.T, path string) {
			t.Helper()
			leaveNewFile(t, path, whole[:40])
		}},
		{"with the new file whole and FILE still the old one", func(t *testing.T, path string) {
			t.Helper()
			leaveNewFile(t, path, whole)
		}},
		{"with the old lines under both FILE and the closed name", func(t *testing.T, path string) {
			t.Helper()
			leaveNewFile(t, path, whole)
			require.NoError(t, os.Link(path, filepath.Join(filepath.Dir(path), firstClosed)), "setup: link the file")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeLogFile(t, threeLines)
			folder := filepath.Dir(path)
			c.crash(t, path)
			l := openLog(t, path)

			name, err := l.ClosedName(time.UTC)
			require.NoError(t, err, "expected ClosedName to find a name")
			startNew(t, l, afterThree(), oneEntry())
			_, text := appendedText(t, l)

			require.Equal(t, firstClosed, name, "expected no numbered name")
			require.Equal(t, map[string]string{path: newLines + text, filepath.Join(folder, firstClosed): threeLines}, filesUnder(t, folder),
				"expected every old line once, in the closed file")
			requireOwnerOnly(t, path)
		})
	}
}

func TestLog_Append_after_a_crash_with_the_new_file_in_place_follows_its_first_lines(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"log.jsonl": newLines, firstClosed: threeLines})
	path := filepath.Join(folder, "log.jsonl")
	l := openLog(t, path)

	line, text := appendedText(t, l)

	require.Equal(t, 6, line.Seq, "expected the seq after the new file's first lines")
	require.Equal(t, map[string]string{path: newLines + text, filepath.Join(folder, firstClosed): threeLines}, filesUnder(t, folder),
		"expected the line in FILE and no other file")
}
