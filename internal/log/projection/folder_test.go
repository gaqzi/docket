package projection_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log/projection"
)

func texts(of ...string) map[string][]byte {
	got := map[string][]byte{}
	for i := 0; i < len(of); i += 2 {
		got[of[i]] = []byte(of[i+1])
	}
	return got
}

func TestFolder_keeps_each_start_as_it_was_until_it_is_dropped(t *testing.T) {
	t.Parallel()
	folder := projection.Beside(filepath.Join(t.TempDir(), "log.jsonl"))
	none, noneErr := folder.Read()
	require.NoError(t, folder.Write("reports", []byte("one\n")), "expected the first text written")
	require.NoError(t, folder.KeepStart(41), "expected the start kept")
	require.NoError(t, folder.Write("reports", []byte("two\n")), "expected the second text written")
	require.NoError(t, folder.Write("answers", []byte("b5\n")), "expected another file written")
	require.NoError(t, folder.KeepStart(60), "expected a second start kept")

	now, err := folder.Read()
	require.NoError(t, err, "expected the files read")
	then, err := folder.ReadStart(41)
	require.NoError(t, err, "expected the start read")
	require.NoError(t, folder.DropStarts([]int{60}), "expected the first start dropped")
	dropped, err := folder.ReadStart(41)
	require.NoError(t, err, "expected no start to be no failure")
	left, err := folder.ReadStart(60)

	require.NoError(t, err, "expected the second start read")
	require.NoError(t, noneErr, "expected no folder to be no failure")
	require.Empty(t, none, "expected no files before the first write")
	require.Equal(t, texts("reports", "two\n", "answers", "b5\n"), now, "expected the last text of each")
	require.Equal(t, texts("reports", "one\n"), then, "expected the start as it was")
	require.Empty(t, dropped, "expected the start gone")
	require.Equal(t, now, left, "expected the start still asked for")
}

func TestFolder_names_each_start_after_its_log(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	folder := projection.Beside(filepath.Join(dir, "docket.jsonl"))
	require.NoError(t, folder.Write("reports", []byte("one\n")), "expected the text written")

	require.NoError(t, folder.KeepStart(41), "expected the start kept")

	require.DirExists(t, filepath.Join(dir, "docket.from-41"), "expected the start named as the closed files are")
}

func TestFolder_neither_reads_nor_drops_a_folder_it_did_not_name(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	others := []string{"log.from-notes", "log.from-+7", "log.from-007"}
	makeFolders(t, dir, others)
	folder := projection.Beside(filepath.Join(dir, "log.jsonl"))

	seqs, err := folder.Starts()
	require.NoError(t, err, "expected the starts listed")
	require.NoError(t, folder.DropStarts(nil), "expected the starts dropped")

	require.Empty(t, seqs, "expected none of them read as a start")
	requireFolders(t, dir, others)
}

func makeFolders(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		require.NoError(t, os.Mkdir(filepath.Join(dir, name), 0o700), "setup: make %s", name)
	}
}

func requireFolders(t *testing.T, dir string, names []string) {
	t.Helper()
	for _, name := range names {
		require.DirExists(t, filepath.Join(dir, name), "expected %s left", name)
	}
}

func TestFolder_only_its_owner_can_read_it(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	folder := projection.Beside(path)

	require.NoError(t, folder.Write("notifications", []byte("key\n")), "expected the text written")
	require.NoError(t, folder.KeepStart(1), "expected the start kept")

	requireMode(t, filepath.Dir(path), "projection", 0o700)
	requireMode(t, filepath.Dir(path), "projection/notifications.json", 0o600)
	requireMode(t, filepath.Dir(path), "log.from-1", 0o700)
	requireMode(t, filepath.Dir(path), "log.from-1/notifications.json", 0o600)
}

func requireMode(t *testing.T, folder, name string, mode os.FileMode) {
	t.Helper()
	info, err := os.Stat(filepath.Join(folder, name))
	require.NoError(t, err, "expected %s to be there", name)
	require.Equal(t, mode, info.Mode().Perm(), "expected %s for its owner alone", name)
}
