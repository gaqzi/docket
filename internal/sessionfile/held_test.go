// Which session ids running processes hold, and whether the session files could
// tell.

package sessionfile_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"docket/internal/sessionfile"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// startOf is the start time of the running process pid, field 22 of its stat.
func startOf(t *testing.T, pid int) string {
	t.Helper()
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	require.NoError(t, err, "setup: read the stat of process %d", pid)
	// Field 2, the command name, may hold spaces and parentheses; field 3
	// follows its last ")".
	fields := strings.Fields(string(stat)[strings.LastIndex(string(stat), ")")+1:])
	require.Greater(t, len(fields), 19, "setup: find field 22 in %q", stat)
	return fields[19]
}

// heldIDs lists the ids of held in order, nil when there is none.
func heldIDs(held map[string]bool) []string {
	return slices.Sorted(maps.Keys(held))
}

func TestHeldSessions_holds_the_ids_of_the_session_files_of_running_processes(t *testing.T) {
	running := strconv.Itoa(os.Getpid()) + ".json"
	start := startOf(t, os.Getpid())
	ended := strconv.Itoa(testsetup.DeadPID(t)) + ".json"
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "the current and former ids of a file with the process's start time",
			files: map[string]string{running: `{"sessionId":"s-now","procStart":"` + start + `",` +
				`"formerNames":[{"sessionId":"s-before"},{"sessionId":"s-first"}]}`},
			want: []string{"s-before", "s-first", "s-now"},
		},
		{
			name:  "the id of a file with no start time",
			files: map[string]string{running: `{"sessionId":"s-now"}`},
			want:  []string{"s-now"},
		},
		{
			name:  "the id of a file whose start time is not a string",
			files: map[string]string{running: `{"sessionId":"s-now","procStart":1}`},
			want:  []string{"s-now"},
		},
		{
			name: "nothing of a file with another start time",
			files: map[string]string{running: `{"sessionId":"s-now","procStart":"` + start + `1",` +
				`"formerNames":[{"sessionId":"s-before"}]}`},
			want: nil,
		},
		{
			name:  "nothing of a file whose start time is the same number in other text",
			files: map[string]string{running: `{"sessionId":"s-now","procStart":"0` + start + `"}`},
			want:  nil,
		},
		{
			name:  "nothing of a file with another start time and no session id",
			files: map[string]string{running: `{"procStart":"` + start + `1"}`},
			want:  nil,
		},
		{
			name:  "nothing of the file of an ended process",
			files: map[string]string{ended: `{"sessionId":"s-gone"}`},
			want:  nil,
		},
		{
			name:  "nothing of a file of an ended process that is not JSON",
			files: map[string]string{ended: `{"sessionId":`},
			want:  nil,
		},
		{
			name:  "nothing of an empty folder",
			files: map[string]string{},
			want:  nil,
		},
		{
			name:  "nothing of a file that does not end in .json",
			files: map[string]string{"notes.txt": `{"sessionId":"s-note"}`},
			want:  nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions := t.TempDir()
			testsetup.WriteFiles(t, sessions, c.files)

			held, told, _ := sessionfile.Held(sessions)

			require.True(t, told, "expected the files to tell, given %s", c.name)
			require.Equal(t, c.want, heldIDs(held), "expected HeldSessions to hold %s", c.name)
		})
	}
}

func TestHeldSessions_cannot_tell_from_a_file_it_cannot_take_a_session_id_from(t *testing.T) {
	running := strconv.Itoa(os.Getpid()) + ".json"
	cases := []struct {
		name  string
		files map[string]string
	}{
		{
			name:  "a file of a running process that is not JSON",
			files: map[string]string{running: `{"sessionId":`},
		},
		{
			name:  "a file of a running process with no session id",
			files: map[string]string{running: `{"formerNames":[{"sessionId":"s-before"}]}`},
		},
		{
			name:  "a .json file whose name is not a number",
			files: map[string]string{"notes.json": `{"sessionId":"s-note"}`},
		},
		{
			name: "a .json file named 0, beside one that holds a session",
			files: map[string]string{
				"0.json": `{"sessionId":"s-zero"}`,
				running:  `{"sessionId":"s-now"}`,
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions := t.TempDir()
			testsetup.WriteFiles(t, sessions, c.files)

			_, told, _ := sessionfile.Held(sessions)

			require.False(t, told, "expected HeldSessions not to tell, given %s", c.name)
		})
	}
}

func TestHeldSessions_cannot_tell_when_the_file_of_a_running_process_cannot_be_read(t *testing.T) {
	sessions := t.TempDir()
	testsetup.SessionFile(t, sessions, os.Getpid(), `{"sessionId":"s-now"}`)
	testsetup.MakeUnreadable(t, filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json"))

	_, told, unreadable := sessionfile.Held(sessions)

	require.False(t, told, "expected HeldSessions not to tell")
	require.Empty(t, unreadable, "expected no folder handed back for a file that cannot be read")
}

func TestHeldSessions_ignores_the_file_of_an_ended_process_that_cannot_be_read(t *testing.T) {
	sessions, pid := t.TempDir(), testsetup.DeadPID(t)
	testsetup.SessionFile(t, sessions, pid, `{"sessionId":"s-gone"}`)
	testsetup.MakeUnreadable(t, filepath.Join(sessions, strconv.Itoa(pid)+".json"))

	held, told, _ := sessionfile.Held(sessions)

	require.True(t, told, "expected the files to tell")
	require.Empty(t, held, "expected nothing held")
}

func TestHeldSessions_cannot_tell_from_a_folder_that_does_not_exist(t *testing.T) {
	sessions := filepath.Join(t.TempDir(), "sessions")

	_, told, _ := sessionfile.Held(sessions)

	require.False(t, told, "expected HeldSessions not to tell")
}

func TestHeldSessions_cannot_tell_from_a_folder_it_cannot_read(t *testing.T) {
	sessions := t.TempDir()
	testsetup.MakeUnreadable(t, sessions)

	_, told, _ := sessionfile.Held(sessions)

	require.False(t, told, "expected HeldSessions not to tell")
}

func FuzzHeldSessions_reads_any_content_of_a_running_processs_file_without_panicking(f *testing.F) {
	f.Add(`{"sessionId":"s-now","procStart":"8488684","formerNames":[{"sessionId":"s-before"}]}`)
	f.Add(`{"sessionId":null,"procStart":{},"formerNames":[null]}`)
	f.Add(`null`)
	f.Add(``)

	f.Fuzz(func(t *testing.T, body string) {
		sessions := t.TempDir()
		testsetup.SessionFile(t, sessions, os.Getpid(), body)

		sessionfile.Held(sessions)
	})
}
