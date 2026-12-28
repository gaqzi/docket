// The running sessions Files.Running lists, one line for each session whose process
// runs.

package sessionfile_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"docket/internal/sessionfile"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// sessionJSON is a session file of the process pid, with the further fields.
func sessionJSON(pid int, fields string) string {
	return `{"pid":` + strconv.Itoa(pid) + `,` + fields + `}`
}

// runningOf writes each of files into a sessions folder, read in the order
// given, and returns the running sessions its files give.
func runningOf(t *testing.T, files ...string) []sessionfile.Running {
	t.Helper()
	sessions := t.TempDir()
	for i, text := range files {
		testsetup.WriteFile(t, filepath.Join(sessions, strconv.Itoa(i)+".json"), text)
	}
	read, _ := sessionfile.Read(sessions)
	return read.Running()
}

func TestScanLocated_lists_a_running_session_with_what_its_file_says(t *testing.T) {
	pid := os.Getpid()
	start := startOf(t, pid)
	cases := []struct {
		name string
		file string
		want sessionfile.Running
	}{
		{
			name: "a waiting session says what it waits for",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","name":"Docket main","status":"waiting","waitingFor":"permission prompt"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Name: "Docket main", Project: "docket", Status: "waiting", WaitingFor: "permission prompt"},
		},
		{
			name: "a status docket does not know is passed as written",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","status":"shell"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket", Status: "shell"},
		},
		{
			name: "a blank name is no name, and a file may give no status",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","name":"  "`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
		{
			name: "a worktree belongs to the repository above it",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket/.claude/worktrees/x"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
		{
			name: "a folder inside a worktree belongs to the repository above it",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket/.claude/worktrees/x/web"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
		{
			name: "a process of another user runs",
			file: sessionJSON(1, `"sessionId":"s-1","cwd":"/w/docket"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
		{
			name: "a file with no start time counts as running",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
		{
			name: "a file whose start time is not a string counts as running",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","procStart":1`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
		{
			name: "a file with the process's start time is of a running session",
			file: sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","procStart":"`+start+`"`),
			want: sessionfile.Running{Session: "s-1", Formerly: []string{}, Project: "docket"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runningOf(t, c.file)

			require.Equal(t, []sessionfile.Running{c.want}, got, "expected the session's line")
		})
	}
}

func TestScanLocated_gives_no_line_to_a_file_of_no_running_session_and_lists_the_rest(t *testing.T) {
	pid, dead := os.Getpid(), testsetup.DeadPID(t)
	const rest = `"sessionId":"s-bad","cwd":"/w/bad"`
	start := startOf(t, pid)
	cases := []struct {
		name string
		file string
	}{
		{"its process has ended", sessionJSON(dead, rest)},
		{"its pid now runs a process with another start time", sessionJSON(pid, rest+`,"procStart":"`+start+`1"`)},
		{"it names no pid", `{` + rest + `}`},
		{"its pid is 0", sessionJSON(0, rest)},
		{"its pid is negative", sessionJSON(-1, rest)},
		{"it has no sessionId", sessionJSON(pid, `"cwd":"/w/bad"`)},
		{"it has no cwd", sessionJSON(pid, `"sessionId":"s-bad"`)},
		{"it is not JSON", `{`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runningOf(t, c.file, sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket"`))

			want := []sessionfile.Running{{Session: "s-1", Formerly: []string{}, Project: "docket"}}
			require.Equal(t, want, got, "expected only the line of the other file")
		})
	}
}

func TestScanLocated_gives_two_files_of_one_session_one_line_from_the_later_status(t *testing.T) {
	pid, parent, dead := os.Getpid(), os.Getppid(), testsetup.DeadPID(t)
	file := func(pid int, name string, updatedMillis int) string {
		return sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","name":"`+name+`","statusUpdatedAt":`+strconv.Itoa(updatedMillis))
	}
	cases := []struct {
		name  string
		files []string
	}{
		{"the later file is read first", []string{file(pid, "Kept", 200), file(parent, "Other", 100)}},
		{"the later file is read last", []string{file(pid, "Other", 100), file(parent, "Kept", 200)}},
		{"a later file whose process has ended does not count", []string{file(pid, "Kept", 100), file(dead, "Other", 200)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runningOf(t, c.files...)

			want := []sessionfile.Running{{Session: "s-1", Formerly: []string{}, Name: "Kept", Project: "docket"}}
			require.Equal(t, want, got, "expected one line, from the later file")
		})
	}
}

func TestScanLocated_lists_each_former_id_under_one_line_and_orders_lines_by_session(t *testing.T) {
	pid, parent, dead := os.Getpid(), os.Getppid(), testsetup.DeadPID(t)
	file := func(pid int, id, formerNames string) string {
		return sessionJSON(pid, `"sessionId":"`+id+`","cwd":"/w/docket","formerNames":[`+formerNames+`]`)
	}
	line := func(id string, formerly ...string) sessionfile.Running {
		return sessionfile.Running{Session: id, Formerly: append([]string{}, formerly...), Project: "docket"}
	}
	cases := []struct {
		name  string
		files []string
		want  []sessionfile.Running
	}{
		{
			name:  "former ids are sorted, without the empty id and the line's own",
			files: []string{file(pid, "s-1", `{"sessionId":"s-c"},{"sessionId":""},{"sessionId":"s-1"},{"sessionId":"s-a"}`)},
			want:  []sessionfile.Running{line("s-1", "s-a", "s-c")},
		},
		{
			name: "a former id that is a running file's session id is in no formerly",
			files: []string{
				file(pid, "s-2", ""),
				file(parent, "s-1", `{"sessionId":"s-0"},{"sessionId":"s-2"}`),
			},
			want: []sessionfile.Running{line("s-1", "s-0"), line("s-2")},
		},
		{
			name: "a file whose process has ended takes no former id",
			files: []string{
				file(pid, "s-1", `{"sessionId":"s-0","until":100}`),
				file(dead, "s-0", `{"sessionId":"s-0","until":200}`),
			},
			want: []sessionfile.Running{line("s-1", "s-0")},
		},
		{
			name: "a shared former id goes to the latest until, read first",
			files: []string{
				file(pid, "s-2", `{"sessionId":"s-0","until":200}`),
				file(parent, "s-1", `{"sessionId":"s-0","until":100}`),
			},
			want: []sessionfile.Running{line("s-1"), line("s-2", "s-0")},
		},
		{
			name: "a shared former id goes to the latest until, read last",
			files: []string{
				file(pid, "s-2", `{"sessionId":"s-0","until":100}`),
				file(parent, "s-1", `{"sessionId":"s-0","until":200}`),
			},
			want: []sessionfile.Running{line("s-1", "s-0"), line("s-2")},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runningOf(t, c.files...)

			require.Equal(t, c.want, got, "expected the lines with their former ids")
		})
	}
}
