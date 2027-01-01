// Black-box budget: a start that opens a tab whose session reports in and shows
// on the board is the happy path of the start boundary, and a tab rex cannot
// open (the first row of the rex failures) is the unhappy path. Each further
// rule is one test: the projects list and the mode beside it, the tab label and
// mode, creating the rex session, resends, finding the tab an earlier try left,
// a start with no change id, refusals, the time limit and the page's, the log
// write, linking a session, the board and replaying the log, and two are of a
// start whose body stalls. Which mode each operating system has is tested in
// internal/session.
// e2e/sessions/start.spec.ts starts the server
// with the -rex and -workspace flags and checks their effect; only their default
// values are untested outside the help text, in cmd/docket/main_test.go.
//
// rex is a stand-in shell script, testdata/rex, whose header says how it
// behaves. It records the arguments of every call. In its directory, a
// "fail-ls", "fail-new", "fail-window" or "fail-window-ls" file holds the stderr
// text of that failing call, with exit status 1 or, for "window ls", the one in
// "window-ls-status", and "refuse-window" holds a text that fails each "window
// new" with it among its arguments. "window new" opens its window and then does
// not answer with a "hang-window" file, fails with the text of a "fail-opened"
// one or names no window with a "no-window-id" one. With a "window-breaks-ls"
// file its text is that of the "window ls" calls from the first "window new" on.
// "ls.json" replaces the session list, "hold-ls" keeps "ls" running until it is
// removed, "slow-ls" makes ls outlast the server's rex time limit, "delay" holds
// the seconds each call takes and "hold" keeps "window new" running until it is
// removed. A "fail-close" file holds the stderr text of a failing "window
// close", with exit status 1 or the one in "close-status"; "hold-close" keeps it
// running until it is removed. A "blocks.json" file replaces the output of
// "block ls"; a "fail-block-ls" file holds its stderr text, with exit status 1
// or the one in "block-ls-status"; "hold-block-ls" keeps it running until it is
// removed. With a "hang" file a call adds its process id to "pids" and never
// answers; with a "child" file it starts a child in its process group, adds the
// child's id to "pids" and waits for it.

package server_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/server"
	"docket/internal/testsetup"
)

const firstPrompt = "/workflow:majordomo fix the flaky test"

var tabLabelPattern = regexp.MustCompile(`^[a-z]+-[a-z]+-[0-9a-f]{4}$`)

// sessionIDPattern is a version 4 UUID, which claude takes as a session id.
var sessionIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// anyID stands in rexCalls for a session id that begins with the digits of its
// tab's label.
const anyID = "<session id>"

// rexEnv is a server with the stand-in rex, a home folder and a workspace
// folder under it that holds the project "docket".
type rexEnv struct {
	*env

	// root is the temporary directory that holds every other one.
	root string
	// home is the server's home folder.
	home      string
	workspace string
	// rex is the stand-in's directory.
	rex   string
	setup rexSetup
	// docket is the server last started.
	docket *server.Server
	// requests are the goroutines of the requests sent off the test's goroutine.
	requests sync.WaitGroup
}

// Close waits for the requests sent off the test's goroutine.
func (e *rexEnv) Close() { e.requests.Wait() }

// rexSetup is what a rexEnv hands its server.
type rexSetup struct {
	home      string
	workspace string
	rex       server.Rex
	git       server.Git
	logDir    string
	stderr    io.Writer
	// sessions is the folder of the session files, "" for none.
	sessions string
	// bd is the server's bd, a program that does not exist when its path is
	// blank, so no test runs the real one.
	bd server.Bd
	// logNow dates the log's lines, nil for the system's time.
	logNow func() time.Time
	// opts are further options of the server.
	opts []server.Option
}

// startRex starts a server whose rex is the stand-in, after change has altered
// the setup.
func startRex(t *testing.T, change ...func(*rexSetup)) *rexEnv {
	t.Helper()
	root := t.TempDir()
	e := &rexEnv{env: &env{t: t, path: filepath.Join(root, "log.jsonl")}, root: root, home: filepath.Join(root, "home"), rex: filepath.Join(root, "rex")}
	e.workspace = filepath.Join(e.home, "workspace")
	e.mkdir(filepath.Join(e.workspace, "docket"))
	e.mkdir(e.rex)
	testsetup.LinkStandInRex(t, e.rex)
	e.reports = filepath.Join(root, "reports")
	e.setup = rexSetup{home: e.home, workspace: e.workspace, git: pathGit,
		rex: server.Rex{Path: filepath.Join(e.rex, "rex"), Limit: 8 * time.Second}}
	for _, c := range change {
		c(&e.setup)
	}
	e.serve()
	return e
}

// serve starts a server on the env's log with its setup.
func (e *rexEnv) serve() {
	e.t.Helper()
	l, err := openLog(e.path, e.setup.logNow)
	if err != nil {
		e.t.Fatal(err)
	}
	e.log = &failingLog{Log: l}
	e.srv = httptest.NewTestServer(e.t, nil)
	e.clock = &testClock{}
	bd, err := filepath.Abs(filepath.Join("testdata", "no-bd"))
	if err != nil {
		e.t.Fatal(err)
	}
	run := server.Bd{Path: bd, Limit: pathBd.Limit}
	if e.setup.bd.Path != "" {
		run = e.setup.bd
	}
	h, err := server.New(e.log, e.clock, docketURL, e.reports, run, e.setup.git, e.setup.rex, http.DefaultClient,
		append([]server.Option{server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(e.srv)}),
			server.WithHome(e.setup.home), server.WithWorkspace(e.setup.workspace), server.WithLogDir(e.setup.logDir), server.WithStderr(e.setup.stderr), server.WithSessionsDir(e.setup.sessions)}, e.setup.opts...)...)
	if err != nil {
		e.t.Fatalf("expected the server to start: %v", err)
	}
	e.docket = h
	e.srv.Config.Handler = h
	startServer(e.srv)
	e.stop, e.stopping = sync.OnceFunc(h.Close), h.Stopping
	e.t.Cleanup(e.stop)
	e.t.Cleanup(e.srv.Close)
}

func openLog(path string, now func() time.Time) (*log.Log, error) {
	if now == nil {
		return log.Open(path, func(int, int) {})
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	return log.New(file, raw, now, func(int, int) {})
}

func (e *rexEnv) restarted() {
	e.t.Helper()
	e.srv.Close()
	e.serve()
}

// mkdir makes dir, which must be in the temporary directory.
func (e *rexEnv) mkdir(dir string) {
	e.t.Helper()
	rel, err := filepath.Rel(e.root, dir)
	require.NoError(e.t, err, "expected %s to be in the temporary directory", dir)
	require.True(e.t, filepath.IsLocal(rel), "expected %s to be in the temporary directory", dir)
	require.NoError(e.t, os.MkdirAll(filepath.Join(e.root, rel), 0o755), "expected %s to be made", dir)
}

// standIn writes a file that steers the stand-in rex.
func (e *rexEnv) standIn(name, content string) {
	e.t.Helper()
	writeFile(e.t, filepath.Join(e.rex, name), content)
}

func (e *rexEnv) removeStandIn(name string) {
	e.t.Helper()
	if err := os.Remove(filepath.Join(e.rex, name)); err != nil {
		e.t.Fatal(err)
	}
}

// rexCalls lists the arguments of each call of the stand-in, in order, with
// anyID for each session id that is as it should be.
func (e *rexEnv) rexCalls() [][]string {
	e.t.Helper()
	calls, err := e.readRexCalls()
	require.NoError(e.t, err, "expected the rex calls to be read")
	return calls
}

// readRexCalls is rexCalls that is safe to call off the test's goroutine.
func (e *rexEnv) readRexCalls() ([][]string, error) {
	calls, err := e.readRawRexCalls()
	for _, c := range calls {
		i := slices.Index(c, "--session-id") + 1
		if i == 0 || i == len(c) {
			continue
		}
		digits := c[4][strings.LastIndex(c[4], "-")+1:]
		if sessionIDPattern.MatchString(c[i]) && strings.HasPrefix(c[i], digits) {
			c[i] = anyID
		}
	}
	return calls, err
}

// sessionIDs is the session id of each tab rex was asked to open.
func (e *rexEnv) sessionIDs() []string {
	e.t.Helper()
	calls, err := e.readRawRexCalls()
	require.NoError(e.t, err, "expected the rex calls to be read")
	var ids []string
	for _, c := range calls {
		if i := slices.Index(c, "--session-id"); i >= 0 {
			ids = append(ids, c[i+1])
		}
	}
	return ids
}

// readRawRexCalls is readRexCalls with the session ids as rex got them.
func (e *rexEnv) readRawRexCalls() ([][]string, error) {
	raw, err := os.ReadFile(filepath.Join(e.rex, "calls"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var calls [][]string
	for c := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\x1e"), "\x1e") {
		calls = append(calls, strings.Split(strings.TrimSuffix(c, "\x1f"), "\x1f"))
	}
	return calls, nil
}

// commands is the first two arguments of each rex call.
func (e *rexEnv) commands() []string {
	e.t.Helper()
	return commandsOf(e.rexCalls())
}

func commandsOf(calls [][]string) []string {
	var commands []string
	for _, c := range calls {
		commands = append(commands, strings.Join(c[:min(2, len(c))], " "))
	}
	return commands
}

func (e *rexEnv) awaitCommand(command string) {
	e.t.Helper()
	var seen testsetup.LastSeen
	var failed error
	require.Eventually(e.t, func() bool {
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		var calls [][]string
		calls, failed = e.readRexCalls()
		commands := commandsOf(calls)
		seen.Set("%q", commands)
		return failed != nil || slices.Contains(commands, command)
	}, 5*time.Second, 10*time.Millisecond, "expected rex to be asked %q, got %s", command, &seen)
	require.NoError(e.t, failed, "expected the rex calls to be read")
}

// windowArgs is what rex is asked for a tab running claude on model, on Claude
// Code's own default for "".
func windowArgs(tabLabel, dir, mode, model, prompt string) []string {
	args := []string{"window", "new", "-s", "docket", tabLabel, "-c", dir, "--focus=false", "--json",
		"--env", "DOCKET_START_ON=1", "--env", "DOCKET_FIRST_PROMPT=" + prompt, "--env", "DOCKET_TAB=" + tabLabel,
		"--env", "DOCKET_URL=" + docketURL, "--", "claude", "--permission-mode", mode,
		"--settings", `{"permissions":{"denyInsteadOfPrompting":true}}`, "--session-id", anyID}
	if model != "" {
		args = append(args, "--model", model)
	}
	return append(args, "-n", tabLabel)
}

var windowListArgs = []string{"window", "ls", "-s", "docket", "--json"}

func startRequest(change, project, mode, prompt string) request {
	return changed(change, pageRequest("/api/sessions/start", mustJSONString(map[string]string{"project": project, "mode": mode, "prompt": prompt})))
}

// startRequestOn is okStart's request asking for model.
func startRequestOn(model string) request {
	return changed("p1:1", pageRequest("/api/sessions/start", mustJSONString(map[string]string{"project": "docket", "mode": "auto", "model": model, "prompt": firstPrompt})))
}

func okStart() request { return startRequest("p1:1", "docket", "auto", firstPrompt) }

type startReply struct {
	TabLabel string `json:"token"`
	Window   string `json:"window"`
}

// started sends the start r, requires it to succeed and returns its reply.
func (e *rexEnv) started(r request) startReply {
	e.t.Helper()
	return e.startReplyOf(e.exec(r))
}

// startReplyOf requires got to be a successful start's reply and returns it.
func (e *rexEnv) startReplyOf(got reply) startReply {
	e.t.Helper()
	const want = "expected the start to answer 200 with a tab label of two words and 4 hex digits, got %d %s"
	require.Equal(e.t, 200, got.status, want, got.status, got.body)
	var start startReply
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &start), want, got.status, got.body)
	require.Regexp(e.t, tabLabelPattern, start.TabLabel, want, got.status, got.body)
	return start
}

// reportIn is the mod's post of the Claude session id running in the tab.
func (e *rexEnv) reportIn(session, tab string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/started", "", mustJSONString(map[string]string{"tab": tab}))
}

// linked starts a session in docket and has the Claude session id report in.
func (e *rexEnv) linked(session string) startReply {
	e.t.Helper()
	start := e.started(okStart())
	if got := e.reportIn(session, start.TabLabel); got.status != 200 {
		e.t.Fatalf("expected the session to be linked, got %d %s", got.status, got.body)
	}
	return start
}

func (e *rexEnv) load() reply { return e.do("GET", "/api/snapshot", "", "") }

func (e *rexEnv) linkedSession(session string) map[string]any {
	return map[string]any{"session": session, "project": filepath.Join(e.workspace, "docket"), "cards": []any{}, "firstPrompt": firstPrompt}
}

type loggedLine struct {
	Session string
	Action  string
	Data    map[string]any
}

func (e *rexEnv) lines() []loggedLine {
	e.t.Helper()
	var lines []loggedLine
	for _, l := range e.logged() {
		lines = append(lines, loggedLine{l.Session, l.Action, decodeMap(e.t, string(l.Data))})
	}
	return lines
}

func TestServer_a_started_session_opens_a_docket_tab_and_shows_on_the_board_once_it_reports_in(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	dir := filepath.Join(e.workspace, "docket")

	posted := e.exec(okStart())
	start := e.startReplyOf(posted)
	calls := e.rexCalls()
	before := e.load()
	linked := e.reportIn("claude-1", start.TabLabel)
	after := e.load()

	e.requireJSON(`{"token":"`+start.TabLabel+`","window":"window:w1"}`, posted, 200)
	require.Equal(t, [][]string{{"ls", "--json"}, windowListArgs, windowArgs(start.TabLabel, dir, "auto", "sonnet", firstPrompt)}, calls, "the rex calls of the start")
	e.requireJSON(e.loadedBoard(1), before, 200)
	e.requireJSON(`{}`, linked, 200)
	require.Equal(t, []loggedLine{
		{"p1", "session.started", map[string]any{"change": "p1:1", "token": start.TabLabel, "window": "window:w1",
			"project": "docket", "dir": dir, "mode": "auto", "model": "sonnet", "prompt": firstPrompt}},
		{"claude-1", "session.linked", map[string]any{"tab": start.TabLabel}},
	}, e.lines(), "one line for the start and one for the link")
	e.requireJSON(e.loadedBoard(2, e.linkedSession("claude-1")), after, 200)
}

func TestServer_each_start_opens_a_tab_of_its_own_tab_label_in_the_mode_asked(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	dir := filepath.Join(e.workspace, "docket")

	first := e.started(okStart())
	second := e.started(startRequest("p1:2", "docket", "bypassPermissions", firstPrompt))

	require.NotEqual(t, first.TabLabel, second.TabLabel, "expected two starts to get two tab labels")
	require.Equal(t, "window:w2", second.Window, "the second start's own window")
	require.Equal(t, [][]string{
		{"ls", "--json"}, windowListArgs, windowArgs(first.TabLabel, dir, "auto", "sonnet", firstPrompt),
		{"ls", "--json"}, windowListArgs, windowArgs(second.TabLabel, dir, "bypassPermissions", "sonnet", firstPrompt),
	}, e.rexCalls(), "the rex calls of both starts")
}

func TestServer_a_start_runs_claude_on_the_model_asked_for_and_logs_it(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	dir := filepath.Join(e.workspace, "docket")

	start := e.started(startRequestOn("opus"))

	require.Equal(t, windowArgs(start.TabLabel, dir, "auto", "opus", firstPrompt), e.lastWindowNew(), "the tab rex was asked to open")
	require.Equal(t, []loggedLine{
		{"p1", "session.started", map[string]any{"change": "p1:1", "token": start.TabLabel, "window": "window:w1",
			"project": "docket", "dir": dir, "mode": "auto", "model": "opus", "prompt": firstPrompt}},
	}, e.lines(), "the line of the start")
}

func TestServer_refuses_a_start_on_a_model_it_does_not_offer(t *testing.T) {
	t.Parallel()
	e := startRex(t)

	got := e.exec(startRequestOn("haiku"))

	e.requireJSON(`{"error":"model must be fable, opus or sonnet"}`, got, 400)
	require.Equal(t, [][]string(nil), e.rexCalls(), "no rex call")
	require.Equal(t, []logged(nil), e.logged(), "nothing logged")
}

func TestServer_rex_is_asked_to_create_the_docket_session_only_when_it_lists_none(t *testing.T) {
	t.Parallel()
	missing := []string{"ls --json", "new docket", "window ls", "window new"}
	tests := []struct {
		name string
		list string
		want []string
	}{
		{"docket listed after another session", `{"sessions":[{"session_id":"session:1","label":"shy-savanna"},{"session_id":"session:2","label":"docket"}]}`, []string{"ls --json", "window ls", "window new"}},
		{"only another session", `{"sessions":[{"session_id":"session:1","label":"shy-savanna"}]}`, missing},
		{"an empty list", `{"sessions":[]}`, missing},
		{"a null list", `{"sessions":null}`, missing},
		{"no list", `{}`, missing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.standIn("ls.json", tt.list)

			e.started(okStart())

			require.Equal(t, tt.want, e.commands(), "the rex calls of the start")
		})
	}
}

// sendWithSeq sends r and returns its reply and Docket-Seq header.
func (e *rexEnv) sendWithSeq(r request) (reply, string) {
	e.t.Helper()
	res, err := e.srv.Client().Do(e.newRequest(r, strings.NewReader(r.body)))
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return reply{status: res.StatusCode, body: string(body)}, res.Header.Get("Docket-Seq")
}

func TestServer_a_resent_start_gets_the_first_reply_and_asks_rex_for_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
		again   request
	}{
		{"sent again", func(*rexEnv) {}, okStart()},
		{"after a restart", func(e *rexEnv) { e.restarted() }, okStart()},
		{"with a body that would be refused", func(*rexEnv) {}, startRequest("p1:1", "nope", "default", "")},
		{"with a body that cannot be decoded", func(*rexEnv) {}, changed("p1:1", pageRequest("/api/sessions/start", `{"project":`))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			first, firstSeq := e.sendWithSeq(okStart())
			e.started(startRequest("p1:2", "docket", "auto", "another"))
			tt.between(e)
			calls, lines := e.rexCalls(), e.logged()

			resent, resentSeq := e.sendWithSeq(tt.again)

			require.Equal(t, 200, first.status, "the first start to succeed")
			e.requireJSON(first.body, resent, 200)
			require.Equal(t, []string{"1", "1"}, []string{firstSeq, resentSeq}, "Docket-Seq of the first start's line")
			require.Equal(t, calls, e.rexCalls(), "no rex call for the resend")
			require.Equal(t, lines, e.logged(), "nothing logged by the resend")
		})
	}
}

func TestServer_a_resent_start_logs_the_tab_an_earlier_try_opened_and_opens_no_other(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// breaks makes the first try end with its tab open and no line, and mends
		// undoes that for the resend.
		breaks, mends func(e *rexEnv)
	}{
		{"rex did not answer within its limit",
			func(e *rexEnv) { e.standIn("hang-window", "") }, func(e *rexEnv) { e.removeStandIn("hang-window") }},
		// The restart opens the log anew, which mends it.
		{"docket ended before it logged the start",
			func(e *rexEnv) { e.log.fail = true }, func(*rexEnv) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Long enough for the calls before the one that hangs.
			e := startRex(t, func(o *rexSetup) { o.rex.Limit = 2 * time.Second })
			tt.breaks(e)
			failed := e.exec(okStart())
			lines := e.logged()
			tt.mends(e)
			e.restarted()

			got := e.exec(okStart())

			require.Equal(t, 400, failed.status, "the first try to be refused: %s", failed.body)
			require.Equal(t, []logged(nil), lines, "nothing logged by the first try")
			require.Equal(t, []string{"ls --json", "window ls", "window new", "ls --json", "window ls"}, e.commands(), "one tab opened, and found by the resend")
			tabLabel := e.openedTabLabel()
			e.requireJSON(`{"token":"`+tabLabel+`","window":"window:w1"}`, got, 200)
			require.Equal(t, []loggedLine{{"p1", "session.started", map[string]any{"change": "p1:1", "token": tabLabel, "window": "window:w1",
				"project": "docket", "dir": filepath.Join(e.workspace, "docket"), "mode": "auto", "model": "sonnet", "prompt": firstPrompt}}}, e.lines(), "the tab logged as this start's")
		})
	}
}

func TestServer_a_resent_start_that_opened_no_tab_keeps_its_name_and_gets_a_new_session_id(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.standIn("fail-window", "Error: no server\n")
	failed := e.exec(okStart())
	first := e.openedTabLabel()
	e.removeStandIn("fail-window")

	start := e.started(okStart())

	require.Equal(t, 400, failed.status, "the first try to be refused: %s", failed.body)
	require.Equal(t, first, start.TabLabel, "the same name at both tries")
	ids := e.sessionIDs()
	require.Len(t, ids, 2, "a session id at each try")
	require.NotEqual(t, ids[0], ids[1], "claude can refuse an id it has seen")
}

// With no change id no start can be a second try, so there is no tab to look for.
func TestServer_a_start_with_no_change_id_opens_a_tab_of_its_own_without_looking_for_one(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	unmarked := pageRequest("/api/sessions/start", mustJSONString(map[string]string{"project": "docket", "mode": "auto", "prompt": firstPrompt}))

	first := e.started(unmarked)
	second := e.started(unmarked)

	require.NotEqual(t, first.TabLabel, second.TabLabel, "expected two starts to get two tab labels")
	require.Equal(t, []string{"ls --json", "window new", "ls --json", "window new"}, e.commands(), "the rex calls of both starts")
}

// inBackground sends r on its own goroutine under ctx. The test's end waits for
// it, so ctx must end with the test.
func (e *rexEnv) inBackground(ctx context.Context, r request) <-chan sentReply {
	e.t.Helper()
	req, err := http.NewRequestWithContext(ctx, r.method, e.srv.URL+r.path, strings.NewReader(r.body))
	require.NoError(e.t, err, "expected the request %s %s to be made", r.method, r.path)
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	req.Host = r.host
	replies := make(chan sentReply, 1)
	e.requests.Go(func() { replies <- e.roundTrip(req) })
	e.t.Cleanup(e.Close)
	return replies
}

func TestServer_a_resend_after_the_connection_dropped_during_a_start_opens_one_tab(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.standIn("hold", "")
	ctx, drop := context.WithCancel(t.Context())
	first := e.inBackground(ctx, okStart())
	e.awaitCommand("window new")
	drop()
	<-first

	resend := e.inBackground(t.Context(), okStart())
	// Time for a server that does not make the resend wait to ask rex again.
	e.neverAskRexPast(3, 500*time.Millisecond)
	e.removeStandIn("hold")
	got := e.received(resend)

	require.Equal(t, []string{"ls --json", "window ls", "window new"}, e.commands(), "one tab opened")
	e.requireJSON(`{"token":"`+e.openedTabLabel()+`","window":"window:w1"}`, got, 200)
	require.Len(t, e.logged(), 1, "one session.started line")
}

func TestServer_a_running_start_does_not_hold_up_the_board(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.standIn("hold", "")
	start := e.inBackground(t.Context(), okStart())
	e.awaitCommand("window new")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	board := e.received(e.inBackground(ctx, request{method: "GET", path: "/api/snapshot"}))
	e.removeStandIn("hold")
	started := e.received(start)

	require.Equal(t, http.StatusOK, board.status, "the board to answer while rex runs")
	require.Equal(t, http.StatusOK, started.status, "the start to succeed")
}

func TestServer_refuses_a_start_without_asking_rex(t *testing.T) {
	t.Parallel()
	const badMode = "mode must be auto or bypassPermissions"
	const badProject = "project must be a directory in ~/workspace/"
	const noPrompt = "a first prompt is needed"
	tests := []struct {
		name    string
		project string
		mode    string
		prompt  string
		want    string
	}{
		{"the default mode", "docket", "default", "fix it", badMode},
		{"an absolute path", "/tmp/x", "auto", "fix it", badProject},
		{"a path out of the folder", "../etc", "auto", "fix it", badProject},
		{"no such directory", "nope", "auto", "fix it", badProject},
		{"a hidden directory", ".beads", "auto", "fix it", badProject},
		{"no project", "", "auto", "fix it", badProject},
		{"a nested directory", "docket/web", "auto", "fix it", badProject},
		{"a file", "notes.txt", "auto", "fix it", badProject},
		{"an empty prompt", "docket", "auto", "", noPrompt},
		{"a blank prompt", "docket", "auto", " \n\t ", noPrompt},
		{"the mode before the project and the prompt", "nope", "default", "", badMode},
		{"the project before the prompt", "nope", "auto", "", badProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.mkdir(filepath.Join(e.workspace, ".beads"))
			e.mkdir(filepath.Join(e.workspace, "docket", "web"))
			writeFile(t, filepath.Join(e.workspace, "notes.txt"), "notes\n")

			got := e.exec(startRequest("p1:1", tt.project, tt.mode, tt.prompt))

			e.requireJSON(mustJSONString(map[string]string{"error": tt.want}), got, 400)
			require.Equal(t, [][]string(nil), e.rexCalls(), "no rex call")
			require.Equal(t, []logged(nil), e.logged(), "nothing logged")
		})
	}
}

func TestServer_a_refused_project_names_a_workspace_outside_the_home_folder_in_full(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// suffix makes the workspace from the home folder's path.
		suffix string
	}{
		{"a folder beside the home folder", "/../projects"},
		{"a folder whose name only begins like the home folder's", "-projects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var workspace string
			e := startRex(t, func(o *rexSetup) {
				workspace = filepath.Clean(o.home + tt.suffix)
				o.workspace = workspace
			})
			e.mkdir(workspace)

			got := e.exec(startRequest("p1:1", "nope", "auto", "fix it"))

			e.requireJSON(mustJSONString(map[string]string{"error": "project must be a directory in " + workspace + "/"}), got, 400)
		})
	}
}

func TestServer_a_start_rex_fails_is_answered_400_logs_nothing_and_can_be_retried(t *testing.T) {
	t.Parallel()
	const noSessions = `{"sessions":[]}`
	const docketListed = `{"sessions":[{"session_id":"session:2","label":"docket"}]}`
	tests := []struct {
		name  string
		fails string
		list  string
		want  string
		calls []string
	}{
		{"the tab cannot be opened", "fail-window", docketListed, "rex could not open the tab: Error: no server", []string{"ls --json", "window ls", "window new"}},
		{"the tab of an earlier try cannot be looked for", "fail-window-ls", docketListed, "rex could not list the windows of session docket: Error: no server", []string{"ls --json", "window ls"}},
		{"the session cannot be created", "fail-new", noSessions, "rex could not create session docket: Error: no server", []string{"ls --json", "new docket"}},
		{"the sessions cannot be listed", "fail-ls", noSessions, "rex could not list its sessions: Error: no server", []string{"ls --json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.standIn("ls.json", tt.list)
			e.standIn(tt.fails, "Error: no server\n")

			failed := e.exec(okStart())
			calls, lines := e.commands(), e.logged()
			e.removeStandIn(tt.fails)
			retried := e.exec(okStart())

			e.requireJSON(mustJSONString(map[string]string{"error": tt.want}), failed, 400)
			require.Equal(t, tt.calls, calls, "the rex calls of the failed start")
			require.Equal(t, []logged(nil), lines, "nothing logged by the failed start")
			require.Equal(t, 200, retried.status, "the retry to start the session")
			require.Len(t, e.logged(), 1, "one line, of the retry")
		})
	}
}

func TestServer_a_rex_run_over_its_time_limit_fails_the_start(t *testing.T) {
	t.Parallel()
	e := startRex(t, func(o *rexSetup) { o.rex.Limit = 500 * time.Millisecond })
	e.standIn("slow-ls", "")

	got := e.exec(okStart())

	e.requireRefused(got, 400, "rex could not list its sessions: ")
	require.Equal(t, []logged(nil), e.logged(), "nothing logged")
}

// pageLimit is how long the page waits for a reply:
// web/src/Connection/Requests.elm.
const pageLimit = 10 * time.Second

// Each rex run takes 6 s: under the page's limit alone, over it with one more.
func TestServer_a_start_and_one_queued_behind_it_are_refused_before_the_page_gives_up(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.standIn("delay", "6")
	page, cancel := context.WithTimeout(t.Context(), pageLimit)
	defer cancel()

	first := e.inBackground(page, okStart())
	e.awaitCommand("ls --json")
	second := e.inBackground(page, startRequest("p1:2", "docket", "auto", firstPrompt))
	got := e.received(first)
	queued := e.received(second)

	e.requireRefused(got, 400, "rex could not list the windows of session docket: ")
	e.requireRefused(queued, 400, "rex could not ")
	require.Equal(t, []logged(nil), e.logged(), "nothing logged")
}

func TestServer_a_refusal_with_a_broken_character_still_reaches_the_page(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.standIn("ls.json", `{"sessions":[{"session_id":"session:2","label":"docket"}]}`)
	e.standIn("fail-window", "no server\xff\n")

	failed := e.exec(okStart())

	require.Equal(t, "rex could not open the tab: no server\uFFFD", e.errorText(failed, 400), "expected the refusal with U+FFFD for the byte")
}

// stalledStart is the connection of a start whose body never finishes.
type stalledStart struct {
	t       *testing.T
	conn    net.Conn
	replies *bufio.Reader
}

// stallStart sends the headers of a start and part of its body, and returns once
// the server is reading the body.
func (e *rexEnv) stallStart(change string) stalledStart {
	e.t.Helper()
	address := ownAddress(e.srv)
	ctx, cancel := context.WithTimeout(e.t.Context(), 5*time.Second)
	defer cancel()
	conn, err := ownTransport(e.t, e.srv).DialContext(ctx, "tcp", address)
	if err != nil {
		e.t.Fatal(err)
	}
	// Runs before the server's Close, which waits for the running request.
	e.t.Cleanup(func() { _ = conn.Close() })
	s := stalledStart{t: e.t, conn: conn, replies: bufio.NewReader(conn)}
	s.send(fmt.Sprintf("POST /api/sessions/start HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\n"+
		"Docket-Page: p1\r\n%s: %s\r\nContent-Length: 1000\r\nExpect: 100-continue\r\n\r\n", address, changeHeader, change))
	s.readWithin(5 * time.Second)
	res, err := http.ReadResponse(s.replies, nil)
	if err != nil || res.StatusCode != http.StatusContinue {
		e.t.Fatalf("expected the server to ask for the stalled start's body, got %v %v", res, err)
	}
	s.send(`{"project":"docket",`)
	return s
}

func (s stalledStart) send(text string) {
	s.t.Helper()
	if _, err := io.WriteString(s.conn, text); err != nil {
		s.t.Fatal(err)
	}
}

func (s stalledStart) readWithin(limit time.Duration) {
	s.t.Helper()
	if err := s.conn.SetReadDeadline(time.Now().Add(limit)); err != nil {
		s.t.Fatal(err)
	}
}

// requireUnanswered checks that the server has neither answered the start nor
// closed its connection.
func (s stalledStart) requireUnanswered() {
	s.t.Helper()
	s.readWithin(10 * time.Millisecond)
	if got, err := s.replies.Peek(1); !errors.Is(err, os.ErrDeadlineExceeded) {
		s.t.Fatalf("expected the stalled start to be still unanswered, got %q %v", got, err)
	}
}

// requireGivenUp checks that within limit the server answers the start with a
// 4xx or closes its connection.
func (s stalledStart) requireGivenUp(limit time.Duration) {
	s.t.Helper()
	s.readWithin(limit)
	res, err := http.ReadResponse(s.replies, nil)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		s.t.Fatalf("expected the stalled start to be answered or dropped within %s", limit)
	}
	if err == nil && (res.StatusCode < 400 || res.StatusCode > 499) {
		s.t.Fatalf("expected the stalled start to be answered with a 4xx, got %d", res.StatusCode)
	}
}

func TestServer_a_start_whose_body_stalls_does_not_hold_up_another_start(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	stalled := e.stallStart("p1:1")

	got := e.received(e.inBackground(t.Context(), startRequest("p1:2", "docket", "auto", firstPrompt)))

	require.Equal(t, http.StatusOK, got.status, "the other start to succeed")
	stalled.requireUnanswered()
}

func TestServer_a_start_whose_body_stalls_is_given_up_before_the_page_is_and_opens_no_tab(t *testing.T) {
	t.Parallel()
	e := startRex(t)

	stalled := e.stallStart("p1:1")

	stalled.requireGivenUp(pageLimit)
	require.Equal(t, [][]string(nil), e.rexCalls(), "no rex call")
	require.Equal(t, []logged(nil), e.logged(), "nothing logged")
}

// The tab is open by then. The page shows a 400 on its form; a 5xx it would only
// retry.
func TestServer_a_start_whose_log_write_fails_is_answered_400(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.log.fail = true

	got := e.exec(okStart())

	e.requireRefused(got, 400, "")
}

func TestServer_lists_the_directories_of_the_workspace_sorted_without_hidden_ones(t *testing.T) {
	t.Parallel()
	e := startRex(t, onLinux)
	e.mkdir(filepath.Join(e.workspace, "zoo"))
	e.mkdir(filepath.Join(e.workspace, "atlas", "nested"))
	e.mkdir(filepath.Join(e.workspace, ".beads"))
	writeFile(t, filepath.Join(e.workspace, "notes.txt"), "notes\n")

	got := e.do("GET", "/api/projects", "", "")

	e.requireJSON(`{"projects":["atlas","docket","zoo"],"mode":"bypassPermissions"}`, got, 200)
}

func TestServer_lists_an_empty_workspace_as_an_empty_list(t *testing.T) {
	t.Parallel()
	e := startRex(t, onLinux)
	require.NoError(t, os.Remove(filepath.Join(e.workspace, "docket")), "expected the project to be removed")

	got := e.do("GET", "/api/projects", "", "")

	e.requireJSON(`{"projects":[],"mode":"bypassPermissions"}`, got, 200)
}

// onLinux gives the server Linux as its operating system.
func onLinux(s *rexSetup) { s.opts = append(s.opts, server.WithOS("linux")) }

func TestServer_gives_beside_the_projects_the_mode_of_the_operating_system_it_is_given(t *testing.T) {
	t.Parallel()
	e := startRex(t, func(s *rexSetup) { s.opts = append(s.opts, server.WithOS("darwin")) })

	got := e.do("GET", "/api/projects", "", "")

	e.requireJSON(`{"projects":["docket"],"mode":"auto"}`, got, 200)
}

func TestServer_refuses_a_report_from_a_tab_it_did_not_open(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tab  string
	}{
		{"a tab label no start holds", "dk-00000000"},
		{"an empty tab from a session on the board and never linked", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.started(okStart())
			asked := e.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session = "claude-1" }))
			require.Equal(t, 200, asked.status, "the ask to be posted")
			board, lines := e.load(), e.logged()

			got := e.reportIn("claude-1", tt.tab)

			e.requireJSON(mustJSONString(map[string]string{"error": "no session was started as tab " + tt.tab}), got, 404)
			require.Equal(t, lines, e.logged(), "nothing logged")
			require.Equal(t, board, e.load(), "the board unchanged")
		})
	}
}

func (e *rexEnv) actions() []string {
	e.t.Helper()
	var actions []string
	for _, l := range e.logged() {
		actions = append(actions, l.Action)
	}
	return actions
}

func TestServer_a_report_sent_while_its_tab_is_still_opening_waits_for_the_start(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// during steers the stand-in while "window new" is running.
		during func(e *rexEnv)
		status int
		// body is the report's reply for the tab of tabLabel.
		body    func(tabLabel string) map[string]string
		actions []string
	}{
		{"the start succeeds and the session is linked after it", func(*rexEnv) {}, 200,
			func(string) map[string]string { return map[string]string{} }, []string{"session.started", "session.linked"}},
		{"the start fails and the report is refused", func(e *rexEnv) { e.standIn("fail-window", "Error: no server\n") }, 404,
			func(tabLabel string) map[string]string {
				return map[string]string{"error": "no session was started as tab " + tabLabel}
			}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.standIn("hold", "")
			start := e.inBackground(t.Context(), okStart())
			e.awaitCommand("window new")
			tabLabel := e.openedTabLabel()

			report := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/started", mustJSONString(map[string]string{"tab": tabLabel})))
			// Time for a server that does not make the report wait to answer it.
			require.Never(t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer while the tab is opening")
			tt.during(e)
			e.removeStandIn("hold")
			got := e.received(report)
			e.received(start)

			e.requireJSON(mustJSONString(tt.body(tabLabel)), got, tt.status)
			require.Equal(t, tt.actions, e.actions(), "the logged actions, in order")
		})
	}
}

func TestServer_a_repeated_report_from_a_linked_session_logs_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
	}{
		{"at once", func(*rexEnv) {}},
		{"after a restart", func(e *rexEnv) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			start := e.linked("claude-1")
			tt.between(e)
			lines := e.logged()

			got := e.reportIn("claude-1", start.TabLabel)

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, lines, e.logged(), "nothing logged by the repeat")
		})
	}
}

func TestServer_a_session_reporting_in_after_a_restart_is_still_linked(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	start := e.started(okStart())
	e.restarted()

	got := e.reportIn("claude-1", start.TabLabel)

	e.requireJSON(`{}`, got, 200)
	e.requireJSON(e.loadedBoard(2, e.linkedSession("claude-1")), e.load(), 200)
}

func TestServer_a_restarted_server_still_shows_a_linked_session(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")

	e.restarted()

	e.requireJSON(e.loadedBoard(2, e.linkedSession("claude-1")), e.load(), 200)
}

// shownSessions is the linked session when shown, else an empty list.
func (e *rexEnv) shownSessions(shown bool, session string) []map[string]any {
	if !shown {
		return []map[string]any{}
	}
	return []map[string]any{e.linkedSession(session)}
}

func TestServer_a_changes_reply_carries_a_session_linked_after_the_seq(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		since string
		shown bool
	}{
		{"linked after the seq", "1", true},
		{"linked at the seq", "2", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.linked("claude-1")

			got := e.do("GET", "/api/snapshot?since="+tt.since, "", "")

			sessions := e.shownSessions(tt.shown, "claude-1")
			e.requireJSON(boardWith(2, map[string]any{"sessions": sessions, "home": e.home}), got, 200)
		})
	}
}

type startedSession struct {
	Session     string      `json:"session"`
	Project     string      `json:"project"`
	FirstPrompt *string     `json:"firstPrompt"`
	Cards       []sinceCard `json:"cards"`
}

func (e *env) startedSessions() []startedSession {
	e.t.Helper()
	got := e.do("GET", "/api/snapshot", "", "")
	var board struct {
		Sessions []startedSession `json:"sessions"`
	}
	if got.status != 200 || json.Unmarshal([]byte(got.body), &board) != nil {
		e.t.Fatalf("expected a JSON board, got %d %q", got.status, got.body)
	}
	return board.Sessions
}

func TestServer_a_linked_session_keeps_its_first_prompt_when_it_posts_an_ask(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	dir := filepath.Join(e.workspace, "docket")

	posted := e.postCall(okCall(okAsk("Which port?")).with(func(c *call) { c.Session, c.Project = "claude-1", dir }))

	require.Equal(t, 200, posted.status, "the ask to be posted")
	prompt := firstPrompt
	want := []startedSession{{Session: "claude-1", Project: dir, FirstPrompt: &prompt, Cards: []sinceCard{{"c1", "open"}}}}
	require.Equal(t, want, e.startedSessions(), "the one session, with its card and first prompt")
}

func TestServer_starts_on_a_log_of_older_lines_and_start_and_link_lines(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.srv.Close()
	dir := filepath.Join(e.workspace, "docket")
	writeFile(t, e.path, postedLine+
		answeredLine("2", `{"card":"c1","answer":"yes"}`)+
		`{"seq":3,"at":"2026-12-24T10:00:00Z","session":"p1","action":"session.started","data":{"change":"p1:1","format":"change","token":"dk-b59ae005","window":"window:w7","project":"docket","dir":"`+dir+`","mode":"auto","prompt":"`+firstPrompt+`"}}`+"\n"+
		`{"seq":4,"at":"2026-12-24T10:00:01Z","session":"claude-1","action":"session.linked","data":{"tab":"dk-b59ae005"}}`+"\n")

	e.serve()
	sessions := e.startedSessions()
	resent := e.exec(okStart())

	prompt := firstPrompt
	require.Len(t, sessions, 2, "the older session and the linked one")
	require.Equal(t, (*string)(nil), sessions[0].FirstPrompt, "no first prompt for the older session")
	require.Equal(t, []sinceCard{{"c1", "answered"}, {"c2", "open"}}, sessions[0].Cards, "the older lines' cards")
	require.Equal(t, startedSession{Session: "claude-1", Project: dir, FirstPrompt: &prompt, Cards: []sinceCard{}}, sessions[1], "the linked session")
	e.requireJSON(`{"token":"dk-b59ae005","window":"window:w7"}`, resent, 200)
}
