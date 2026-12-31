// The black-box test of sending a message is the story's browser test, which
// drives the button, the claim and a lost reply. Each test here is what only a
// running server shows of POST /api/sessions/{session}/message and of claiming
// a message: the reply and the line logged, a resend, the request checks, the
// refusal before anything is logged, the claim's reply, a start of new log
// files on an older docket's state files, and the running list. The rules of
// which session takes a message, what a claim gives, what the board shows of a
// message and what a remove drops are tested in internal/session and
// internal/things.
//
// rex is the stand-in of start_test.go.

package server_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

const busyShop = `{"status":"busy","project":"/work/shop"}`

func messagePath(session string) string { return "/api/sessions/" + session + "/message" }

// messageRequest is the page's message to the session, with no change id for "".
func messageRequest(change, session, text string) request {
	r := pageRequest(messagePath(session), mustJSONString(map[string]string{"text": text}))
	if change == "" {
		return r
	}
	return changed(change, r)
}

func (e *rexEnv) message(session, text string) reply {
	e.t.Helper()
	return e.exec(messageRequest("", session, text))
}

func (e *rexEnv) messaged(session, text string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.message(session, text), 200)
}

// sessionsAt is the session entries of the board at path.
func (e *env) sessionsAt(path string) []map[string]any {
	e.t.Helper()
	got := e.do("GET", path, "", "")
	var b struct {
		Sessions []map[string]any `json:"sessions"`
	}
	require.Equal(e.t, 200, got.status, "expected a board from %s, got %q", path, got.body)
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board from %s, got %q", path, got.body)
	return b.Sessions
}

// messagesAt is the sessions of the board at path, each with its id and, when
// it has the key, its messages.
func (e *env) messagesAt(path string) []map[string]any {
	e.t.Helper()
	got := []map[string]any{}
	for _, s := range e.sessionsAt(path) {
		of := map[string]any{"session": s["session"]}
		if messages, ok := s["messages"]; ok {
			of["messages"] = messages
		}
		got = append(got, of)
	}
	return got
}

func TestServer_a_message_is_answered_as_done_and_logged_with_its_data(t *testing.T) {
	t.Parallel()
	const text = "Continue with\nthe tests"
	tests := []struct {
		name   string
		change string
		want   map[string]any
	}{
		{"with no change id", "", map[string]any{"session": "s1", "batch": "b1", "text": text}},
		{"with a change id", "p1:2", map[string]any{"change": "p1:2", "session": "s1", "batch": "b1", "text": text}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			lines := len(e.lines())

			got, seq := e.sendWithSeq(messageRequest(tt.change, "s1", text))

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, "2", seq, "Docket-Seq of the message's line")
			require.Equal(t, []loggedLine{{"p1", "session.messaged", tt.want}}, e.newLines(lines), "the one line of the message")
		})
	}
}

func TestServer_a_resent_message_is_logged_once_and_answered_as_the_first(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
	}{
		{"sent again at once", func(*rexEnv) {}},
		{"after a docket restart", func(e *rexEnv) { e.restarted() }},
		{"after the session has ended", func(e *rexEnv) { e.ends("s1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			first, firstSeq := e.sendWithSeq(messageRequest("p1:2", "s1", "Continue"))
			tt.between(e)
			lines := e.logged()

			got, seq := e.sendWithSeq(messageRequest("p1:2", "s1", "Continue"))

			e.requireJSON(`{}`, first, 200)
			require.Equal(t, first, got, "the first reply")
			require.Equal(t, firstSeq, seq, "Docket-Seq of the first message's line")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_refuses_a_message_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	headers := func(contentType, page string) map[string]string {
		return map[string]string{"Content-Type": contentType, "Docket-Page": page}
	}
	textBody := func(text string) string { return mustJSONString(map[string]string{"text": text}) }
	path, ok := messagePath("s1"), headers("application/json", "p1")
	tests := []struct {
		name    string
		path    string
		headers map[string]string
		body    string
		status  int
		want    string
	}{
		{"not posted as JSON", path, headers("text/plain", "p1"), textBody("Go"), 415, "Content-Type must be application/json"},
		{"a session id that is not one", messagePath("a%20b"), ok, textBody("Go"), 400,
			"session must be 1 to 128 letters, digits, dots, underscores or hyphens"},
		{"no page named", path, headers("application/json", ""), textBody("Go"), 400, "missing Docket-Page header"},
		{"a body that is not JSON", path, ok, `{"text":`, 400, "invalid JSON"},
		{"no text", path, ok, `{}`, 400, "text must not be blank"},
		{"white space only", path, ok, textBody(" \n\t "), 400, "text must not be blank"},
		{"blank text to an unknown session", messagePath("s9"), ok, textBody(""), 400, "text must not be blank"},
		{"20,001 bytes", path, ok, textBody(strings.Repeat("a", 20001)), 400, "text is 20001 bytes; the limit is 20000."},
		{"20,001 bytes in fewer characters", path, ok, textBody(strings.Repeat("é", 10000) + "a"), 400,
			"text is 20001 bytes; the limit is 20000."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			lines := e.logged()

			got := e.exec(request{method: "POST", path: tt.path, headers: tt.headers, body: tt.body})

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_takes_a_message_of_20000_bytes(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s1", busyShop))

	got := e.message("s1", strings.Repeat("é", 10000))

	e.requireJSON(`{}`, got, 200)
}

func TestServer_refuses_a_message_to_a_session_that_takes_none(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("claude-1", "Which port?")
	e.ends("claude-1")
	lines := e.logged()

	got := e.message("claude-1", "Continue")

	e.requireRefused(got, 409, "session claude-1 has ended")
	require.Equal(t, lines, e.logged(), "nothing logged")
}

func TestServer_a_claim_gives_a_session_with_no_threads_its_message_once(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
	}{
		{"with no body", ""},
		{"with docket off in the session", `{"on":false}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			e.messaged("s1", "Continue")
			lines := len(e.lines())

			got := e.claimWith("s1", tt.body)
			again := e.claimWith("s1", tt.body)

			e.requireJSON(`{"batch":"b1","text":"Continue","kind":"message"}`, got, 200)
			e.requireRefused(again, 404, "unknown session s1")
			require.Equal(t, []loggedLine{
				{"s1", "batch.claimed", map[string]any{"batch": "b1", "kind": "message"}},
			}, e.newLines(lines), "a line for the claim, naming the kind of the message")
		})
	}
}

// leftPlain is the data of the session.left line of a session that did not
// leave removed.
var leftPlain = map[string]any{}

// leaves starts a new log file and requires the session to leave with it, in a
// line with the data.
func (e *rexEnv) leaves(session string, data map[string]any) {
	e.t.Helper()
	e.startNewFile()
	require.Contains(e.t, e.lines(), loggedLine{session, "session.left", data}, "expected %s to leave with the new file", session)
}

// runsAgain has a running process hold the session, which posts that it is idle.
func (e *rexEnv) runsAgain(sessions, session string) {
	e.t.Helper()
	writeSession(e.t, sessions, os.Getpid(), `"sessionId":"`+session+`","cwd":"/w/shop"`)
	e.requireOK(e.state(session, idleState))
}

// asMainLeftIt turns what docket wrote for the log at path into what a docket
// wrote that had no format for session.left and no messages: such a line says
// nothing, and the state files, the copies too, are all of format 2 and keep
// nothing of a removed session that left and nothing of messages.
func asMainLeftIt(t *testing.T, path string) {
	t.Helper()
	marked := `"data":{"removed":true}`
	writeFile(t, path, strings.ReplaceAll(readText(t, path), marked, `"data":{}`))
	require.Contains(t, readText(t, path), `"action":"session.left","data":{}`, "setup: expected a session.left line with no data")
	dir := filepath.Dir(path)
	for _, folder := range append(startsOf(t, dir), "projection") {
		asFormat2(t, filepath.Join(dir, folder, "sessions.json"), "LeftRemoved")
		asFormat2(t, filepath.Join(dir, folder, "answers.json"), "MessagesChanged")
	}
}

// asFormat2 writes the state file again in format 2, without the field and
// without the kind and change id of a waiting batch.
func asFormat2(t *testing.T, path, field string) {
	t.Helper()
	var file, state map[string]jsontext.Value
	require.NoError(t, json.Unmarshal([]byte(readText(t, path)), &file), "setup: read %s", path)
	require.NoError(t, json.Unmarshal(file["state"], &state), "setup: read the state of %s", path)
	delete(state, field)
	if waiting, ok := state["Waiting"]; ok {
		var batches []map[string]jsontext.Value
		require.NoError(t, json.Unmarshal(waiting, &batches), "setup: read the answers waiting in %s", path)
		for _, batch := range batches {
			delete(batch, "Kind")
			delete(batch, "Change")
		}
		state["Waiting"] = jsontext.Value(mustJSONString(batches))
	}
	file["format"] = jsontext.Value("2")
	file["state"] = jsontext.Value(mustJSONString(state))
	writeFile(t, path, mustJSONString(file)+"\n")
}

func TestServer_over_a_session_that_an_older_docket_let_leave_removed_new_log_files_still_start(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := startRex(t, dailyRex(t.TempDir()), func(s *rexSetup) { s.opts = append(s.opts, server.WithStderr(stderr)) })
	e.asks("s1", "Which port?")
	e.removed(removeChange, "s1")
	e.ends("s1")
	e.asks("s2", "Which host?")
	e.requireOK(e.answer("c2", "8080"))
	e.requireOK(e.send("s2"))
	e.startNewFile()
	require.Equal(t, []string{"log.opened", "session.left"}, e.fileActions(), "setup: expected s1 to leave")
	e.srv.Close()
	asMainLeftIt(t, e.path)
	// A restart of this server sets its clock back.
	e.restarted()
	before := e.logged()[0].Seq

	e.clock.advance(2 * aDayOn)
	e.trigger()

	const builtAgain = "docket built its state files again from the log: answers.json is of format 2\n" +
		"docket built its state files again from the log: sessions.json is of format 2\n"
	require.Equal(t, builtAgain, stderr.String(), "expected the files of the older format built again")
	require.Greater(t, e.logged()[0].Seq, before, "expected a new log file")
	e.restarted()
	e.clock.advance(2 * aDayOn)
	e.startNewFile()
	require.Equal(t, builtAgain, stderr.String(), "expected them built again only once")
	e.requireJSON(`{"batch":"b1","text":"c2: a\n"}`, e.claim("s2"), 200)
}

func TestBoard_says_which_running_sessions_take_a_message(t *testing.T) {
	t.Parallel()
	stated := func(state string) func(e *rexEnv) {
		return func(e *rexEnv) { e.requireOK(e.state("claude-1", state)) }
	}
	tests := []struct {
		name  string
		given func(e *rexEnv)
		// want is the line's takesMessages, nil for a line without it.
		want any
	}{
		{"idle", stated(idleState), true},
		{"never heard", func(*rexEnv) {}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			writeSession(t, sessions, os.Getpid(), `"sessionId":"claude-1","cwd":"/w/docket"`)
			e := startRex(t, func(s *rexSetup) { s.sessions = sessions })
			tt.given(e)

			got := e.running()

			require.Len(t, got, 1, "the line of claude-1")
			require.Equal(t, tt.want, got[0]["takesMessages"], "takesMessages of claude-1")
		})
	}
}
