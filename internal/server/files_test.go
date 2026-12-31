// Black-box budget: a file read from a card's project is the happy path of the
// file boundary, and a path outside the project (403, and no git run) is the
// unhappy path. Each further rule is one test or one table: the refusals that
// need only a file system and git are rows of one table, the shown files are
// rows of another, and the rest are the order of the checks, the git argument
// lists, a project that is not a work tree, a project that is not a directory,
// the log lines of every answer, a log that cannot be written, a failing git
// (502), a slow git (502) and a busy server (503), a refused read freeing its
// slot, and a folder or file that cannot be entered or opened (500). The path
// and area rules, and the swaps between a look and an open, are tested in
// internal/server/internal/projectfile; one swap is made here too, for the
// reply and the log line of its 409.
//
// git is a stand-in shell script that appends each call to a log and then runs
// the real git; markers in the directory it runs in make it fail (".gitfail"
// holds the stderr text), outlast the git time limit (".gitslow") or wait
// until ".release" exists (".gitblock"). A web/cart.go.new in that directory is
// renamed over web/cart.go, as a save does.

package server_test

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/server"
	"docket/internal/testsetup"
)

const standInGit = `#!/bin/sh
echo "$PWD|$*" >> 'LOG'
if [ -f "$PWD/web/cart.go.new" ]; then mv "$PWD/web/cart.go.new" "$PWD/web/cart.go"; fi
if [ -f "$PWD/.gitfail" ]; then cat "$PWD/.gitfail" >&2; exit 1; fi
if [ -f "$PWD/.gitslow" ]; then exec sleep 3; fi
if [ -f "$PWD/.gitblock" ]; then
  i=0
  while [ ! -f "$PWD/.release" ] && [ $i -lt 200 ]; do sleep 0.05; i=$((i+1)); done
fi
exec 'REAL' "$@"
`

const cartText = "package cart\n\n// Carts are kept a day.\n"

// fileEnv is a server with the stand-in git and the log of its calls.
type fileEnv struct {
	*env

	root   string
	gitLog string
	stderr *syncBuffer
	// sessions is the server's sessions directory; pids numbers the files in it.
	sessions string
	pids     atomic.Int64
	// reads are the goroutines of openLater.
	reads sync.WaitGroup
}

func startFiles(t *testing.T) *fileEnv {
	t.Helper()
	return startFilesWithTimeout(t, 5*time.Second)
}

func startFilesWithTimeout(t *testing.T, timeout time.Duration) *fileEnv {
	t.Helper()
	return startFilesWrapped(t, timeout, nil)
}

// startFilesWrapped starts the server behind wrap, when it is not nil.
func startFilesWrapped(t *testing.T, timeout time.Duration, wrap func(http.Handler) http.Handler) *fileEnv {
	t.Helper()
	return startFilesOn(t, httptest.NewTestServer(t, nil), timeout, wrap)
}

// startFilesOn is startFilesWrapped on srv, which is not started yet: an
// in-memory server, or one with a real port. More options are given after its
// own.
func startFilesOn(t *testing.T, srv *httptest.Server, timeout time.Duration, wrap func(http.Handler) http.Handler, more ...server.Option) *fileEnv {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err, "expected git to be on the path")
	root := t.TempDir()
	gitLog := filepath.Join(root, "git.log")
	script := strings.Replace(standInGit, `'LOG'`, `'`+gitLog+`'`, 1)
	script = strings.Replace(script, `'REAL'`, `'`+realGit+`'`, 1)
	git := filepath.Join(root, "git")
	testsetup.WriteScript(t, git, script)
	require.NoError(t, os.WriteFile(gitLog, nil, 0o644), "expected the git log to be written")
	sessions := filepath.Join(root, "sessions")
	require.NoError(t, os.MkdirAll(sessions, 0o755), "expected the sessions directory to be made")
	l, err := log.Open(filepath.Join(root, "log.jsonl"), func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	stderr := &syncBuffer{}
	clk := &testClock{}
	h, err := server.New(fl, clk, docketURL, filepath.Join(root, "reports"), pathBd, server.Git{Path: git, Limit: timeout}, noRex, http.DefaultClient,
		append([]server.Option{server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}), server.WithSessionsDir(sessions), server.WithStderr(stderr), server.WithColourLimit(colourLimit)}, more...)...)
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	if wrap != nil {
		srv.Config.Handler = wrap(h)
	}
	startServer(srv)
	stop := sync.OnceFunc(h.Close)
	t.Cleanup(stop)
	t.Cleanup(srv.Close)
	f := &fileEnv{env: &env{t: t, path: filepath.Join(root, "log.jsonl"), reports: filepath.Join(root, "reports"), log: fl, srv: srv, clock: clk, stop: stop, stopping: h.Stopping}, root: root, gitLog: gitLog, stderr: stderr, sessions: sessions}
	// Registered last here, so it runs after the test's own cleanups, which
	// free a held read, and before the server closes.
	t.Cleanup(f.Close)
	return f
}

// Close waits for the reads of openLater.
func (f *fileEnv) Close() {
	f.reads.Wait()
}

// project makes a git work tree under the test's root.
func (f *fileEnv) project(name string) string {
	f.t.Helper()
	dir := filepath.Join(f.root, "projects", name)
	f.gitInit(dir)
	return dir
}

// plainProject makes a directory that is not a git work tree.
func (f *fileEnv) plainProject(name string) string {
	f.t.Helper()
	dir := filepath.Join(f.root, "projects", name)
	require.NoError(f.t, os.MkdirAll(dir, 0o755), "expected the project directory to be made")
	return dir
}

func (f *fileEnv) gitInit(dir string) {
	f.t.Helper()
	require.NoError(f.t, os.MkdirAll(dir, 0o755), "expected the work tree's directory to be made")
	cmd := exec.Command("git", "init", "-q", dir)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	require.NoError(f.t, err, "expected git init to work: %s", out)
}

// put writes a file of the directory, making its folders.
func (f *fileEnv) put(dir, rel, content string) {
	f.t.Helper()
	path := filepath.Join(dir, rel)
	require.NoError(f.t, os.MkdirAll(filepath.Dir(path), 0o755), "expected the file's folders to be made")
	require.NoError(f.t, os.WriteFile(path, []byte(content), 0o644), "expected the file to be written")
}

// putIfSet is put, when there is content to write.
func (f *fileEnv) putIfSet(dir, rel, content string) {
	f.t.Helper()
	if content != "" {
		f.put(dir, rel, content)
	}
}

// link makes a symlink of the directory at rel pointing at target.
func (f *fileEnv) link(dir, rel, target string) {
	f.t.Helper()
	path := filepath.Join(dir, rel)
	require.NoError(f.t, os.MkdirAll(filepath.Dir(path), 0o755), "expected the link's folders to be made")
	require.NoError(f.t, os.Symlink(target, path), "expected the link to be made")
}

// ask puts a session of the project on the board, and a session file that
// names it running in the project.
func (f *fileEnv) ask(session, project string) {
	f.t.Helper()
	f.askWithoutFile(session, project)
	f.sessionFile(`{"sessionId":` + jsonString(f.t, session) + `,"cwd":` + jsonString(f.t, project) + `}`)
}

// askWithoutFile puts a session of the project on the board and writes no
// session file.
func (f *fileEnv) askWithoutFile(session, project string) {
	f.t.Helper()
	got := f.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project, c.Source = session, project, "src" }))
	require.Equal(f.t, 200, got.status, "expected the ask to be posted, got %s", got.body)
}

// sessionFile writes a session file with the body, under a new pid's name.
func (f *fileEnv) sessionFile(body string) {
	f.t.Helper()
	pid := f.pids.Add(1)
	path := filepath.Join(f.sessions, strconv.FormatInt(pid, 10)+".json")
	require.NoError(f.t, os.WriteFile(path, []byte(body), 0o644), "expected the session file to be written")
}

func jsonString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	require.NoError(t, err, "expected the string to marshal")
	return string(b)
}

// open reads the file as the page p1 does.
func (f *fileEnv) open(session, path string) reply {
	f.t.Helper()
	return f.do("GET", filesURL(session, path), "p1", "")
}

func filesURL(session, path string) string {
	return "/api/files?session=" + url.QueryEscape(session) + "&path=" + url.QueryEscape(path)
}

// openLater reads the file on another goroutine and gives its status.
func (f *fileEnv) openLater(session, path string) <-chan int {
	f.t.Helper()

	status := make(chan int, 1)
	req, err := http.NewRequest("GET", f.srv.URL+filesURL(session, path), nil)
	require.NoError(f.t, err, "expected the request to be made")
	req.Header.Set("Docket-Page", "p1")
	f.reads.Go(func() {
		res, err := f.srv.Client().Do(req)
		if err != nil {
			status <- -1
			return
		}
		defer func() { _ = res.Body.Close() }()
		status <- res.StatusCode
	})
	return status
}

// openSeveral reads the file n times at once, as openLater does.
func (f *fileEnv) openSeveral(n int, session, path string) []<-chan int {
	f.t.Helper()

	var reads []<-chan int
	for range n {
		reads = append(reads, f.openLater(session, path))
	}
	return reads
}

// statusesOf waits for each read and lists its status.
func statusesOf(reads []<-chan int) []int {
	var statuses []int
	for _, read := range reads {
		statuses = append(statuses, <-read)
	}
	return statuses
}

// openWithin reads the file as the page p1 does, and fails the test with about
// when no answer comes within d.
func (f *fileEnv) openWithin(d time.Duration, session, path, about string) reply {
	f.t.Helper()
	client := &http.Client{Timeout: d, Transport: f.srv.Client().Transport}
	req, err := http.NewRequest("GET", f.srv.URL+filesURL(session, path), nil)
	require.NoError(f.t, err, "expected the request to be made")
	req.Header.Set("Docket-Page", "p1")
	res, err := client.Do(req)
	require.NoError(f.t, err, about)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(f.t, err, about)
	return reply{status: res.StatusCode, body: string(body)}
}

// freePipe opens the pipe for both ends, which frees a server that opened it,
// so that the server can close.
func freePipe(t *testing.T, pipe string) {
	t.Helper()
	w, err := os.OpenFile(pipe, os.O_RDWR, 0)
	if err != nil {
		return
	}
	require.NoError(t, w.Close(), "expected the pipe to close")
}

// gitCalls lists the stand-in's calls, each "<dir>|<arguments>".
func (f *fileEnv) gitCalls() []string {
	f.t.Helper()
	calls, err := f.readGitCalls()
	require.NoError(f.t, err, "expected the git log to be readable")
	return calls
}

// readGitCalls is gitCalls for a wait: it returns its failure and asserts
// nothing.
func (f *fileEnv) readGitCalls() ([]string, error) {
	raw, err := os.ReadFile(f.gitLog)
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n"), nil
}

// awaitCount waits until count reaches n. An error of count ends the wait at
// once.
func awaitCount(t *testing.T, n int, what string, count func() (int, error)) {
	t.Helper()
	awaitCountWithin(t, 5*time.Second, n, what, count, "")
}

// awaitCountWithin is awaitCount giving up after the time given, with after
// ending the message of a wait that gave up.
func awaitCountWithin(t *testing.T, within time.Duration, n int, what string, count func() (int, error), after any) {
	t.Helper()
	var seen testsetup.LastSeen
	var failed error
	require.Eventually(t, func() bool {
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		var got int
		got, failed = count()
		seen.Set("%d", got)
		return failed != nil || got >= n
	}, within, 20*time.Millisecond, "expected %d %s within %v, last saw %s%v", n, what, within, &seen, after)
	require.NoError(t, failed, "expected the %s to be readable", what)
}

// awaitGitCalls waits until the stand-in has logged n calls.
func (f *fileEnv) awaitGitCalls(n int) {
	f.t.Helper()
	awaitCount(f.t, n, "git calls", func() (int, error) {
		calls, err := f.readGitCalls()
		return len(calls), err
	})
}

// awaitOpened waits until the log holds n file.opened lines.
func (f *fileEnv) awaitOpened(n int) {
	f.t.Helper()
	awaitCount(f.t, n, "file.opened lines", f.countOpened)
}

// countOpened counts the file.opened lines for a wait: it returns its failure
// and asserts nothing.
func (f *fileEnv) countOpened() (int, error) {
	raw, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(raw) == 0) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for text := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var line logged
		if err := json.Unmarshal([]byte(text), &line, logjson.Reading); err != nil {
			return n, fmt.Errorf("expected a JSON line, got %q: %w", text, err)
		}
		if line.Action != "file.opened" {
			continue
		}
		var d openedData
		if err := json.Unmarshal(line.Data, &d, logjson.Reading); err != nil {
			return n, fmt.Errorf("expected file.opened data to be JSON, got %s: %w", line.Data, err)
		}
		n++
	}
	return n, nil
}

func (f *fileEnv) requireError(got reply, status int, want string) {
	f.t.Helper()
	require.Equal(f.t, want, f.errorText(got, status), "expected status %d with the error %q, got body %q", status, want, got.body)
}

// shownFile is the answer that shows a file.
type shownFile struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Type string `json:"type"`
	Data string `json:"data"`
	Text string `json:"text"`
}

// requireShown checks that the reply is a 200 with a JSON body and returns it.
func (f *fileEnv) requireShown(got reply) shownFile {
	f.t.Helper()
	require.Equal(f.t, 200, got.status, "expected status 200 with a JSON body, got %.200q", got.body)
	var body shownFile
	require.NoError(f.t, json.Unmarshal([]byte(got.body), &body), "expected a JSON body, got %d bytes: %.200q", len(got.body), got.body)
	return body
}

type openedData struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Path    string `json:"path"`
	Status  int    `json:"status"`
	// GitError is the first line of git's stderr, when git failed with some.
	GitError string `json:"git_error,omitempty"`
}

type openedLine struct {
	Session string
	Data    openedData
}

// opened lists the file.opened lines of the log.
func (f *fileEnv) opened() []openedLine {
	f.t.Helper()
	var out []openedLine
	for _, l := range f.logged() {
		if l.Action != "file.opened" {
			continue
		}
		var d openedData
		require.NoError(f.t, json.Unmarshal(l.Data, &d, logjson.Reading), "expected file.opened data to be JSON, got %s", l.Data)
		out = append(out, openedLine{Session: l.Session, Data: d})
	}
	return out
}

// openedStatuses counts the file.opened lines by their status.
func (f *fileEnv) openedStatuses() map[int]int {
	f.t.Helper()
	statuses := map[int]int{}
	for _, l := range f.opened() {
		statuses[l.Data.Status]++
	}
	return statuses
}

func (f *fileEnv) actions() []string {
	f.t.Helper()
	var out []string
	for _, l := range f.logged() {
		out = append(out, l.Action)
	}
	return out
}

const (
	gitPrefix = "-c core.fsmonitor=false "
	gitShow   = "ls-files --cached --others --exclude-standard -z -- "
)

func TestFiles_a_file_of_the_projects_git_is_read_with_its_path_kept_as_asked_and_logged(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.txt", cartText)
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.txt")

	f.requireJSON(`{"path":"web/cart.txt","kind":"text","text":"package cart\n\n// Carts are kept a day.\n"}`, got, 200)
	require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "web/cart.txt", Status: 200}}}, f.opened(), "expected one file.opened line of the page")
	require.Equal(t, []string{shop + "|" + gitPrefix + "rev-parse --show-toplevel", shop + "|" + gitPrefix + "--literal-pathspecs " + gitShow + "web/cart.txt"}, f.gitCalls(), "expected git asked with argument lists, in the project")
}

func TestFiles_a_path_outside_the_project_is_refused_and_runs_no_git(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(filepath.Dir(shop), "secret.txt", "secret")
	f.ask("s1", shop)

	got := f.open("s1", "../secret.txt")

	f.requireError(got, 403, "../secret.txt is outside "+shop)
	require.Equal(t, []string(nil), f.gitCalls(), "expected no git run")
	require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "../secret.txt", Status: 403}}}, f.opened(), "expected the refusal logged")
}

func TestFiles_a_file_saved_while_git_is_asked_is_answered_409_and_logged_as_409(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.put(shop, "web/cart.go.new", "package saved")
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.go")

	f.requireError(got, 409, "web/cart.go changed while docket was reading it, try again")
	require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "web/cart.go", Status: 409}}}, f.opened(), "expected the refusal logged with 409")
}

func TestFiles_a_file_docket_may_not_show_is_refused_with_its_own_status_and_message(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		setup  func(f *fileEnv, project string)
		path   string
		status int
		want   string
	}{
		{"an absolute path elsewhere", func(_ *fileEnv, _ string) {}, "/etc/hosts", 403, "/etc/hosts is outside {project}"},
		{"a link", func(f *fileEnv, p string) {
			f.put(p, "config/.env", "KEY=1")
			f.link(p, "web/out.txt", "../config/.env")
		}, "web/out.txt", 403, "web/out.txt is a link, and docket does not follow links"},
		{"a link as a middle part", func(f *fileEnv, p string) {
			f.put(p, "real/a.txt", "a")
			f.link(p, "linkdir", "real")
		}, "linkdir/a.txt", 403, "linkdir/a.txt is a link, and docket does not follow links"},
		{"a link under tmp to a file git ignores", func(f *fileEnv, p string) {
			f.put(p, "config/.env", "KEY=1")
			f.link(p, "tmp/out.txt", "../config/.env")
		}, "tmp/out.txt", 403, "tmp/out.txt is a link, and docket does not follow links"},
		{"a missing file", func(_ *fileEnv, _ string) {}, "web/gone.go", 404, "web/gone.go was not found in {project}"},
		{"a directory", func(f *fileEnv, p string) { f.put(p, "web/cart.go", cartText) }, "web", 404, "web was not found in {project}"},
		{"a dotted part under tmp", func(f *fileEnv, p string) { f.put(p, "tmp/.cache/a.txt", "a") }, "tmp/.cache/a.txt", 403, "tmp/.cache/a.txt has a part starting with a dot"},
		{"a dotted file under .dispatch", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", ".dispatch/\n")
			f.put(p, ".dispatch/dk-1/.env", "KEY=1")
		}, ".dispatch/dk-1/.env", 403, ".dispatch/dk-1/.env has a part starting with a dot"},
		{"a link under .dispatch to a file outside the project", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", ".dispatch/\n")
			f.put(filepath.Dir(p), "secret.txt", "secret")
			f.link(p, ".dispatch/dk-1/link.txt", "../../../secret.txt")
		}, ".dispatch/dk-1/link.txt", 403, ".dispatch/dk-1/link.txt is a link, and docket does not follow links"},
		{"a file git ignores", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", "config/.env\n")
			f.put(p, "config/.env", "KEY=1")
		}, "config/.env", 403, "config/.env is not a file git shows in {project}"},
		{"a file inside .git", func(f *fileEnv, p string) { f.put(p, ".git/notes.txt", "notes") }, ".git/notes.txt", 403, ".git/notes.txt is not a file git shows in {project}"},
		{"a file the worktree's git ignores", func(f *fileEnv, p string) {
			f.gitInit(filepath.Join(p, ".claude/worktrees/w"))
			f.put(p, ".claude/worktrees/w/.gitignore", ".env\n")
			f.put(p, ".claude/worktrees/w/.env", "KEY=1")
		}, ".claude/worktrees/w/.env", 403, ".claude/worktrees/w/.env is not a file git shows in {project}/.claude/worktrees/w"},
		{"a worktree that is a plain folder", func(f *fileEnv, p string) { f.put(p, ".claude/worktrees/v/a.md", "A") }, ".claude/worktrees/v/a.md", 403, "{project}/.claude/worktrees/v is not a git work tree"},
		{"a file of 2 MiB", func(f *fileEnv, p string) { f.put(p, "logs/huge.log", strings.Repeat("a", 2097152)) }, "logs/huge.log", 413, "logs/huge.log is 2097152 bytes, over the 1048576 bytes docket shows"},
		{"an ignored file of 2 MiB is not shown before it is too large", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", "logs/\n")
			f.put(p, "logs/huge.log", strings.Repeat("a", 2097152))
		}, "logs/huge.log", 403, "logs/huge.log is not a file git shows in {project}"},
		{"an ignored file that is not text is not shown before it is refused as binary", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", "bin/\n")
			f.put(p, "bin/tool.bin", "\x7fELF\x02\x01\x01\x00\x00\x00")
		}, "bin/tool.bin", 403, "bin/tool.bin is not a file git shows in {project}"},
		{"a missing file under a dotted tmp part", func(f *fileEnv, p string) { f.put(p, "tmp/.cache/a.txt", "a") }, "tmp/.cache/gone.txt", 404, "tmp/.cache/gone.txt was not found in {project}"},
		{"a link under a dotted tmp part", func(f *fileEnv, p string) {
			f.put(p, "web/cart.go", cartText)
			f.link(p, "tmp/.cache/x", "../../web/cart.go")
		}, "tmp/.cache/x", 403, "tmp/.cache/x is a link, and docket does not follow links"},
		{"a file one byte over the cap", func(f *fileEnv, p string) { f.put(p, "logs/big.log", strings.Repeat("a", 1048577)) }, "logs/big.log", 413, "logs/big.log is 1048577 bytes, over the 1048576 bytes docket shows"},
		{"a file holding a NUL", func(f *fileEnv, p string) { f.put(p, "notes/nul.txt", "a\x00b") }, "notes/nul.txt", 415, "notes/nul.txt is not text or an image docket shows"},
		{"a file that is not UTF-8", func(f *fileEnv, p string) { f.put(p, "notes/bad.txt", "ab\xff\xfecd") }, "notes/bad.txt", 415, "notes/bad.txt is not text or an image docket shows"},
		{"an executable", func(f *fileEnv, p string) { f.put(p, "bin/tool.bin", "\x7fELF\x02\x01\x01\x00\x00\x00") }, "bin/tool.bin", 415, "bin/tool.bin is not text or an image docket shows"},
		{"a BMP image", func(f *fileEnv, p string) {
			f.put(p, "img/shot.bmp", "BM\x1e\x00\x00\x00\x00\x00\x00\x00\x1a\x00\x00\x00")
		}, "img/shot.bmp", 415, "img/shot.bmp is not text or an image docket shows"},
		{"a PNG one byte over the cap", func(f *fileEnv, p string) {
			f.put(p, "img/big.png", pngBytes+strings.Repeat("a", 1048577-len(pngBytes)))
		}, "img/big.png", 413, "img/big.png is 1048577 bytes, over the 1048576 bytes docket shows"},
		{"a PNG of 40000001 pixels", func(f *fileEnv, p string) { f.put(p, "img/wide.png", pngSized(40000001, 1)) }, "img/wide.png", 413, "img/wide.png is 40000001 by 1 pixels, over the 40 megapixel limit docket shows"},
		{"a PNG of 42 megapixels", func(f *fileEnv, p string) { f.put(p, "img/huge.png", pngSized(7000, 6000)) }, "img/huge.png", 413, "img/huge.png is 7000 by 6000 pixels, over the 40 megapixel limit docket shows"},
		{"a PNG of 23000 by 23000 pixels named like text", func(f *fileEnv, p string) { f.put(p, "img/huge.txt", pngSized(23000, 23000)) }, "img/huge.txt", 413, "img/huge.txt is 23000 by 23000 pixels, over the 40 megapixel limit docket shows"},
		{"a JPEG of 42 megapixels", func(f *fileEnv, p string) { f.put(p, "img/huge.jpg", jpegSized(7000, 6000)) }, "img/huge.jpg", 413, "img/huge.jpg is 7000 by 6000 pixels, over the 40 megapixel limit docket shows"},
		{"a GIF of 42 megapixels", func(f *fileEnv, p string) { f.put(p, "img/huge.gif", gifSized(7000, 6000)) }, "img/huge.gif", 413, "img/huge.gif is 7000 by 6000 pixels, over the 40 megapixel limit docket shows"},
		{"a lossy WebP of 40008000 pixels", func(f *fileEnv, p string) { f.put(p, "img/huge.webp", webpLossy(8000, 5001)) }, "img/huge.webp", 413, "img/huge.webp is 8000 by 5001 pixels, over the 40 megapixel limit docket shows"},
		{"a lossless WebP of 40008000 pixels", func(f *fileEnv, p string) { f.put(p, "img/huge.webp", webpLossless(8000, 5001)) }, "img/huge.webp", 413, "img/huge.webp is 8000 by 5001 pixels, over the 40 megapixel limit docket shows"},
		{"an extended WebP of 40008000 pixels", func(f *fileEnv, p string) { f.put(p, "img/huge.webp", webpExtended(8000, 5001)) }, "img/huge.webp", 413, "img/huge.webp is 8000 by 5001 pixels, over the 40 megapixel limit docket shows"},
		{"an extended WebP at its widest 24-bit side", func(f *fileEnv, p string) { f.put(p, "img/wide.webp", webpExtended(16777216, 3)) }, "img/wide.webp", 413, "img/wide.webp is 16777216 by 3 pixels, over the 40 megapixel limit docket shows"},
		{"a PNG cut off inside its header", func(f *fileEnv, p string) { f.put(p, "img/cut.png", pngSized(1, 1)[:20]) }, "img/cut.png", 415, "img/cut.png is not text or an image docket shows"},
		{"a PNG holding only its signature", func(f *fileEnv, p string) { f.put(p, "img/sig.png", "\x89PNG\r\n\x1a\n") }, "img/sig.png", 415, "img/sig.png is not text or an image docket shows"},
		{"a JPEG holding only its start", func(f *fileEnv, p string) { f.put(p, "img/cut.jpg", "\xff\xd8\xff") }, "img/cut.jpg", 415, "img/cut.jpg is not text or an image docket shows"},
		{"a GIF holding only its signature", func(f *fileEnv, p string) { f.put(p, "img/cut.gif", "GIF89a\x01\x00") }, "img/cut.gif", 415, "img/cut.gif is not text or an image docket shows"},
		{"a WebP cut off inside its RIFF header", func(f *fileEnv, p string) {
			f.put(p, "img/cut.webp", "RIFF\x1a\x00\x00\x00WEBPVP8 \x0e\x00\x00\x00\x30\x01")
		}, "img/cut.webp", 415, "img/cut.webp is not text or an image docket shows"},
		{"a lossy WebP with a bad start code", func(f *fileEnv, p string) {
			f.put(p, "img/bad.webp", "RIFF\x16\x00\x00\x00WEBPVP8 \x0a\x00\x00\x00\x30\x01\x00\x9d\x01\x2b\x01\x00\x01\x00")
		}, "img/bad.webp", 415, "img/bad.webp is not text or an image docket shows"},
		{"a lossless WebP with a bad signature", func(f *fileEnv, p string) {
			f.put(p, "img/bad.webp", "RIFF\x11\x00\x00\x00WEBPVP8L\x05\x00\x00\x00\x2e\x00\x00\x00\x00")
		}, "img/bad.webp", 415, "img/bad.webp is not text or an image docket shows"},
		{"an extended WebP cut off inside its size", func(f *fileEnv, p string) {
			f.put(p, "img/cut.webp", "RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00\x07\x00")
		}, "img/cut.webp", 415, "img/cut.webp is not text or an image docket shows"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			c.setup(f, shop)
			f.ask("s1", shop)
			path := strings.ReplaceAll(c.path, "{project}", shop)

			got := f.open("s1", path)

			f.requireError(got, c.status, strings.ReplaceAll(c.want, "{project}", shop))
			require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: path, Status: c.status}}}, f.opened(), "expected the refusal logged with its status")
		})
	}
}

func TestFiles_a_file_git_does_not_list_is_shown_from_tmp_from_dispatch_and_from_a_worktree_and_a_path_under_the_project_is_kept_as_asked(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(f *fileEnv, project string)
		path  string
		want  string
	}{
		{"a file under tmp that the project ignores", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", "tmp/\n.claude/\n")
			f.put(p, "tmp/story.md", "Story")
		}, "tmp/story.md", "Story"},
		{"a file under .dispatch that the project ignores", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", ".dispatch/\n")
			f.put(p, ".dispatch/dk-1-overview/ledger.md", "Ledger")
		}, ".dispatch/dk-1-overview/ledger.md", "Ledger"},
		{"an untracked file of a worktree that the project ignores", func(f *fileEnv, p string) {
			f.put(p, ".gitignore", "tmp/\n.claude/\n")
			f.gitInit(filepath.Join(p, ".claude/worktrees/w"))
			f.put(p, ".claude/worktrees/w/web/new.txt", "package new")
		}, ".claude/worktrees/w/web/new.txt", "package new"},
		{"an absolute path under the project", func(f *fileEnv, p string) { f.put(p, "web/cart.txt", cartText) }, "{project}/web/cart.txt", cartText},
		{"a text file named like an image", func(f *fileEnv, p string) { f.put(p, "img/notes.png", "just words\n") }, "img/notes.png", "just words\n"},
		{"an SVG of valid UTF-8", func(f *fileEnv, p string) {
			f.put(p, "img/logo.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"><title>Logó</title></svg>\n")
		}, "img/logo.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"><title>Logó</title></svg>\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			c.setup(f, shop)
			f.ask("s1", shop)
			path := strings.ReplaceAll(c.path, "{project}", shop)

			got := f.open("s1", path)

			want, err := json.Marshal(map[string]string{"path": path, "kind": "text", "text": c.want})
			require.NoError(t, err, "expected the wanted body to marshal")
			f.requireJSON(string(want), got, 200)
		})
	}
}

// The 1 by 1 images the shown cases use; each has a header that decodes.
var (
	pngBytes  = pngSized(1, 1)
	jpegBytes = jpegSized(1, 1)
	gifBytes  = gifSized(1, 1)
	webpBytes = webpLossy(1, 1)
)

func TestFiles_an_image_is_answered_as_base64_with_the_type_read_from_its_content(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		path    string
		content string
		mime    string
		// gitignore is the project's .gitignore, written only when set.
		gitignore string
	}{
		{"a PNG", "img/shot.png", pngBytes, "image/png", ""},
		{"a JPEG", "img/shot.jpg", jpegBytes, "image/jpeg", ""},
		{"a GIF", "img/shot.gif", gifBytes, "image/gif", ""},
		{"a WebP", "img/shot.webp", webpBytes, "image/webp", ""},
		{"a PNG named like text", "img/shot.txt", pngBytes, "image/png", ""},
		{"a PNG under .dispatch that the project ignores", ".dispatch/dk-1-overview/feature/page.png", pngBytes, "image/png", ".dispatch/\n"},
		{"a lossless WebP", "img/lossless.webp", webpLossless(1, 1), "image/webp", ""},
		{"an extended WebP", "img/extended.webp", webpExtended(1, 1), "image/webp", ""},
		{"a PNG of exactly 40000000 pixels", "img/wide.png", pngSized(40000000, 1), "image/png", ""},
		{"a JPEG of exactly 40000000 pixels", "img/full.jpg", jpegSized(8000, 5000), "image/jpeg", ""},
		{"a GIF of exactly 40000000 pixels", "img/full.gif", gifSized(8000, 5000), "image/gif", ""},
		{"a lossy WebP of exactly 40000000 pixels", "img/full.webp", webpLossy(8000, 5000), "image/webp", ""},
		{"a lossless WebP of exactly 40000000 pixels", "img/full-lossless.webp", webpLossless(8000, 5000), "image/webp", ""},
		{"an extended WebP of exactly 40000000 pixels", "img/full-extended.webp", webpExtended(8000, 5000), "image/webp", ""},
		{"a lossy WebP at its largest 14-bit side", "img/tall.webp", webpLossy(16383, 1), "image/webp", ""},
		{"an extended WebP at its widest 24-bit side", "img/wide.webp", webpExtended(16777216, 2), "image/webp", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.putIfSet(shop, ".gitignore", c.gitignore)
			f.put(shop, c.path, c.content)
			f.ask("s1", shop)

			got := f.open("s1", c.path)

			body := f.requireShown(got)
			data, err := base64.StdEncoding.DecodeString(body.Data)
			require.NoError(t, err, "expected data to be base64, got %q", body.Data)
			require.Equal(t, c.path, body.Path, "expected the path as asked")
			require.Equal(t, "image", body.Kind, "expected the image kind")
			require.Equal(t, c.mime, body.Type, "expected the type read from the content")
			require.Equal(t, c.content, string(data), "expected the file's bytes")
			require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: c.path, Status: 200}}}, f.opened(), "expected the image logged as a shown file")
		})
	}
}

func TestFiles_a_file_of_exactly_the_cap_is_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "logs/full.log", strings.Repeat("a", 1048576))
	f.ask("s1", shop)

	got := f.open("s1", "logs/full.log")

	body := f.requireShown(got)
	size := len(body.Text)
	require.Equal(t, 1048576, size, "expected the whole file's text")
}

func TestFiles_a_worktree_file_is_asked_of_the_worktrees_git_with_the_path_below_it(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	w := filepath.Join(shop, ".claude/worktrees/w")
	f.gitInit(w)
	f.put(w, "web/new.go", "package new")
	f.ask("s1", shop)

	got := f.open("s1", ".claude/worktrees/w/web/new.go")

	require.Equal(t, 200, got.status, "expected the worktree file to be shown")
	require.Contains(t, f.gitCalls(), w+"|"+gitPrefix+"--literal-pathspecs "+gitShow+"web/new.go", "expected git asked in the worktree for the path below it")
}

func TestFiles_a_request_is_refused_before_any_git_runs_when_its_form_session_path_or_file_is_wrong(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "real/a.txt", "a")
	f.link(shop, "linkdir", "real")
	f.put(shop, "tmp/.cache/a.txt", "a")
	f.put(shop, "web/cart.go", cartText)
	f.gitInit(filepath.Join(shop, ".claude/worktrees/w"))
	f.ask("s1", shop)

	noPage := f.do("GET", filesURL("s1", "web/cart.go"), "", "")
	empty := f.open("s1", "")
	badPathUnknownSession := f.open("s9", "")
	unknown := f.open("s9", "web/cart.go")
	outside := f.open("s1", "../x")
	missing := f.open("s1", "web/gone.go")
	link := f.open("s1", "linkdir/a.txt")
	directory := f.open("s1", "web")
	dotted := f.open("s1", "tmp/.cache/a.txt")
	worktreeMissing := f.open("s1", ".claude/worktrees/w/none.go")

	f.requireError(noPage, 400, "missing Docket-Page header")
	f.requireError(empty, 400, "path is not a file path")
	f.requireError(badPathUnknownSession, 400, "path is not a file path")
	f.requireError(unknown, 404, "s9 is not a session on the docket")
	f.requireError(outside, 403, "../x is outside "+shop)
	f.requireError(missing, 404, "web/gone.go was not found in "+shop)
	f.requireError(link, 403, "linkdir/a.txt is a link, and docket does not follow links")
	f.requireError(directory, 404, "web was not found in "+shop)
	f.requireError(dotted, 403, "tmp/.cache/a.txt has a part starting with a dot")
	f.requireError(worktreeMissing, 404, ".claude/worktrees/w/none.go was not found in "+shop)
	require.Equal(t, []string(nil), f.gitCalls(), "expected no git run before the area step")
}

func TestFiles_only_a_request_that_names_a_session_on_the_board_is_logged(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.ask("s1", shop)

	f.do("GET", filesURL("s1", "web/cart.go"), "", "")
	f.open("s1", "")
	f.open("s1", "a\x00b")
	f.open("s9", "web/cart.go")

	require.Equal(t, []string{"asks.posted"}, f.actions(), "expected no file.opened line for a 400 or an unknown session")
}

func TestFiles_a_project_that_is_not_a_work_tree_shows_nothing_outside_its_tmp_and_dispatch_folders(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	notes := f.plainProject("notes")
	f.put(notes, "plans/a.md", "Plan A")
	f.put(notes, "tmp/b.md", "Plan B")
	f.put(notes, ".dispatch/dk-1-overview/ledger.md", "Ledger")
	f.ask("s2", notes)

	plain := f.open("s2", "plans/a.md")
	tmp := f.open("s2", "tmp/b.md")
	dispatch := f.open("s2", ".dispatch/dk-1-overview/ledger.md")

	f.requireError(plain, 403, notes+" is not a git work tree")
	f.requireJSON(`{"path":"tmp/b.md","kind":"text","text":"Plan B"}`, tmp, 200)
	f.requireJSON(`{"path":".dispatch/dk-1-overview/ledger.md","kind":"text","text":"Ledger"}`, dispatch, 200)
}

func TestFiles_a_project_that_is_not_a_directory_is_refused_and_logged(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	gone := filepath.Join(f.root, "projects", "gone")
	f.ask("s1", gone)

	got := f.open("s1", "web/cart.go")

	require.Equal(t, 403, got.status, "expected a project that is no directory to be refused with 403")
	require.Contains(t, got.body, gone, "expected the refusal to name the project")
	require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: gone, Path: "web/cart.go", Status: 403}}}, f.opened(), "expected the refusal logged")
	require.Equal(t, []string(nil), f.gitCalls(), "expected no git run")
}

func TestFiles_a_log_that_cannot_be_written_answers_500_and_not_the_file(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)
	f.log.fail = true

	got := f.open("s1", "web/cart.go")

	f.requireError(got, 500, "cannot write the log")
	require.Contains(t, f.stderr.String(), "disk full", "expected the cause on the stderr option")
}

func TestFiles_a_git_failure_answers_502_without_its_stderr_and_logs_the_first_line_of_it(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.put(shop, ".gitfail", "fatal: boom\nsecond line\n")
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.go")

	f.requireError(got, 502, "git could not list the files in "+shop)
	require.NotContains(t, got.body, "boom", "expected the response to hold nothing of git's stderr")
	require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "web/cart.go", Status: 502, GitError: "fatal: boom"}}}, f.opened(), "expected the failure logged with git's first stderr line")
}

func TestFiles_a_git_failure_without_stderr_answers_the_same_502_and_is_written_to_the_servers_stderr(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.put(shop, ".gitfail", "")
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.go")

	f.requireError(got, 502, "git could not list the files in "+shop)
	require.Contains(t, f.stderr.String(), "git", "expected the failure on the stderr option")
}

func TestFiles_a_git_that_outlasts_its_time_limit_answers_502(t *testing.T) {
	t.Parallel()
	f := startFilesWithTimeout(t, 300*time.Millisecond)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.put(shop, ".gitslow", "")
	f.ask("s1", shop)

	got := f.open("s1", "web/cart.go")

	f.requireError(got, 502, "git did not answer in time")
}

func TestFiles_a_git_run_ended_by_the_reader_breaking_off_writes_nothing_to_stderr(t *testing.T) {
	t.Parallel()
	f := startWatchedFiles(t)
	_, breakOff := f.readHeldByGit()

	breakOff()

	requireClosed(t, f.served, "expected the file request to end")
	require.Empty(t, f.stderr.String(), "expected nothing on stderr")
}

func TestFiles_a_fifth_read_is_refused_with_503_after_the_checks_that_precede_the_slot(t *testing.T) {
	t.Parallel()
	f := startFilesWithTimeout(t, 10*time.Second)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.put(shop, ".gitblock", "")
	f.ask("s1", shop)
	gone := filepath.Join(f.root, "projects", "gone")
	f.ask("s2", gone)
	reads := f.openSeveral(4, "s1", "web/cart.go")
	f.awaitGitCalls(4)

	outside := f.open("s1", "../x")
	noProject := f.open("s2", "web/cart.go")
	busy := f.open("s1", "web/cart.go")
	f.put(shop, ".release", "")

	f.requireError(outside, 403, "../x is outside "+shop)
	f.requireError(noProject, 403, gone+" is not a directory")
	f.requireError(busy, 503, "too many files are being read, try again")
	require.Equal(t, []int{200, 200, 200, 200}, statusesOf(reads), "expected each read that held a slot to be answered")
	require.Equal(t, map[int]int{200: 4, 403: 2, 503: 1}, f.openedStatuses(), "expected each answer logged with its status, the 503 too")
}

// openInTurn reads the file n times, one after the other, and lists the
// statuses.
func (f *fileEnv) openInTurn(n int, session, path string) []int {
	f.t.Helper()
	var statuses []int
	for range n {
		statuses = append(statuses, f.openWithin(3*time.Second, session, path, "expected the read to be refused at once").status)
	}
	return statuses
}

func TestFiles_a_read_refused_after_it_took_a_slot_frees_it(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		setup  func(t *testing.T, f *fileEnv, project string)
		path   string
		status int
	}{
		{"a named pipe under tmp", func(t *testing.T, _ *fileEnv, p string) {
			t.Helper()
			pipe := filepath.Join(p, "tmp", "pipe.txt")
			require.NoError(t, os.MkdirAll(filepath.Dir(pipe), 0o755), "expected the pipe's folder to be made")
			require.NoError(t, syscall.Mkfifo(pipe, 0o644), "expected the pipe to be made")
			t.Cleanup(func() { freePipe(t, pipe) })
		}, "tmp/pipe.txt", 415},
		{"a missing file", func(t *testing.T, _ *fileEnv, _ string) { t.Helper() }, "web/gone.go", 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := startFiles(t)
			shop := f.project("shop")
			f.put(shop, "web/cart.go", cartText)
			c.setup(t, f, shop)
			f.ask("s1", shop)

			refused := f.openInTurn(5, "s1", c.path)
			later := f.open("s1", "web/cart.go")

			require.Equal(t, []int{c.status, c.status, c.status, c.status, c.status}, refused, "expected each read to be refused, none as busy")
			require.Equal(t, 200, later.status, "expected a later read to find a slot free")
		})
	}
}

func TestFiles_a_path_outside_a_project_that_is_not_a_directory_is_refused_as_outside(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	gone := filepath.Join(f.root, "projects", "gone")
	f.ask("s1", gone)

	got := f.open("s1", "../x")

	f.requireError(got, 403, "../x is outside "+gone)
}

// skipAsRoot skips the test for root, which the permissions of a file do not
// stop.
func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root enters any folder and opens any file")
	}
}

func TestFiles_a_folder_of_the_path_that_cannot_be_entered_answers_500_with_the_reason_and_not_a_retry(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/locked/out.txt", "plain")
	locked := filepath.Join(shop, "tmp/locked")
	require.NoError(t, os.Chmod(locked, 0), "expected the folder to be locked")
	t.Cleanup(func() { require.NoError(t, os.Chmod(locked, 0o755), "expected the folder to be unlocked") })
	f.ask("s1", shop)

	got := f.open("s1", "tmp/locked/out.txt")

	require.Equal(t, 500, got.status, "expected the status of a folder that cannot be entered")
	require.True(t, strings.HasPrefix(got.body, `{"error":"cannot look at tmp/locked/out.txt in `+shop+`: `), "expected the error to name the path and the project, got %s", got.body)
	require.Contains(t, got.body, "permission denied", "expected the error to give the reason")
	require.Equal(t, []openedLine{{Session: "p1", Data: openedData{Session: "s1", Project: shop, Path: "tmp/locked/out.txt", Status: 500}}}, f.opened(), "expected the refusal logged with 500")
}

func TestFiles_a_file_that_cannot_be_opened_answers_500_with_the_reason(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, "tmp/locked.txt", "plain")
	require.NoError(t, os.Chmod(filepath.Join(shop, "tmp/locked.txt"), 0), "expected the file to be locked")
	f.ask("s1", shop)

	got := f.open("s1", "tmp/locked.txt")

	f.requireError(got, 500, "cannot open tmp/locked.txt: openat locked.txt: permission denied")
}

// logEntry is one line for appendLines to write.
type logEntry struct {
	session, action string
	data            any
}

func appendLines(t *testing.T, l *log.Log, entries ...logEntry) {
	t.Helper()
	for _, e := range entries {
		_, err := l.Append(e.session, e.action, e.data)
		require.NoError(t, err, "expected the %s line to be appended", e.action)
	}
}

func TestFiles_the_server_starts_on_a_log_holding_an_opened_file(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	posted := jsontext.Value(`{"project":"/work/shop","source":"story-1","briefing":"` + briefing + `","asks":[{"id":"c1","question":"Which port?","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}]}`)
	appendLines(t, l,
		logEntry{"s1", "asks.posted", posted},
		logEntry{"p1", "file.opened", map[string]any{"session": "s1", "project": "/work/shop", "path": "web/cart.go", "status": 200}},
		logEntry{"p1", "card.answered", map[string]string{"card": "c1", "answer": "8080"}},
	)

	e := start(t, path)

	e.requireJSON(boardWith(3, map[string]any{
		"sessions": jsontext.Value(`[{"session":"s1","project":"/work/shop","cards":[` +
			`{"id":"c1","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":` + para(briefing) + `,"kind":"","question":"Which port?","options":["8080","9090"],` +
			`"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":` + para("It is free on every machine.") + `,"details":[{"title":"Today","body":"We log everything at info.","bodyDoc":` + para("We log everything at info.") + `}],` +
			`"status":"answered","answer":"8080"}]}]`),
		"undo": "c1",
	}),
		e.board(), 200)
}

func TestFiles_a_file_git_does_not_list_is_refused_and_a_dotted_path_git_lists_is_shown(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	f.put(shop, ".gitignore", "build/\n")
	f.put(shop, "build/out.txt", "out")
	f.put(shop, ".github/ci.yml", "on: push\n")
	f.ask("s1", shop)

	ignored := f.open("s1", "build/out.txt")
	dotted := f.open("s1", ".github/ci.yml")

	f.requireError(ignored, 403, "build/out.txt is not a file git shows in "+shop)
	f.requireJSON(`{"path":".github/ci.yml","kind":"text","text":"on: push\n"}`, dotted, 200)
}

func TestFiles_a_named_pipe_under_tmp_is_refused_at_once_as_not_text(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	pipe := filepath.Join(shop, "tmp", "pipe.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(pipe), 0o755), "expected the pipe's folder to be made")
	require.NoError(t, syscall.Mkfifo(pipe, 0o644), "expected the pipe to be made")
	t.Cleanup(func() { freePipe(t, pipe) })
	f.ask("s1", shop)

	got := f.openWithin(3*time.Second, "s1", "tmp/pipe.txt", "expected the pipe to be refused at once")

	f.requireError(got, 415, "tmp/pipe.txt is not text or an image docket shows")
}

func TestFiles_a_project_inside_a_work_tree_shows_its_own_files(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	parent := f.project("parent")
	sub := filepath.Join(parent, "sub")
	f.put(sub, "web/a.txt", "package a")
	f.ask("s1", sub)

	got := f.open("s1", "web/a.txt")

	f.requireJSON(`{"path":"web/a.txt","kind":"text","text":"package a"}`, got, 200)
}

func TestFiles_a_worktree_reached_through_a_linked_project_path_is_its_own_work_tree(t *testing.T) {
	t.Parallel()
	f := startFiles(t)
	shop := f.project("shop")
	w := filepath.Join(shop, ".claude/worktrees/w")
	f.gitInit(w)
	f.put(w, "web/new.txt", "package new")
	alias := filepath.Join(f.root, "alias")
	require.NoError(t, os.Symlink(filepath.Join(f.root, "projects"), alias), "expected the link to the projects to be made")
	viaLink := filepath.Join(alias, "shop")
	f.ask("s1", viaLink)

	got := f.open("s1", ".claude/worktrees/w/web/new.txt")

	f.requireJSON(`{"path":".claude/worktrees/w/web/new.txt","kind":"text","text":"package new"}`, got, 200)
}

// gateWriter holds back the answer until release is closed, telling entered
// when it starts to answer.
type gateWriter struct {
	http.ResponseWriter

	entered chan<- struct{}
	release <-chan struct{}
	once    sync.Once
}

func (g *gateWriter) gate() {
	g.once.Do(func() { g.entered <- struct{}{} })
	<-g.release
}

func (g *gateWriter) WriteHeader(status int) {
	g.gate()
	g.ResponseWriter.WriteHeader(status)
}

func (g *gateWriter) Write(b []byte) (int, error) {
	g.gate()
	return g.ResponseWriter.Write(b)
}

// requireEntered takes n signals from entered, waiting up to d for each.
func requireEntered(t *testing.T, entered <-chan struct{}, n int, d time.Duration) {
	t.Helper()
	for i := range n {
		select {
		case <-entered:
		case <-time.After(d):
			require.FailNow(t, fmt.Sprintf("expected %d reads to reach the writing of their answers, got %d", n, i))
		}
	}
}

func TestFiles_a_read_holds_its_slot_until_its_answer_is_written(t *testing.T) {
	t.Parallel()
	// One signal from each of the four reads that can hold a slot; the fifth,
	// of another path, does not pass the gate. A writer that found it full
	// would block.
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	var releaseOnce sync.Once
	open := func() { releaseOnce.Do(func() { close(release) }) }
	f := startFilesWrapped(t, 5*time.Second, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/files" && r.URL.Query().Get("path") == "web/cart.go" {
				w = &gateWriter{ResponseWriter: w, entered: entered, release: release}
			}
			h.ServeHTTP(w, r)
		})
	})
	t.Cleanup(open)
	shop := f.project("shop")
	f.put(shop, "web/cart.go", cartText)
	f.ask("s1", shop)
	reads := f.openSeveral(4, "s1", "web/cart.go")
	requireEntered(t, entered, 4, 5*time.Second)

	busy := f.open("s1", "web/other.go")
	open()

	f.requireError(busy, 503, "too many files are being read, try again")
	require.Equal(t, []int{200, 200, 200, 200}, statusesOf(reads), "expected each read that held a slot to be answered")
}
