// Which folder the reads of the sessions folder hand back as unread, and which
// of its files RunsIn reads.

package sessionfile_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"docket/internal/sessionfile"
	"docket/internal/testsetup"

	"github.com/stretchr/testify/require"
)

// sessionsReader is one of the reads that lists the sessions folder.
type sessionsReader struct {
	name string
	read func(sessionsDir string) []*fs.PathError
}

func sessionsReaders() []sessionsReader {
	return []sessionsReader{
		{"Read", func(dir string) []*fs.PathError {
			_, unreadable := sessionfile.Read(dir)
			return unreadable
		}},
		{"ReadNames", func(dir string) []*fs.PathError {
			_, unreadable := sessionfile.ReadNames(dir)
			return unreadable
		}},
		{"SessionRunsIn", func(dir string) []*fs.PathError {
			_, unreadable := sessionfile.RunsIn(dir, "s1", "/x/shop")
			return unreadable
		}},
		{"HeldSessions", func(dir string) []*fs.PathError {
			_, _, unreadable := sessionfile.Held(dir)
			return unreadable
		}},
	}
}

func TestEveryRead_of_the_sessions_folder_hands_it_back_when_it_cannot_list_it(t *testing.T) {
	for _, r := range sessionsReaders() {
		t.Run(r.name, func(t *testing.T) {
			sessions := t.TempDir()
			testsetup.MakeUnreadable(t, sessions)

			got := r.read(sessions)

			require.Equal(t, []testsetup.UnreadFolder{{Path: sessions, Err: syscall.EACCES}}, testsetup.Unread(got), "expected %s to hand back the sessions folder", r.name)
		})
	}
}

func TestEveryRead_of_the_sessions_folder_hands_nothing_back_where_there_is_no_folder(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{"a path that does not exist", "missing"},
		{"a regular file", "file"},
		{"a path under a regular file", "file/sessions"},
	}
	for _, r := range sessionsReaders() {
		for _, c := range cases {
			t.Run(r.name+" of "+c.name, func(t *testing.T) {
				base := t.TempDir()
				testsetup.WriteFile(t, filepath.Join(base, "file"), "x")

				got := r.read(filepath.Join(base, c.path))

				require.Empty(t, got, "expected %s to hand nothing back for %s", r.name, c.name)
			})
		}
	}
}

func TestSessionRunsIn_goes_on_past_a_session_file_it_cannot_read(t *testing.T) {
	sessions := t.TempDir()
	testsetup.WriteFiles(t, sessions, map[string]string{
		"10.json": `{"sessionId":"s0","cwd":"/y"}`,
		"11.json": `{"sessionId":"s1","cwd":"/x/shop"}`,
	})
	testsetup.MakeUnreadable(t, filepath.Join(sessions, "10.json"))

	got, unreadable := sessionfile.RunsIn(sessions, "s1", "/x/shop")

	require.True(t, got, "expected the readable 11.json to be found after the unreadable 10.json")
	require.Empty(t, unreadable, "expected no folder handed back for a file that cannot be read")
}

func TestSessionRunsIn_is_false_for_a_sessions_folder_it_cannot_read(t *testing.T) {
	sessions := t.TempDir()
	testsetup.WriteFile(t, filepath.Join(sessions, "11.json"), `{"sessionId":"s1","cwd":"/x/shop"}`)
	testsetup.MakeUnreadable(t, sessions)

	got, _ := sessionfile.RunsIn(sessions, "s1", "/x/shop")

	require.False(t, got, "expected no session to be found in an unreadable sessions folder")
}

func TestSessionRunsIn_reads_only_a_regular_session_file_of_at_most_64_KiB(t *testing.T) {
	const project = "/x/shop"
	pid := strconv.Itoa(os.Getpid())
	cases := []struct {
		name  string
		setup func(t *testing.T, path string)
		want  bool
	}{
		{"a file of exactly 64 KiB", func(t *testing.T, path string) {
			t.Helper()
			testsetup.WriteFile(t, path, sessionOfSize(pid, project, testsetup.ReadCap))
		}, true},
		{"a file one byte over 64 KiB", func(t *testing.T, path string) {
			t.Helper()
			testsetup.WriteFile(t, path, sessionOfSize(pid, project, testsetup.ReadCap+1))
		}, false},
		{"a symlink to a file that holds", func(t *testing.T, path string) {
			t.Helper()
			target := filepath.Join(t.TempDir(), "session")
			testsetup.WriteFile(t, target, sessionOfSize(pid, project, 200))
			require.NoError(t, os.Symlink(target, path), "setup: link the session file")
		}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions := t.TempDir()
			c.setup(t, filepath.Join(sessions, "11.json"))

			got, _ := sessionfile.RunsIn(sessions, "s-"+pid, project)

			require.Equal(t, c.want, got, "expected SessionRunsIn with %s", c.name)
		})
	}
}

// sessionOfSize is a session file of size bytes for session s-<id> in cwd.
func sessionOfSize(id, cwd string, size int) string {
	head := `{"sessionId":"s-` + id + `","cwd":"` + cwd + `","pad":"`
	return head + strings.Repeat("x", size-len(head)-len(`"}`)) + `"}`
}
