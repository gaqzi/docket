// What the server's tests share: the environment a test's server runs in, the
// ways to start one, requests and replies, asks and the readers of the log.

package server_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/server"
)

// The bd and git a test's server runs when it brings no stand-in: those on
// PATH, with the limit docket gives them. Its rex is a path that does not
// exist, so that no test runs the real one.
var (
	pathBd  = server.Bd{Path: "bd", Limit: 5 * time.Second}
	pathGit = server.Git{Path: "git", Limit: 5 * time.Second}
	noRex   = server.Rex{Path: "/nonexistent/rex", Limit: 8 * time.Second}
)

// failingLog is a real log whose writes can be switched to fail.
type failingLog struct {
	*log.Log

	fail bool
	// onFail, when set, runs as a write fails.
	onFail func()
	// onAppend, when set, runs after a write succeeds.
	onAppend func()
	// onData, when set, is given the data of each line as docket hands it over.
	onData func(action string, data any)
	// onStart, when set, runs before a new file is put in place.
	onStart func()
	// mendFails is what Mend returns in place of mending, when set.
	mendFails error
}

func (f *failingLog) Mend() error {
	if f.mendFails != nil {
		return f.mendFails
	}
	return f.Log.Mend()
}

func (f *failingLog) Start(next log.Next) error {
	if f.onStart != nil {
		f.onStart()
	}
	return f.Log.Start(next)
}

func (f *failingLog) Append(session, action string, data any) (log.Line, error) {
	if f.fail {
		if f.onFail != nil {
			f.onFail()
		}
		return log.Line{}, errors.New("disk full")
	}
	if f.onData != nil {
		f.onData(action, data)
	}
	line, err := f.Log.Append(session, action, data)
	if err == nil && f.onAppend != nil {
		f.onAppend()
	}
	return line, err
}

type env struct {
	t    *testing.T
	path string
	// reports is the folder the server writes each report's folder into.
	reports string
	log     *failingLog
	srv     *httptest.Server
	// clock is the server's clock, set by start and its variants.
	clock *testClock
	// stop closes the server, for the tests of Close; only startNotifying,
	// startHung, startFilesOn and serveBead set it.
	stop func()
	// stopping tells the server it is stopping; only startWithStderr,
	// startNotifying, startFilesWrapped and serveBead set it.
	stopping func()
}

func start(t *testing.T, path string) *env {
	t.Helper()
	return startAllowing(t, path)
}

// testAddress is the host:port an in-memory server is given as its own. It
// listens nowhere: the server's client sends every request to it.
const testAddress = "127.0.0.1:41000"

// ownAddress is the host:port docket is told it listens on: srv's listener's,
// or testAddress for an in-memory server.
func ownAddress(srv *httptest.Server) string {
	if srv.Listener != nil {
		return srv.Listener.Addr().String()
	}
	return testAddress
}

// startServer starts srv, in memory when it has no listener, and leaves its URL
// naming ownAddress.
func startServer(srv *httptest.Server) {
	if srv.Listener != nil {
		srv.Start()
		return
	}
	srv.Client()
	srv.URL = "http://" + testAddress
}

// ownTransport is a copy of the transport of srv's client, which reaches srv,
// for a test that needs connections of its own.
func ownTransport(t *testing.T, srv *httptest.Server) *http.Transport {
	t.Helper()
	transport, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok, "expected the server's client to have an http.Transport")
	return transport.Clone()
}

// noCleanup is a testing.TB that drops the cleanups registered with it.
type noCleanup struct{ testing.TB }

func (noCleanup) Cleanup(func()) {}

// newServerClosedByTest is an in-memory server that the test closes itself, with
// closePromptly. httptest's own cleanup would close it again after that had
// given up on a stuck server, and hang the test.
func newServerClosedByTest(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewTestServer(noCleanup{t}, nil)
}

// startAllowing starts a server that also allows each of the extra host:port
// addresses as Host, beside its own.
func startAllowing(t *testing.T, path string, extra ...string) *env {
	t.Helper()
	return startWithStderr(t, path, nil, extra...)
}

// startWithStderr starts a server whose stderr lines go to stderr.
func startWithStderr(t *testing.T, path string, stderr io.Writer, extra ...string) *env {
	t.Helper()
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := httptest.NewTestServer(t, nil)
	clk := &testClock{}
	h, err := server.New(fl, clk, docketURL, reports, pathBd, pathGit, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithAddresses(append([]string{ownAddress(srv)}, extra...)), server.WithStderr(stderr))
	require.NoError(t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	t.Cleanup(h.Close)
	t.Cleanup(srv.Close)
	return &env{t: t, path: path, reports: reports, log: fl, srv: srv, clock: clk, stopping: h.Stopping}
}

func fresh(t *testing.T) *env {
	t.Helper()
	return start(t, filepath.Join(t.TempDir(), "log.jsonl"))
}

func (e *env) restart() *env {
	e.t.Helper()
	e.srv.Close()
	return start(e.t, e.path)
}

type reply struct {
	status int
	body   string
}

// request is one HTTP call; a blank host is the server's own address.
type request struct {
	method  string
	path    string
	host    string
	headers map[string]string
	body    string
}

// tryExec is exec for a goroutine: it returns the failure and asserts nothing.
// The test's context ends a request that a wait left behind: in memory, one
// that dials a closed server is never answered.
func (e *env) tryExec(r request) (reply, error) {
	req, err := http.NewRequestWithContext(e.t.Context(), r.method, e.srv.URL+r.path, strings.NewReader(r.body))
	if err != nil {
		return reply{}, err
	}
	if r.host != "" {
		req.Host = r.host
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	res, err := e.srv.Client().Do(req)
	if err != nil {
		return reply{}, err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return reply{}, err
	}
	return reply{status: res.StatusCode, body: string(b)}, nil
}

func (e *env) exec(r request) reply {
	e.t.Helper()
	got, err := e.tryExec(r)
	require.NoError(e.t, err, "expected %s %s to be answered", r.method, r.path)
	return got
}

// port is the port of the server's own address (ownAddress).
func (e *env) port() string {
	e.t.Helper()
	u, err := url.Parse(e.srv.URL)
	require.NoError(e.t, err, "expected the server's URL to parse")
	return u.Port()
}

// jsonRequest is a request with a JSON content type, from the page when page is set.
func jsonRequest(method, path, page, body string) request {
	headers := map[string]string{"Content-Type": "application/json"}
	if page != "" {
		headers["Docket-Page"] = page
	}
	return request{method: method, path: path, headers: headers, body: body}
}

func (e *env) do(method, path, page, body string) reply {
	e.t.Helper()
	return e.exec(jsonRequest(method, path, page, body))
}

// errorText checks the status and returns the error text of the JSON body.
func (e *env) errorText(got reply, status int) string {
	e.t.Helper()
	require.Equal(e.t, status, got.status, "expected status %d with an error, got body %q", status, got.body)
	var body struct {
		Error string `json:"error"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &body), "expected status %d with an error, got body %q", status, got.body)
	return body.Error
}

// requireRefused checks the status and that the error text contains want.
func (e *env) requireRefused(got reply, status int, want string) {
	e.t.Helper()
	require.Contains(e.t, e.errorText(got, status), want, "expected status %d with an error containing %q, got body %q", status, want, got.body)
}

func (e *env) requireJSON(want string, got reply, status int) {
	e.t.Helper()
	require.Equal(e.t, status, got.status, "expected status %d, got body %s", status, got.body)
	var w, g any
	require.NoError(e.t, json.Unmarshal([]byte(want), &w), "expected the wanted body to be JSON")
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &g), "expected a JSON body, got %q", got.body)
	require.Equal(e.t, w, g, "expected the JSON body")
}

const docketURL = "http://100.89.80.60:4747/"

type detail struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Option string `json:"option,omitempty"`
}

type ask struct {
	Question       string   `json:"question"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Why            string   `json:"why"`
	Details        []detail `json:"details"`
	Follows        string   `json:"follows,omitempty"`
}

type call struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Source  string `json:"source"`
	Topic   string `json:"topic,omitempty"`
	// Kind nil is left out of the call; "" is sent as it is.
	Kind     any    `json:"kind,omitzero"`
	Briefing string `json:"briefing"`
	Blocks   string `json:"blocks,omitempty"`
	Asks     []ask  `json:"asks"`
}

const briefing = "the server story; the docs carry on"

func okAsk(question string) ask {
	return ask{
		Question:       question,
		Options:        []string{"8080", "9090"},
		Recommendation: "Use 8080",
		Why:            "It is free on every machine.",
		Details:        []detail{{Title: "Today", Body: "We log everything at info."}},
	}
}

func (a ask) with(change func(*ask)) ask {
	change(&a)
	return a
}

func okCall(asks ...ask) call {
	return call{Session: "s1", Project: "/work/shop", Source: "story-1", Kind: "story", Briefing: briefing, Asks: asks}
}

func (c call) with(change func(*call)) call {
	change(&c)
	return c
}

// tryPostCall is postCall for a goroutine.
func (e *env) tryPostCall(c call) (reply, error) {
	body, err := json.Marshal(c, logjson.Writing)
	if err != nil {
		return reply{}, err
	}
	return e.tryExec(jsonRequest("POST", "/api/asks", "", string(body)))
}

func (e *env) postCall(c call) reply {
	e.t.Helper()
	got, err := e.tryPostCall(c)
	require.NoError(e.t, err, "expected the asks to be posted")
	return got
}

// tryPost is post for a goroutine.
func (e *env) tryPost(session, source, question string) (reply, error) {
	return e.tryPostCall(okCall(okAsk(question)).with(func(c *call) { c.Session, c.Source = session, source }))
}

func (e *env) post(session, source, question string) reply {
	e.t.Helper()
	got, err := e.tryPost(session, source, question)
	require.NoError(e.t, err, "expected the ask to be posted")
	return got
}

func (e *env) later(card string) reply {
	e.t.Helper()
	return e.do("POST", "/api/threads/"+card+"/park", "p1", "")
}

type logged struct {
	Seq     int            `json:"seq"`
	Session string         `json:"session"`
	Action  string         `json:"action"`
	Data    jsontext.Value `json:"data"`
}

func (e *env) logged() []logged {
	e.t.Helper()
	return loggedIn(e.t, e.path)
}

// loggedIn is every line of the file at path, none when it is not there.
func loggedIn(t *testing.T, path string) []logged {
	t.Helper()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	require.NoError(t, err, "expected the log to be readable")
	if len(raw) == 0 {
		return nil
	}
	var lines []logged
	for l := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var w logged
		require.NoError(t, json.Unmarshal([]byte(l), &w, log.Old), "expected a JSON line, got %q", l)
		lines = append(lines, w)
	}
	return lines
}

func (e *env) answer(card, answer string) reply {
	e.t.Helper()
	return e.do("POST", "/api/threads/"+card+"/answer", "p1", `{"answer":"`+answer+`"}`)
}

func (e *env) send(session string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/send", "p1", "")
}

func (e *env) claim(session string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/claim", "", "")
}

// board is every card of the board, sent and withdrawn included: the changes
// since seq 0. What a page's first load holds is in board_since_test.go.
func (e *env) board() reply {
	e.t.Helper()
	return e.exec(boardRequest())
}

// tryBoard is board for a goroutine.
func (e *env) tryBoard() (reply, error) { return e.tryExec(boardRequest()) }

func boardRequest() request { return jsonRequest("GET", "/api/snapshot?since=0", "", "") }

const answers1 = "c1: a\n"

// wireLine is a log line's envelope as it is written.
type wireLine struct {
	Seq     int    `json:"seq"`
	At      string `json:"at"`
	Session string `json:"session"`
	Action  string `json:"action"`
}

// wireLines reads the log, checks that each line's at is RFC 3339 in UTC, and
// returns the lines with at blanked.
func (e *env) wireLines() []wireLine {
	e.t.Helper()
	raw, err := os.ReadFile(e.path)
	require.NoError(e.t, err, "expected the log to be readable")
	var lines []wireLine
	for l := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var w wireLine
		require.NoError(e.t, json.Unmarshal([]byte(l), &w), "expected a JSON line, got %q", l)
		at, err := time.Parse(time.RFC3339, w.At)
		require.NoError(e.t, err, "expected at in RFC 3339 UTC, got %q", w.At)
		require.True(e.t, strings.HasSuffix(w.At, "Z"), "expected at in RFC 3339 UTC, got %q", w.At)
		require.Same(e.t, time.UTC, at.Location(), "expected at in RFC 3339 UTC, got %q", w.At)
		w.At = ""
		lines = append(lines, w)
	}
	return lines
}

// mustJSON has no test to fail, as doubles and request builders call it, so it
// panics on a value it cannot marshal. It writes as logjson does, as some of
// what it writes is a line or a state file of the log, but keeps the strings of a
// raw value as they are, as a page sends them.
func mustJSON(v any) []byte {
	b, err := json.Marshal(v, logjson.Writing, jsontext.PreserveRawStrings(true))
	if err != nil {
		panic("invariant: mustJSON is given only values it can marshal")
	}
	return b
}

func decodeMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &m, log.Old), "expected JSON, got %q", raw)
	return m
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700), "expected the folder of %s to be made", path)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600), "expected %s to be written", path)
}

func (e *env) requireUnchanged(board reply, log []logged) {
	e.t.Helper()
	require.Equal(e.t, board, e.board(), "expected the board unchanged by the refused request")
	require.Equal(e.t, log, e.logged(), "expected nothing logged by the refused request")
}

func mustJSONString(v any) string { return string(mustJSON(v)) }

// within runs the request and fails the test when it is not answered in time.
// do runs in a goroutine, so it returns its failure instead of asserting.
func (e *env) within(limit time.Duration, what string, do func() (reply, error)) reply {
	e.t.Helper()
	type answered struct {
		reply reply
		err   error
	}
	done := make(chan answered, 1)
	var group sync.WaitGroup
	group.Go(func() {
		r, err := do()
		done <- answered{r, err}
	})
	select {
	case a := <-done:
		group.Wait()
		require.NoError(e.t, a.err, "expected %s to be answered", what)
		return a.reply
	case <-time.After(limit):
		require.FailNow(e.t, fmt.Sprintf("expected %s to be answered within %v", what, limit))
		return reply{}
	}
}
