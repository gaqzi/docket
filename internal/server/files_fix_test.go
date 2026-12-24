// Black-box budget: these are the rules the file route's review rounds added,
// each one test or one table: a file in a merge conflict, a file swapped
// between the look and the open, an answer nobody reads, a page id that is not
// short, and a project that is "/". git's reading of its own list is a table
// of its own.

package server_test

import (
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

	"github.com/stretchr/testify/require"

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

			require.Equal(t, c.want, got, "expected whether git lists only the path")
		})
	}
}

// gitIn runs the real git in dir with no configuration but a name.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "expected git %v to work: %s", args, out)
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
	out, err := merge.CombinedOutput()
	require.Error(t, err, "expected the merge to conflict, got %s", out)
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.go")

	require.Equal(t, 200, got.status, "expected the conflicted file to be shown")
	require.Contains(t, f.requireShown(got).Text, "<<<<<<<", "expected the text with its conflict markers")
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

	require.NotEqual(t, 200, got.status, "expected the swapped file not to be answered with 200")
	require.NotContains(t, got.body, "secret-9", "expected the answer to hold nothing of the ignored file")
}

func TestFiles_a_file_swapped_for_a_named_pipe_between_the_look_and_the_open_is_refused_at_once_and_frees_its_slot(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/swapfifo.go", "package swap")
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)
	pipe := filepath.Join(shop, "web/swapfifo.go")
	t.Cleanup(func() { freePipe(t, pipe) })
	server.BeforeFileOpen("web/swapfifo.go", func() {
		if err := os.Remove(pipe); err != nil {
			t.Error(err)
			return
		}
		if err := syscall.Mkfifo(pipe, 0o644); err != nil {
			t.Error(err)
		}
	})

	got := f.openWithin(3*time.Second, "s1", "web/swapfifo.go", "expected the pipe to be refused at once")

	require.NotEqual(t, 200, got.status, "expected the pipe not to be answered with 200")
	later := f.open("s1", "web/cart.go")
	require.Equal(t, 200, later.status, "expected a later read to find its slot free")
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
	sendUnread(t, smallWindow, f.srv.Listener.Addr().String(), request, 4)
	f.awaitOpened(4)

	seen := &lastReply{}
	require.Eventually(t, func() bool {
		// Off the test's goroutine: a request that is not answered ends the
		// wait, and is asserted on below.
		got, err := f.tryExec(jsonRequest("GET", filesURL("s1", "web/cart.go"), "p1", ""))
		seen.keep(got, err)
		return err != nil || got.status == 200
	}, 8*time.Second, 100*time.Millisecond, "expected a later read to be answered once the write deadline freed the slots, last got %s", seen)

	got, err := seen.last()
	require.NoError(t, err, "expected the later read to be answered")
	require.Equal(t, 200, got.status, "expected a later read to be answered once the write deadline freed the slots")
}

// deadlineWriter sends each write deadline set on it to set, and sets it on the
// connection.
type deadlineWriter struct {
	http.ResponseWriter

	set chan<- time.Time
}

func (d *deadlineWriter) SetWriteDeadline(deadline time.Time) error {
	d.set <- deadline
	return http.NewResponseController(d.ResponseWriter).SetWriteDeadline(deadline)
}

// requireDeadline returns the write deadline already sent to set.
func requireDeadline(t *testing.T, set <-chan time.Time) time.Time {
	t.Helper()
	select {
	case deadline := <-set:
		return deadline
	default:
		require.FailNow(t, "expected a write deadline to be set on the file answer")
		return time.Time{}
	}
}

func TestFiles_a_file_answer_must_be_written_within_3_seconds_of_the_servers_clock(t *testing.T) {
	t.Parallel()
	set := make(chan time.Time, 1)
	f := startFilesWrapped(t, 5*time.Second, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/files" {
				w = &deadlineWriter{ResponseWriter: w, set: set}
			}
			h.ServeHTTP(w, r)
		})
	})
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)
	f.clock.advance(1000 * time.Hour)
	before := time.Now()

	got := f.open("s1", "web/cart.go")

	after := time.Now()
	require.Equal(t, 200, got.status, "expected the file to be answered")
	require.WithinRange(t, requireDeadline(t, set), before.Add(1000*time.Hour+3*time.Second), after.Add(1000*time.Hour+3*time.Second),
		"expected a write deadline 3 s from the server's clock")
}

// sendUnread sends the request on n connections of its own and reads no answer;
// the connections stay open until the test ends.
func sendUnread(t *testing.T, dialer net.Dialer, address, request string, n int) {
	t.Helper()
	for range n {
		conn, err := dialer.Dial("tcp", address)
		require.NoError(t, err, "expected to connect to the server")
		t.Cleanup(func() { require.NoError(t, conn.Close(), "expected the connection to close") })
		_, err = io.WriteString(conn, request)
		require.NoError(t, err, "expected the request to be sent")
	}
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
			require.Equal(t, []string{"asks.posted"}, f.actions(), "expected no file.opened line")
			require.Equal(t, []string(nil), f.gitCalls(), "expected no git run")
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

			require.Equal(t, 200, got.status, "expected the page id to be accepted")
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
			require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: "/", Path: path, Status: 403}}}, f.opened(), "expected the refusal logged")
			require.Equal(t, []string(nil), f.gitCalls(), "expected no git run")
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
		{"no session file", func(_ *fileEnv, _ string) {}, "web/cart.go"},
		{"a session file whose cwd is an ancestor of the project", func(f *fileEnv, p string) {
			f.sessionFile(`{"sessionId":"s1","cwd":` + jsonString(f.t, filepath.Dir(p)) + `}`)
		}, "web/cart.go"},
		{"a session file whose cwd is another directory", func(f *fileEnv, p string) {
			f.sessionFile(`{"sessionId":"s1","cwd":` + jsonString(f.t, p+"-other") + `}`)
		}, "web/cart.go"},
		{"a session file of another session", func(f *fileEnv, p string) {
			f.sessionFile(`{"sessionId":"s2","cwd":` + jsonString(f.t, p) + `}`)
		}, "web/cart.go"},
		{"no session file for a path that climbs out", func(_ *fileEnv, _ string) {}, "../x"},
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
			require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: c.path, Status: 403}}}, f.opened(), "expected the refusal logged")
			require.Equal(t, []string(nil), f.gitCalls(), "expected no git run")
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

	require.Equal(t, 200, got.status, "expected a session file that names the session as a former one to let it read")
}

func TestFiles_an_unknown_session_is_refused_as_unknown_before_its_session_file_is_looked_for(t *testing.T) {
	t.Parallel()
	f := startFiles(t)

	got := f.open("s9", "web/cart.go")

	f.requireError(got, 404, "s9 is not a session on the docket")
}
