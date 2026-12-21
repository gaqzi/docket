// Black-box budget: the swaps between the look and the open that the file
// route must not answer with another file's text: a folder of the path swapped
// for a link (one test per area that can show it), the last part swapped for a
// link, and a file saved by write-then-rename, which is a change to retry and
// not a link.

package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"docket/internal/server"
)

// swapFolderForLink moves the folder at rel of the project aside and puts a
// link to target in its place.
func swapFolderForLink(t *testing.T, project, rel, target string) func() {
	return func() {
		dir := filepath.Join(project, rel)
		if err := os.Rename(dir, dir+".aside"); err != nil {
			t.Error(err)
			return
		}
		if err := os.Symlink(target, dir); err != nil {
			t.Error(err)
		}
	}
}

func appendToFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func TestFiles_a_folder_swapped_for_a_link_to_the_git_folder_between_the_look_at_its_folder_and_the_look_at_it_does_not_show_its_file(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/a/config", "plain")
	appendToFile(t, filepath.Join(shop, ".git/config"), "\n# token-10\n")
	f.ask("s1", shop)
	server.BeforeFileLook("tmp/a/config", swapFolderForLink(t, shop, "tmp/a", "../.git"))

	got := f.open("s1", "tmp/a/config")

	requireEqual(t, false, strings.Contains(got.body, "token-10"), "the answer to hold nothing of .git/config")
}

func TestFiles_a_folder_swapped_for_a_link_to_a_hidden_folder_of_tmp_between_the_look_at_its_folder_and_the_look_at_it_does_not_show_its_file(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/lookswap/out.txt", "plain")
	f.put(shop, "tmp/.hidden/out.txt", "KEY=secret-11")
	f.ask("s1", shop)
	server.BeforeFileLook("tmp/lookswap/out.txt", swapFolderForLink(t, shop, "tmp/lookswap", ".hidden"))

	got := f.open("s1", "tmp/lookswap/out.txt")

	requireEqual(t, false, strings.Contains(got.body, "secret-11"), "the answer to hold nothing of the hidden folder")
}

func TestFiles_a_folder_of_a_tracked_file_swapped_for_a_link_to_an_ignored_folder_between_the_look_at_its_folder_and_the_look_at_it_does_not_show_its_file(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, ".gitignore", "config/\n")
	f.put(shop, "config/out.txt", "KEY=secret-12")
	f.put(shop, "dir/out.txt", "plain")
	gitIn(t, shop, "add", ".gitignore", "dir")
	f.ask("s1", shop)
	server.BeforeFileLook("dir/out.txt", swapFolderForLink(t, shop, "dir", "config"))

	got := f.open("s1", "dir/out.txt")

	requireEqual(t, false, strings.Contains(got.body, "secret-12"), "the answer to hold nothing of the ignored folder")
}

func TestFiles_a_file_swapped_for_a_link_to_an_ignored_file_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, ".gitignore", "config/\n")
	f.put(shop, "config/.env", "KEY=secret-13")
	f.put(shop, "web/swapenv.go", "package swap")
	f.ask("s1", shop)
	server.BeforeFileOpen("web/swapenv.go", func() {
		path := filepath.Join(shop, "web/swapenv.go")
		if err := os.Remove(path); err != nil {
			t.Error(err)
			return
		}
		if err := os.Symlink("../config/.env", path); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "web/swapenv.go")

	requireEqual(t, false, strings.Contains(got.body, "secret-13"), "the answer to hold nothing of the ignored file")
	requireEqual(t, true, got.status == 403 || got.status == 409, "the swapped file to be refused with 403 or 409")
}

// swapFolderOnCall returns a hook that swaps the folder at rel for a link to
// target on its nth call and does nothing on the others.
func swapFolderOnCall(t *testing.T, n int32, project, rel, target string) func() {
	var calls atomic.Int32
	swap := swapFolderForLink(t, project, rel, target)
	return func() {
		if calls.Add(1) == n {
			swap()
		}
	}
}

func TestFiles_a_folder_swapped_for_a_link_between_its_look_and_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/beforeopen/out.txt", "plain")
	f.put(shop, "tmp/.hidden/out.txt", "KEY=secret-99")
	f.ask("s1", shop)
	server.BeforeFolderOpen("tmp/beforeopen/out.txt", swapFolderOnCall(t, 2, shop, "tmp/beforeopen", ".hidden"))

	got := f.open("s1", "tmp/beforeopen/out.txt")

	f.requireError(got, 409, "tmp/beforeopen/out.txt changed while docket was reading it, try again")
	requireEqual(t, false, strings.Contains(got.body, "secret-99"), "the answer to hold nothing of the hidden folder")
}

func TestFiles_a_folder_swapped_for_a_link_after_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/afteropen/out.txt", "plain")
	f.put(shop, "tmp/.hidden/out.txt", "KEY=secret-98")
	f.ask("s1", shop)
	server.AfterFolderOpen("tmp/afteropen/out.txt", swapFolderOnCall(t, 2, shop, "tmp/afteropen", ".hidden"))

	got := f.open("s1", "tmp/afteropen/out.txt")

	f.requireError(got, 409, "tmp/afteropen/out.txt changed while docket was reading it, try again")
	requireEqual(t, false, strings.Contains(got.body, "secret-98"), "the answer to hold nothing of the hidden folder")
}

func TestFiles_a_file_replaced_by_a_link_after_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, ".gitignore", ".other\n")
	f.put(shop, "web/relook.go", "package relook")
	gitIn(t, shop, "add", ".gitignore", "web/relook.go")
	f.ask("s1", shop)
	server.OnFileStat("web/relook.go", func() {
		path := filepath.Join(shop, "web/relook.go")
		other := filepath.Join(shop, "web/.other")
		if err := os.Remove(path); err != nil {
			t.Error(err)
			return
		}
		if err := os.WriteFile(other, []byte("KEY=secret-97"), 0o644); err != nil {
			t.Error(err)
			return
		}
		if err := os.Symlink(".other", path); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "web/relook.go")

	f.requireError(got, 409, "web/relook.go changed while docket was reading it, try again")
	requireEqual(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "web/relook.go", Status: 409}}}, f.opened(), "the refusal logged with 409")
}

func TestFiles_a_folder_of_the_path_that_cannot_be_entered_answers_500_with_the_reason_and_not_a_retry(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root enters any folder")
	}
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/locked/out.txt", "plain")
	locked := filepath.Join(shop, "tmp/locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	f.ask("s1", shop)

	got := f.open("s1", "tmp/locked/out.txt")

	requireEqual(t, 500, got.status, "the status of a folder that cannot be entered")
	requireEqual(t, true, strings.HasPrefix(got.body, `{"error":"cannot look at tmp/locked/out.txt in `+shop+`: `), "the error to name the path and the project")
	requireEqual(t, true, strings.Contains(got.body, "permission denied"), "the error to give the reason")
	requireEqual(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "tmp/locked/out.txt", Status: 500}}}, f.opened(), "the refusal logged with 500")
}

func TestFiles_a_file_that_cannot_be_opened_answers_500_with_the_reason(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root opens any file")
	}
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/locked.txt", "plain")
	if err := os.Chmod(filepath.Join(shop, "tmp/locked.txt"), 0); err != nil {
		t.Fatal(err)
	}
	f.ask("s1", shop)

	got := f.open("s1", "tmp/locked.txt")

	f.requireError(got, 500, "cannot open tmp/locked.txt: openat locked.txt: permission denied")
}

func TestFiles_a_file_saved_by_write_then_rename_between_the_look_and_the_open_is_refused_as_changed_and_not_as_a_link(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/proberename.go", "package old")
	f.ask("s1", shop)
	server.BeforeFileOpen("web/proberename.go", func() {
		fresh := filepath.Join(shop, "web/proberename.go.new")
		if err := os.WriteFile(fresh, []byte("package new"), 0o644); err != nil {
			t.Error(err)
			return
		}
		if err := os.Rename(fresh, filepath.Join(shop, "web/proberename.go")); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "web/proberename.go")

	f.requireError(got, 409, "web/proberename.go changed while docket was reading it, try again")
	requireEqual(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "web/proberename.go", Status: 409}}}, f.opened(), "the refusal logged with 409")
}

func TestFiles_a_folder_replaced_by_another_folder_between_its_look_and_its_open_is_refused_as_changed_and_not_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/probe/out.txt", "plain")
	f.put(shop, "tmp/.probehidden/out.txt", "KEY=secret-96")
	f.ask("s1", shop)
	var calls atomic.Int32
	server.BeforeFolderOpen("tmp/probe/out.txt", func() {
		if calls.Add(1) != 2 {
			return
		}
		if err := os.Rename(filepath.Join(shop, "tmp/probe"), filepath.Join(shop, "tmp/probe.aside")); err != nil {
			t.Error(err)
			return
		}
		if err := os.Rename(filepath.Join(shop, "tmp/.probehidden"), filepath.Join(shop, "tmp/probe")); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "tmp/probe/out.txt")

	f.requireError(got, 409, "tmp/probe/out.txt changed while docket was reading it, try again")
	requireEqual(t, false, strings.Contains(got.body, "secret-96"), "the answer to hold nothing of the other folder")
}

func TestFiles_a_file_removed_between_its_look_and_its_open_is_refused_as_changed(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/gone.txt", "plain")
	f.ask("s1", shop)
	server.BeforeFileOpen("tmp/gone.txt", func() {
		if err := os.Remove(filepath.Join(shop, "tmp/gone.txt")); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "tmp/gone.txt")

	f.requireError(got, 409, "tmp/gone.txt changed while docket was reading it, try again")
}

// requireAnswered waits for the status on answer; when none comes within d it
// runs release, so the server can finish, and fails the test.
func requireAnswered(t *testing.T, answer <-chan int, d time.Duration, release func()) int {
	t.Helper()
	select {
	case status := <-answer:
		return status
	case <-time.After(d):
		release()
		t.Fatalf("expected an answer within %v, got none", d)
		return 0
	}
}

// openPipeForWriting lets a read-open of the pipe at path go on.
func openPipeForWriting(path string) {
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	_ = syscall.Close(fd)
}

func TestFiles_a_folder_swapped_for_a_named_pipe_between_its_look_and_its_open_is_answered_at_once_and_not_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/pipefolder/out.txt", "plain")
	f.ask("s1", shop)
	folder := filepath.Join(shop, "tmp/pipefolder")
	release := func() { openPipeForWriting(folder) }
	t.Cleanup(release)
	var calls atomic.Int32
	server.BeforeFolderOpen("tmp/pipefolder/out.txt", func() {
		if calls.Add(1) != 2 {
			return
		}
		if err := os.Remove(filepath.Join(folder, "out.txt")); err != nil {
			t.Error(err)
			return
		}
		if err := os.Remove(folder); err != nil {
			t.Error(err)
			return
		}
		if err := syscall.Mkfifo(folder, 0o644); err != nil {
			t.Error(err)
		}
	})

	status := requireAnswered(t, f.openLater("s1", "tmp/pipefolder/out.txt"), 2*time.Second, release)

	requireEqual(t, 409, status, "the status of a folder swapped for a pipe")
}

func TestFiles_a_folder_swapped_for_a_regular_file_between_its_look_and_its_open_is_refused_and_does_not_name_the_project_folders(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/filefolder/out.txt", "plain")
	f.ask("s1", shop)
	folder := filepath.Join(shop, "tmp/filefolder")
	var calls atomic.Int32
	server.BeforeFolderOpen("tmp/filefolder/out.txt", func() {
		if calls.Add(1) != 2 {
			return
		}
		if err := os.RemoveAll(folder); err != nil {
			t.Error(err)
			return
		}
		if err := os.WriteFile(folder, []byte("plain"), 0o644); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "tmp/filefolder/out.txt")

	requireEqual(t, true, got.status == 409 || got.status == 500, "the swapped folder to be refused with 409 or 500")
	requireEqual(t, false, strings.Contains(got.body, shop+"/tmp"), "the answer to name no folder of the project")
}
