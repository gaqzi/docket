// A session file is Claude Code's, and a text in it can be cut in the middle of
// a character: the file is read all the same.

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

// answers is what each read of one sessions folder gives of session s-1.
type answers struct {
	name    string
	folders []string
	runsIn  bool
	held    map[string]bool
	names   sessionfile.Names
	running []sessionfile.Running
}

func TestRead_takes_a_session_file_with_a_character_cut_in_two(t *testing.T) {
	pid := os.Getpid()
	dir := t.TempDir()
	testsetup.WriteFile(t, filepath.Join(dir, strconv.Itoa(pid)+".json"),
		sessionJSON(pid, `"sessionId":"s-1","cwd":"/w/docket","name":"Fix \ud83d"`))

	files, _ := sessionfile.Read(dir)
	runsIn, _ := sessionfile.RunsIn(dir, "s-1", "/w/docket")
	held, _, _ := sessionfile.Held(dir)
	got := answers{
		name: files.NameOf("s-1"), folders: files.Folders(), runsIn: runsIn, held: held,
		names: files.Names(), running: files.Running(),
	}

	require.Equal(t, answers{
		name: "Fix \ufffd", folders: []string{"/w/docket"}, runsIn: true, held: map[string]bool{"s-1": true},
		names:   sessionfile.Names{"s-1": {Text: "Fix \ufffd"}},
		running: []sessionfile.Running{{Session: "s-1", Formerly: []string{}, Name: "Fix \ufffd", Project: "docket"}},
	}, got, "expected the file read, with U+FFFD for the half character")
}
