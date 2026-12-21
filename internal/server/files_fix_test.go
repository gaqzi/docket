// Black-box budget: these are the rules the file route's review rounds added,
// each one test or one table: a file in a merge conflict, a file swapped
// between the look and the open, an answer nobody reads, a page id that is not
// short, and a project that is "/". git's reading of its own list is a table
// of its own.

package server_test

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"docket/internal/server"
)

func TestFiles_gitListsOnly_reads_the_list_of_one_path_once_or_once_per_stage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		output string
		rel    string
		want   bool
	}{
		{"the path once", "web/cart.go\x00", "web/cart.go", true},
		{"nothing", "", "web/cart.go", false},
		{"the path three times", "web/cart.go\x00web/cart.go\x00web/cart.go\x00", "web/cart.go", true},
		{"another path only", "web/other.go\x00", "web/cart.go", false},
		{"the path and another", "web/cart.go\x00web/other.go\x00", "web/cart.go", false},
		{"the path without its NUL", "web/cart.go", "web/cart.go", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			got := server.GitListsOnly([]byte(c.output), c.rel)

			requireEqual(t, c.want, got, "whether git lists only the path")
		})
	}
}

// gitIn runs the real git in dir with no configuration but a name.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("expected git %v to work: %v %s", args, err, out)
	}
}

func TestFiles_a_tracked_file_in_a_merge_conflict_is_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", "package cart\n")
	gitIn(t, shop, "add", ".")
	gitIn(t, shop, "commit", "-q", "-m", "base")
	gitIn(t, shop, "switch", "-q", "-c", "other")
	f.put(shop, "web/cart.go", "package cart\n\n// from other\n")
	gitIn(t, shop, "commit", "-q", "-am", "other")
	gitIn(t, shop, "switch", "-q", "-")
	f.put(shop, "web/cart.go", "package cart\n\n// from here\n")
	gitIn(t, shop, "commit", "-q", "-am", "here")
	merge := exec.Command("git", "-C", shop, "merge", "other")
	merge.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := merge.CombinedOutput(); err == nil {
		t.Fatalf("expected the merge to conflict, got %s", out)
	}
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.go")

	requireEqual(t, 200, got.status, "the conflicted file to be shown")
	var shown struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(got.body), &shown); err != nil {
		t.Fatalf("expected the answer to be JSON, got %v: %s", err, got.body)
	}
	requireEqual(t, true, strings.Contains(shown.Text, "<<<<<<<"), "the text with its conflict markers")
}

func TestFiles_a_file_swapped_for_a_link_between_the_look_and_the_open_does_not_show_what_it_points_at(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, ".gitignore", "config/\n")
	f.put(shop, "config/.env", "KEY=secret-9")
	f.put(shop, "web/swaplink.go", "package swap")
	f.ask("s1", shop)
	server.BeforeFileOpen("web/swaplink.go", func() {
		path := filepath.Join(shop, "web/swaplink.go")
		if err := os.Remove(path); err != nil {
			t.Error(err)
			return
		}
		if err := os.Symlink("../config/.env", path); err != nil {
			t.Error(err)
		}
	})

	got := f.open("s1", "web/swaplink.go")

	requireEqual(t, false, got.status == 200, "the swapped file not to be answered with 200")
	requireEqual(t, false, strings.Contains(got.body, "secret-9"), "the answer to hold nothing of the ignored file")
}

func TestFiles_a_file_swapped_for_a_named_pipe_between_the_look_and_the_open_is_refused_at_once_and_frees_its_slot(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/swapfifo.go", "package swap")
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)
	pipe := filepath.Join(shop, "web/swapfifo.go")
	t.Cleanup(func() {
		// Frees a server that opened the pipe, so that the server can close.
		if w, err := os.OpenFile(pipe, os.O_RDWR, 0); err == nil {
			w.Close()
		}
	})
	server.BeforeFileOpen("web/swapfifo.go", func() {
		if err := os.Remove(pipe); err != nil {
			t.Error(err)
			return
		}
		if err := syscall.Mkfifo(pipe, 0o644); err != nil {
			t.Error(err)
		}
	})
	client := &http.Client{Timeout: 3 * time.Second}
	req, err := http.NewRequest("GET", f.srv.URL+filesURL("s1", "web/swapfifo.go"), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Docket-Page", "p1")

	res, err := client.Do(req)

	if err != nil {
		t.Fatalf("expected the pipe to be refused at once, got %v", err)
	}
	res.Body.Close()
	requireEqual(t, false, res.StatusCode == 200, "the pipe not to be answered with 200")
	later := f.open("s1", "web/cart.go")
	requireEqual(t, 200, later.status, "a later read to find its slot free")
}

func TestFiles_clients_that_never_read_their_answers_do_not_hold_the_read_slots_for_long(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "logs/big.log", strings.Repeat("<", 1048576))
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)
	request := "GET " + filesURL("s1", "logs/big.log") + " HTTP/1.1\r\nHost: " + f.srv.Listener.Addr().String() + "\r\nDocket-Page: p1\r\n\r\n"
	smallWindow := net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 1024)
		}); err != nil {
			return err
		}
		return setErr
	}}
	for range 4 {
		conn, err := smallWindow.Dial("tcp", f.srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		if _, err := io.WriteString(conn, request); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.opened()) < 4 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}

	status := 0
	deadline = time.Now().Add(8 * time.Second)
	for status != 200 && time.Now().Before(deadline) {
		status = f.open("s1", "web/cart.go").status
		time.Sleep(100 * time.Millisecond)
	}

	requireEqual(t, 200, status, "a later read to be answered once the write deadline freed the slots")
}

func TestFiles_a_page_id_that_is_not_short_is_refused_before_anything_else_and_logs_nothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		page string
	}{
		{"200 characters", strings.Repeat("a", 200)},
		{"129 characters", strings.Repeat("a", 129)},
		{"a space", "a b"},
		{"a slash", "a/b"},
		{"a quote", `a"b`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.go", cartText)
			f.ask("s1", shop)

			got := f.do("GET", filesURL("s1", "web/cart.go"), c.page, "")

			f.requireError(got, 400, "Docket-Page is not a page id")
			requireEqual(t, []string{"asks.posted"}, f.actions(), "no file.opened line")
			requireEqual(t, []string(nil), f.gitCalls(), "no git run")
		})
	}
}

func TestFiles_a_short_page_id_and_a_UUID_are_accepted(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		page string
	}{
		{"a short id", "page-1.x_2"},
		{"128 characters", strings.Repeat("a", 128)},
		{"a UUID", "3f2b8c1e-5d4a-4b7e-9c10-0a1b2c3d4e5f"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.go", cartText)
			f.ask("s1", shop)

			got := f.do("GET", filesURL("s1", "web/cart.go"), c.page, "")

			requireEqual(t, 200, got.status, "the page id to be accepted")
		})
	}
}

func TestFiles_a_project_that_is_the_root_opens_no_file_and_runs_no_git(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"web/cart.go", "/etc/hosts.conf"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			f.ask("s1", "/")

			got := f.open("s1", path)

			f.requireError(got, 403, "/ is not a project docket reads files from")
			requireEqual(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: "/", Path: path, Status: 403}}}, f.opened(), "the refusal logged")
			requireEqual(t, []string(nil), f.gitCalls(), "no git run")
		})
	}
}

func TestFiles_a_session_that_no_session_file_holds_in_its_project_opens_no_file_and_runs_no_git(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files func(f *fileEnv, project string)
		path  string
	}{
		{"no session file", func(f *fileEnv, p string) {}, "web/cart.go"},
		{"a session file whose cwd is an ancestor of the project", func(f *fileEnv, p string) {
			f.sessionFile(`{"sessionId":"s1","cwd":` + jsonString(f.t, filepath.Dir(p)) + `}`)
		}, "web/cart.go"},
		{"a session file whose cwd is another directory", func(f *fileEnv, p string) {
			f.sessionFile(`{"sessionId":"s1","cwd":` + jsonString(f.t, p+"-other") + `}`)
		}, "web/cart.go"},
		{"a session file of another session", func(f *fileEnv, p string) {
			f.sessionFile(`{"sessionId":"s2","cwd":` + jsonString(f.t, p) + `}`)
		}, "web/cart.go"},
		{"no session file for a path that climbs out", func(f *fileEnv, p string) {}, "../x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			parent := f.project("parent")
			shop := filepath.Join(parent, "shop")
			f.put(shop, "web/cart.go", cartText)
			f.askWithoutFile("s1", shop)
			c.files(f, shop)

			got := f.open("s1", c.path)

			f.requireError(got, 403, "s1 is not running in "+shop)
			requireEqual(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: c.path, Status: 403}}}, f.opened(), "the refusal logged")
			requireEqual(t, []string(nil), f.gitCalls(), "no git run")
		})
	}
}

func TestFiles_a_session_that_runs_in_its_project_under_a_former_id_opens_files(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.askWithoutFile("s1", shop)
	f.sessionFile(`{"sessionId":"s7","cwd":` + jsonString(t, shop) + `,"formerNames":[{"sessionId":"s1"}]}`)

	got := f.open("s1", "web/cart.go")

	requireEqual(t, 200, got.status, "a session file that names the session as a former one to let it read")
}

func TestFiles_an_unknown_session_is_refused_as_unknown_before_its_session_file_is_looked_for(t *testing.T) {
	t.Parallel()
	f := startFiles(t)

	got := f.open("s9", "web/cart.go")

	f.requireError(got, 404, "s9 is not a session on the docket")
}
