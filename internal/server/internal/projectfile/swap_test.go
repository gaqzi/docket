// The swaps between a look and an open that a Reader must not answer with
// another file's text. Each double embeds OS, is named for the call it swaps at
// and makes its swap once, around that call for one name.

package projectfile_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server/internal/projectfile"
)

// swapBeforeLstat swaps before the first Lstat of name.
type swapBeforeLstat struct {
	projectfile.OS

	name string
	swap func()
	once *sync.Once
}

func (s swapBeforeLstat) Lstat(dir *os.Root, name string) (fs.FileInfo, error) {
	if name == s.name {
		s.once.Do(s.swap)
	}
	return s.OS.Lstat(dir, name)
}

// swapBeforeOpenRoot swaps before the OpenRoot of the folder named folder.
type swapBeforeOpenRoot struct {
	projectfile.OS

	folder string
	swap   func()
}

func (s swapBeforeOpenRoot) OpenRoot(dir *os.Root, name string) (*os.Root, error) {
	if name == s.folder+"/." {
		s.swap()
	}
	return s.OS.OpenRoot(dir, name)
}

// swapAfterStatFolder swaps after the StatFolder of the folder named folder
// returns.
type swapAfterStatFolder struct {
	projectfile.OS

	folder string
	swap   func()
}

func (s swapAfterStatFolder) StatFolder(dir *os.Root) (fs.FileInfo, error) {
	info, err := s.OS.StatFolder(dir)
	if filepath.Base(filepath.Clean(dir.Name())) == s.folder {
		s.swap()
	}
	return info, err
}

// swapBeforeOpenFile swaps before the OpenFile of name.
type swapBeforeOpenFile struct {
	projectfile.OS

	name string
	swap func()
}

func (s swapBeforeOpenFile) OpenFile(dir *os.Root, name string, flag int, perm fs.FileMode) (*os.File, error) {
	if name == s.name {
		s.swap()
	}
	return s.OS.OpenFile(dir, name, flag, perm)
}

// swapAfterFileStat swaps after the Stat of the opened file returns.
type swapAfterFileStat struct {
	projectfile.OS

	swap func()
}

func (s swapAfterFileStat) Stat(file *os.File) (fs.FileInfo, error) {
	info, err := s.OS.Stat(file)
	s.swap()
	return info, err
}

// report fails the test with the error of a swap, which may run off the test's
// goroutine.
func report(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("expected the swap to be made: %v", err)
	}
}

// swapFolderForLink moves the folder at rel of the project aside and puts a
// link to target in its place.
func swapFolderForLink(t *testing.T, project, rel, target string) func() {
	t.Helper()
	return func() {
		t.Helper()
		dir := filepath.Join(project, rel)
		if err := os.Rename(dir, dir+".aside"); err != nil {
			report(t, err)
			return
		}
		report(t, os.Symlink(target, dir))
	}
}

// requireLink checks that a swap put a link to target at path.
func requireLink(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	require.NoError(t, err, "expected the swap to have made %s a link", path)
	require.Equal(t, target, got, "expected the swap to have linked %s to its target", path)
}

// swapFileForLink puts a link to target in the place of the file at rel.
func swapFileForLink(t *testing.T, project, rel, target string) func() {
	t.Helper()
	return func() {
		t.Helper()
		path := filepath.Join(project, rel)
		if err := os.Remove(path); err != nil {
			report(t, err)
			return
		}
		report(t, os.Symlink(target, path))
	}
}

func appendText(path, text string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.WriteString(text)
	return errors.Join(err, file.Close())
}

// freePipe opens the pipe for both ends, which frees a read that opened it. A
// path that cannot be opened so holds no read back.
func freePipe(t *testing.T, pipe string) {
	t.Helper()
	w, err := os.OpenFile(pipe, os.O_RDWR, 0)
	if err != nil {
		return
	}
	require.NoError(t, w.Close(), "expected the pipe to close")
}

// readWithin is read on a goroutine of its own: when no answer comes within d
// it frees the pipe, so that the read can end, and fails the test at once.
func readWithin(t *testing.T, d time.Duration, reader *projectfile.Reader, project, asked, pipe string) projectfile.Answer {
	t.Helper()
	plan, refusal := projectfile.PlanPath(project, asked)
	require.Nil(t, refusal, "expected %s to be planned", asked)
	ctx := t.Context()
	var reads sync.WaitGroup
	var got projectfile.Answer
	var err error
	done := make(chan struct{})
	reads.Go(func() {
		defer close(done)
		got, err = reader.Read(ctx, plan, project, asked)
	})
	select {
	case <-done:
	case <-time.After(d):
		freePipe(t, pipe)
		require.FailNow(t, "expected an answer within "+d.String()+", got none")
	}
	reads.Wait()
	require.NoError(t, err, "expected %s to be answered", asked)
	return got
}

func TestReader_Read_a_folder_swapped_for_a_link_to_the_git_folder_between_the_look_at_its_folder_and_the_look_at_it_does_not_show_its_file(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, "tmp/a/config", "plain")
	require.NoError(t, appendText(filepath.Join(shop, ".git/config"), "\n# token-10\n"), "expected .git/config to be written")
	files := swapBeforeLstat{name: "config", swap: swapFolderForLink(t, shop, "tmp/a", "../.git"), once: &sync.Once{}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/a/config")

	require.Equal(t, shownText("plain"), got, "expected the file of the folder held and nothing of .git/config")
	requireLink(t, filepath.Join(shop, "tmp/a"), "../.git")
}

func TestReader_Read_a_folder_swapped_for_a_link_to_a_hidden_folder_of_tmp_between_the_look_at_its_folder_and_the_look_at_it_does_not_show_its_file(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/lookswap/out.txt", "plain")
	put(t, shop, "tmp/.hidden/out.txt", "KEY=secret-11")
	files := swapBeforeLstat{name: "out.txt", swap: swapFolderForLink(t, shop, "tmp/lookswap", ".hidden"), once: &sync.Once{}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/lookswap/out.txt")

	require.Equal(t, shownText("plain"), got, "expected the file of the folder held and nothing of the hidden folder")
	requireLink(t, filepath.Join(shop, "tmp/lookswap"), ".hidden")
}

func TestReader_Read_a_folder_of_a_tracked_file_swapped_for_a_link_to_an_ignored_folder_between_the_look_at_its_folder_and_the_look_at_it_does_not_show_its_file(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, ".gitignore", "config/\n")
	put(t, shop, "config/out.txt", "KEY=secret-12")
	put(t, shop, "dir/out.txt", "plain")
	gitIn(t, shop, "add", ".gitignore", "dir")
	files := swapBeforeLstat{name: "out.txt", swap: swapFolderForLink(t, shop, "dir", "config"), once: &sync.Once{}}

	got := read(t, projectfile.NewReader(files, realGit()), shop, "dir/out.txt")

	require.Equal(t, shownText("plain"), got, "expected the file of the folder held and nothing of the ignored folder")
	requireLink(t, filepath.Join(shop, "dir"), "config")
}

func TestReader_Read_a_file_swapped_for_a_link_to_an_ignored_file_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, ".gitignore", "config/\n")
	put(t, shop, "config/.env", "KEY=secret-13")
	put(t, shop, "web/swapenv.go", "package swap")
	files := swapBeforeOpenFile{name: "swapenv.go", swap: swapFileForLink(t, shop, "web/swapenv.go", "../config/.env")}

	got := read(t, projectfile.NewReader(files, realGit()), shop, "web/swapenv.go")

	require.Equal(t, denied(409, "web/swapenv.go changed while docket was reading it, try again"), got, "expected the swapped file to be refused and nothing of the ignored file")
}

func TestReader_Read_a_file_swapped_for_a_link_between_the_look_and_the_open_does_not_show_what_it_points_at(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, ".gitignore", "config/\n")
	put(t, shop, "config/.env", "KEY=secret-9")
	put(t, shop, "web/swaplink.go", "package swap")
	files := swapBeforeOpenFile{name: "swaplink.go", swap: swapFileForLink(t, shop, "web/swaplink.go", "../config/.env")}

	got := read(t, projectfile.NewReader(files, realGit()), shop, "web/swaplink.go")

	require.Equal(t, denied(409, "web/swaplink.go changed while docket was reading it, try again"), got, "expected the swapped file not to be shown, nor what it points at")
}

func TestReader_Read_a_folder_swapped_for_a_link_between_its_look_and_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/beforeopen/out.txt", "plain")
	put(t, shop, "tmp/.hidden/out.txt", "KEY=secret-99")
	files := swapBeforeOpenRoot{folder: "beforeopen", swap: swapFolderForLink(t, shop, "tmp/beforeopen", ".hidden")}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/beforeopen/out.txt")

	require.Equal(t, denied(409, "tmp/beforeopen/out.txt changed while docket was reading it, try again"), got, "expected the swapped folder to be refused and nothing of the hidden folder")
}

func TestReader_Read_a_folder_swapped_for_a_link_after_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/afteropen/out.txt", "plain")
	put(t, shop, "tmp/.hidden/out.txt", "KEY=secret-98")
	files := swapAfterStatFolder{folder: "afteropen", swap: swapFolderForLink(t, shop, "tmp/afteropen", ".hidden")}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/afteropen/out.txt")

	require.Equal(t, denied(409, "tmp/afteropen/out.txt changed while docket was reading it, try again"), got, "expected the swapped folder to be refused and nothing of the hidden folder")
}

func TestReader_Read_a_file_replaced_by_a_link_after_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, ".gitignore", ".other\n")
	put(t, shop, "web/relook.go", "package relook")
	gitIn(t, shop, "add", ".gitignore", "web/relook.go")
	files := swapAfterFileStat{swap: func() {
		path := filepath.Join(shop, "web/relook.go")
		if err := os.Remove(path); err != nil {
			report(t, err)
			return
		}
		if err := os.WriteFile(filepath.Join(shop, "web/.other"), []byte("KEY=secret-97"), 0o644); err != nil {
			report(t, err)
			return
		}
		report(t, os.Symlink(".other", path))
	}}

	got := read(t, projectfile.NewReader(files, realGit()), shop, "web/relook.go")

	require.Equal(t, denied(409, "web/relook.go changed while docket was reading it, try again"), got, "expected the replaced file to be refused")
}

func TestReader_Read_a_file_saved_by_write_then_rename_between_the_look_and_the_open_is_refused_as_changed_and_not_as_a_link(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, "web/proberename.go", "package old")
	files := swapBeforeOpenFile{name: "proberename.go", swap: func() {
		fresh := filepath.Join(shop, "web/proberename.go.new")
		if err := os.WriteFile(fresh, []byte("package new"), 0o644); err != nil {
			report(t, err)
			return
		}
		report(t, os.Rename(fresh, filepath.Join(shop, "web/proberename.go")))
	}}

	got := read(t, projectfile.NewReader(files, realGit()), shop, "web/proberename.go")

	require.Equal(t, denied(409, "web/proberename.go changed while docket was reading it, try again"), got, "expected a saved file to be refused as changed")
}

func TestReader_Read_a_folder_replaced_by_another_folder_between_its_look_and_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/probe/out.txt", "plain")
	put(t, shop, "tmp/.probehidden/out.txt", "KEY=secret-96")
	files := swapBeforeOpenRoot{folder: "probe", swap: func() {
		if err := os.Rename(filepath.Join(shop, "tmp/probe"), filepath.Join(shop, "tmp/probe.aside")); err != nil {
			report(t, err)
			return
		}
		report(t, os.Rename(filepath.Join(shop, "tmp/.probehidden"), filepath.Join(shop, "tmp/probe")))
	}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/probe/out.txt")

	require.Equal(t, denied(409, "tmp/probe/out.txt changed while docket was reading it, try again"), got, "expected the other folder to be refused and nothing of it shown")
}

func TestReader_Read_a_file_replaced_by_another_file_after_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/out.txt", "plain")
	put(t, shop, "tmp/fresh.txt", "saved")
	files := swapAfterFileStat{swap: func() {
		report(t, os.Rename(filepath.Join(shop, "tmp/fresh.txt"), filepath.Join(shop, "tmp/out.txt")))
	}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/out.txt")

	require.Equal(t, denied(409, "tmp/out.txt changed while docket was reading it, try again"), got, "expected the file of the replaced name not to be shown")
}

func TestReader_Read_a_folder_replaced_by_another_folder_after_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/exchanged/out.txt", "plain")
	put(t, shop, "tmp/.other/out.txt", "KEY=secret-95")
	files := swapAfterStatFolder{folder: "exchanged", swap: func() {
		if err := os.Rename(filepath.Join(shop, "tmp/exchanged"), filepath.Join(shop, "tmp/exchanged.aside")); err != nil {
			report(t, err)
			return
		}
		report(t, os.Rename(filepath.Join(shop, "tmp/.other"), filepath.Join(shop, "tmp/exchanged")))
	}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/exchanged/out.txt")

	require.Equal(t, denied(409, "tmp/exchanged/out.txt changed while docket was reading it, try again"), got, "expected the exchanged folder to be refused")
}

func TestReader_Read_a_file_removed_between_its_look_and_its_open_is_refused_as_changed(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/gone.txt", "plain")
	files := swapBeforeOpenFile{name: "gone.txt", swap: func() {
		report(t, os.Remove(filepath.Join(shop, "tmp/gone.txt")))
	}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/gone.txt")

	require.Equal(t, denied(409, "tmp/gone.txt changed while docket was reading it, try again"), got, "expected a removed file to be refused as changed")
}

func TestReader_Read_a_folder_swapped_for_a_named_pipe_between_its_look_and_its_open_is_answered_at_once_and_not_shown(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/pipefolder/out.txt", "plain")
	folder := filepath.Join(shop, "tmp/pipefolder")
	t.Cleanup(func() { freePipe(t, folder) })
	files := swapBeforeOpenRoot{folder: "pipefolder", swap: func() {
		if err := os.RemoveAll(folder); err != nil {
			report(t, err)
			return
		}
		report(t, syscall.Mkfifo(folder, 0o644))
	}}

	got := readWithin(t, 2*time.Second, projectfile.NewReader(files, noGit(t)), shop, "tmp/pipefolder/out.txt", folder)

	require.Equal(t, denied(409, "tmp/pipefolder/out.txt changed while docket was reading it, try again"), got, "expected a folder swapped for a pipe to be refused")
}

func TestReader_Read_a_folder_swapped_for_a_regular_file_between_its_look_and_its_open_is_refused_and_does_not_name_the_project_folders(t *testing.T) {
	t.Parallel()
	shop := t.TempDir()
	put(t, shop, "tmp/filefolder/out.txt", "plain")
	folder := filepath.Join(shop, "tmp/filefolder")
	files := swapBeforeOpenRoot{folder: "filefolder", swap: func() {
		if err := os.RemoveAll(folder); err != nil {
			report(t, err)
			return
		}
		report(t, os.WriteFile(folder, []byte("plain"), 0o644))
	}}

	got := read(t, projectfile.NewReader(files, noGit(t)), shop, "tmp/filefolder/out.txt")

	require.Equal(t, denied(409, "tmp/filefolder/out.txt changed while docket was reading it, try again"), got, "expected the swapped folder to be refused")
	require.NotContains(t, got.Refusal, shop+"/tmp", "expected the answer to name no folder of the project, got %q", got.Refusal)
}

func TestReader_Read_a_file_swapped_for_a_named_pipe_between_the_look_and_the_open_is_refused_at_once(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, "web/swapfifo.go", "package swap")
	pipe := filepath.Join(shop, "web/swapfifo.go")
	t.Cleanup(func() { freePipe(t, pipe) })
	files := swapBeforeOpenFile{name: "swapfifo.go", swap: func() {
		if err := os.Remove(pipe); err != nil {
			report(t, err)
			return
		}
		report(t, syscall.Mkfifo(pipe, 0o644))
	}}

	got := readWithin(t, 3*time.Second, projectfile.NewReader(files, realGit()), shop, "web/swapfifo.go", pipe)

	require.Equal(t, denied(415, "web/swapfifo.go is not text or an image docket shows"), got, "expected the pipe to be refused")
}

func TestReader_Read_a_file_that_grows_past_the_cap_after_it_is_looked_at_is_refused(t *testing.T) {
	t.Parallel()
	shop := newProject(t)
	put(t, shop, "logs/grows.log", strings.Repeat("a", 1000))
	files := swapAfterFileStat{swap: func() {
		report(t, appendText(filepath.Join(shop, "logs/grows.log"), strings.Repeat("a", 2097152)))
	}}

	got := read(t, projectfile.NewReader(files, realGit()), shop, "logs/grows.log")

	require.Equal(t, denied(413, "logs/grows.log is 1048577 bytes, over the 1048576 bytes docket shows"), got, "expected the grown file to be refused")
}
