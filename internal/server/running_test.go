// GET /api/snapshot lists the running sessions, and a claim says whether one runs
// with docket. Which session files give a line, and what the line holds, are
// rules of internal/sessionfile; here are the JSON names, what a claim holds,
// the 30 s after which an unclaimed session is off, and the board's tag.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// writeSession writes the session file of the running process pid, with the
// further fields.
func writeSession(t *testing.T, sessions string, pid int, fields string) {
	t.Helper()
	writeRecord(t, filepath.Join(sessions, strconv.Itoa(pid)+".json"), `{"pid":`+strconv.Itoa(pid)+`,`+fields+`}`)
}

// startRunning starts a server that reads the sessions folder.
func startRunning(t *testing.T, sessions string) *env {
	t.Helper()
	path, clk := filepath.Join(t.TempDir(), "log.jsonl"), &testClock{}
	srv, _ := startOnLogClocked(t, clk, path, sessions)
	return &env{t: t, path: path, srv: srv, clock: clk}
}

// withRunningS1 is startRunning with one running session, s1.
func withRunningS1(t *testing.T) (*env, string) {
	t.Helper()
	sessions := t.TempDir()
	writeSession(t, sessions, os.Getpid(), `"sessionId":"s1","cwd":"/w/docket"`)
	return startRunning(t, sessions), sessions
}

// lineOfS1 is the board's line of the session of withRunningS1.
func lineOfS1(docket string) []map[string]any {
	return []map[string]any{{"session": "s1", "formerly": []any{}, "name": "", "project": "docket", "status": "", "docket": docket}}
}

// messageableLineOfS1 is lineOfS1 once s1, having posted an ask or a state,
// takes messages.
func messageableLineOfS1(docket string) []map[string]any {
	line := lineOfS1(docket)
	line[0]["takesMessages"] = true
	return line
}

// runningIn is the running list of a board reply.
func (e *env) runningIn(got boardReply) []map[string]any {
	e.t.Helper()
	require.Equal(e.t, http.StatusOK, got.status, "expected the board, got body %q", got.body)
	var board struct {
		Running []map[string]any `json:"running"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &board), "expected a JSON board, got %q", got.body)
	return board.Running
}

func (e *env) running() []map[string]any {
	e.t.Helper()
	return e.runningIn(e.getBoard("", ""))
}

// claimWith claims for the session with the body, "" for none, and no
// Content-Type.
func (e *env) claimWith(session, body string) reply {
	e.t.Helper()
	return e.exec(request{method: "POST", path: "/api/sessions/" + session + "/claim", body: body})
}

// claimEach claims for the session once with each body and returns the last
// reply.
func (e *env) claimEach(session string, bodies ...string) reply {
	e.t.Helper()
	var last reply
	for _, body := range bodies {
		last = e.claimWith(session, body)
	}
	return last
}

func TestBoard_lists_the_running_sessions_with_docket_unknown(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	writeSession(t, sessions, os.Getpid(), `"sessionId":"s1","cwd":"/w/docket","name":"Docket main","status":"waiting","waitingFor":"permission prompt","formerNames":[{"sessionId":"s0"}]`)
	writeSession(t, sessions, os.Getppid(), `"sessionId":"s2","cwd":"/w/shop","status":"idle"`)
	e := startRunning(t, sessions)

	got := e.running()

	want := []map[string]any{
		{"session": "s1", "formerly": []any{"s0"}, "name": "Docket main", "project": "docket", "status": "waiting", "waitingFor": "permission prompt", "docket": "unknown"},
		{"session": "s2", "formerly": []any{}, "name": "", "project": "shop", "status": "idle", "docket": "unknown"},
	}
	require.Equal(t, want, got, "expected both sessions on the board")
}

func TestBoard_lists_running_as_an_empty_list_with_no_running_session(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		start func(t *testing.T) *env
	}{
		{"no sessions folder", fresh},
		{"an empty sessions folder", func(t *testing.T) *env {
			t.Helper()
			return startRunning(t, t.TempDir())
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := c.start(t)

			got := e.running()

			require.Equal(t, []map[string]any{}, got, "expected running to be [], not null or absent")
		})
	}
}

func TestBoard_keeps_the_running_line_of_a_session_the_owner_removed(t *testing.T) {
	t.Parallel()
	e, _ := withRunningS1(t)
	e.post("s1", "story-1", "Which port?")
	removed := e.do("POST", "/api/sessions/s1/remove", "p1", "")
	require.Equal(t, http.StatusOK, removed.status, "setup: remove s1, got body %q", removed.body)

	got := e.running()

	require.Equal(t, lineOfS1("unknown"), got, "expected s1 still listed as running")
}

func TestClaim_says_whether_the_session_runs_with_docket_and_is_answered_as_without_a_body(t *testing.T) {
	t.Parallel()
	asked := func(e *env) { e.post("s1", "story-1", "Which port?") }
	sent := func(e *env) {
		e.post("s1", "story-1", "Which port?")
		e.answer("c1", "8080")
		e.send("s1")
	}
	unknown := func(*env) {}
	const notFound, batch = `{"error":"unknown session s1"}`, `{"batch":"b1","text":"c1: a\n"}`
	ofOneMiB := `{"on":true` + strings.Repeat(" ", 1<<20-len(`{"on":true}`)) + `}`
	cases := []struct {
		name     string
		setup    func(*env)
		bodies   []string
		want     reply
		wantLine []map[string]any
	}{
		{"on, for a session with no thread", unknown, []string{`{"on":true}`}, reply{404, notFound}, lineOfS1("on")},
		{"off, for a session with no thread", unknown, []string{`{"on":false}`}, reply{404, notFound}, lineOfS1("off")},
		{"off, with nothing sent", asked, []string{`{"on":false}`}, reply{204, ""}, messageableLineOfS1("off")},
		{"on, with a batch sent", sent, []string{`{"on":true}`}, reply{200, batch}, messageableLineOfS1("on")},
		{"an empty object", asked, []string{`{}`}, reply{204, ""}, messageableLineOfS1("unknown")},
		{"a body of exactly 1 MiB", asked, []string{ofOneMiB}, reply{204, ""}, messageableLineOfS1("on")},
		{"a later claim replaces what is held", asked, []string{`{"on":true}`, `{"on":false}`}, reply{204, ""}, messageableLineOfS1("off")},
		{"a later claim with no body replaces it", asked, []string{`{"on":false}`, ""}, reply{204, ""}, messageableLineOfS1("unknown")},
		{"a later empty object replaces it", asked, []string{`{"on":true}`, `{}`}, reply{204, ""}, messageableLineOfS1("unknown")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _ := withRunningS1(t)
			c.setup(e)
			e.running()

			answered := e.claimEach("s1", c.bodies...)
			got := e.running()

			require.Equal(t, c.want, sortedNames(t, answered), "expected the last claim answered as one with no body")
			require.Equal(t, c.wantLine, got, "expected what the claim said of docket, with no rescan")
		})
	}
}

// sortedNames is got with the names of its JSON body in order: a reply made from
// a map has no order of its own.
func sortedNames(t *testing.T, got reply) reply {
	t.Helper()
	if got.body == "" {
		return got
	}
	var body any
	require.NoError(t, json.Unmarshal([]byte(got.body), &body), "expected a JSON body, got %q", got.body)
	got.body = mustJSONString(body)
	return got
}

func TestClaim_refuses_a_body_it_cannot_read_and_claims_and_changes_nothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		session string
		body    string
		status  int
		want    string
	}{
		{"not JSON", "s1", "x", 400, "invalid JSON: "},
		{"JSON with more after it", "s1", `{"on":true}x`, 400, "invalid JSON: "},
		{"on as a string", "s1", `{"on":"yes"}`, 400, "invalid JSON: "},
		{"on as a number", "s1", `{"on":1}`, 400, "invalid JSON: "},
		{"on as null", "s1", `{"on":null}`, 400, "invalid JSON: "},
		{"renames as a number", "s1", `{"renames":1}`, 400, "invalid JSON: "},
		{"renamed as a number", "s1", `{"renamed":1}`, 400, "invalid JSON: "},
		{"for an unknown session", "s9", `{`, 400, "invalid JSON: "},
		{"over 1 MiB", "s1", `{"on":true` + strings.Repeat(" ", 1<<20+1-len(`{"on":true}`)) + `}`, 413, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _ := withRunningS1(t)
			e.post("s1", "story-1", "Which port?")
			e.claimWith("s1", `{"on":false}`)
			e.answer("c1", "8080")
			e.send("s1")
			e.running()
			before := e.logged()

			refused := e.claimWith(c.session, c.body)
			got := e.running()

			e.requireRefused(refused, c.status, c.want)
			require.Equal(t, before, e.logged(), "expected nothing claimed")
			require.Equal(t, messageableLineOfS1("off"), got, "expected the earlier claim still held")
		})
	}
}

func TestBoard_shows_what_a_claim_said_before_the_session_was_first_scanned(t *testing.T) {
	t.Parallel()
	e, _ := withRunningS1(t)
	e.claimWith("s1", `{"on":true}`)

	got := e.running()

	require.Equal(t, lineOfS1("on"), got, "expected the claim's word on the first scan")
}

func TestBoard_takes_a_session_as_off_only_when_no_claim_has_come_30_seconds_after_it_was_first_found(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		// The claims come sooner after the first scan, and the load that is
		// checked later after them.
		sooner time.Duration
		claims []string
		later  time.Duration
		want   string
	}{
		{"29 s with no claim", 15 * time.Second, nil, 14 * time.Second, "unknown"},
		{"30 s with no claim", 15 * time.Second, nil, 15 * time.Second, "off"},
		{"1 s after a claim of off", time.Second, []string{`{"on":false}`}, 0, "off"},
		{"60 s with a claim of on 50 s ago", 10 * time.Second, []string{`{"on":true}`}, 50 * time.Second, "on"},
		{"60 s with a claim with no body", 10 * time.Second, []string{""}, 50 * time.Second, "unknown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _ := withRunningS1(t)
			e.running()
			e.clock.advance(c.sooner)
			e.running()
			e.claimEach("s1", c.claims...)
			e.clock.advance(c.later)

			got := e.running()

			require.Equal(t, lineOfS1(c.want), got, "expected docket "+c.want)
		})
	}
}

func TestBoard_counts_the_30_seconds_from_the_scan_a_new_log_file_ran(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	writeSession(t, sessions, os.Getpid(), `"sessionId":"s1","cwd":"/w/docket"`)
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.trigger()
	e.startNewFile()
	e.clock.advance(30 * time.Second)

	got := e.running()

	require.Equal(t, lineOfS1("off"), got, "expected s1 found when the new file started, before any board request")
}

func TestBoard_an_unchanged_set_of_sessions_is_listed_in_one_order_and_polls_as_304(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	writeSession(t, sessions, os.Getpid(), `"sessionId":"s3","cwd":"/w/docket"`)
	writeSession(t, sessions, os.Getppid(), `"sessionId":"s1","cwd":"/w/docket"`)
	writeSession(t, sessions, 1, `"sessionId":"s2","cwd":"/w/docket"`)
	e := startRunning(t, sessions)
	first := e.getBoard("", "")
	e.clock.advance(pastScanAge)

	got := e.getBoard("", first.etag)

	listed := e.runningIn(first)
	require.Len(t, listed, 3, "expected the three sessions")
	require.Equal(t, []any{"s1", "s2", "s3"}, []any{listed[0]["session"], listed[1]["session"], listed[2]["session"]}, "expected the sessions by id")
	require.Equal(t, http.StatusNotModified, got.status, "expected 304 after a rescan of the same sessions, got body %q", got.body)
}

func TestBoard_a_change_of_the_running_sessions_changes_the_tag(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		change func(e *env, sessions string)
		want   []map[string]any
	}{
		{
			name:   "a claim turns docket on",
			change: func(e *env, _ string) { e.claimWith("s1", `{"on":true}`) },
			want:   lineOfS1("on"),
		},
		{
			name: "the session ends",
			change: func(e *env, sessions string) {
				e.t.Helper()
				require.NoError(e.t, os.Remove(filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")), "setup: end the session")
				e.clock.advance(pastScanAge)
			},
			want: []map[string]any{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, sessions := withRunningS1(t)
			first := e.getBoard("", "")
			c.change(e, sessions)

			got := e.getBoard("", first.etag)

			require.Equal(t, c.want, e.runningIn(got), "expected a new board for the old tag")
		})
	}
}

func TestServer_a_changes_reply_carries_the_whole_running_list_when_nothing_changed(t *testing.T) {
	t.Parallel()
	e, _ := withRunningS1(t)
	e.claimWith("s1", `{"on":true}`)

	got := e.runningIn(e.getBoard("?since=0", ""))

	require.Equal(t, lineOfS1("on"), got, "expected the full line of s1 for a page at the server's seq")
}
