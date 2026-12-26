// The black-box test of sending a message is the story's browser test, which
// drives the button, the claim and a lost reply. Each test here is one server
// rule of POST /api/sessions/{session}/message, of claiming or showing a
// message, of removing its session, or of replaying session.messaged. What a new
// log file keeps of a message is in internal/board; here are the restarts that
// only the state files can answer.
//
// rex is the stand-in of start_test.go.

package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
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

func shownMessage(batch, text string) any { return map[string]any{"batch": batch, "text": text} }

func messagesOf(session string, messages ...any) map[string]any {
	return map[string]any{"session": session, "messages": messages}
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
		{"with a change id", "p1:2", map[string]any{"change": "p1:2", "format": "change", "session": "s1", "batch": "b1", "text": text}},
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
	plainRex := func(t *testing.T) *rexEnv {
		t.Helper()
		return startRex(t)
	}
	replaced := func(t *testing.T) *rexEnv {
		t.Helper()
		e, logDir := landedEnv(t)
		e.requireOK(e.state("claude-1", busyShop))
		e.replaced(logDir)
		return e
	}
	tests := []struct {
		name string
		// start gives the server, given brings claude-1 to the state of the case.
		start  func(t *testing.T) *rexEnv
		given  func(e *rexEnv)
		status int
		want   string
	}{
		{"never heard of", plainRex, func(*rexEnv) {}, 404, "unknown session claude-1"},
		{"never heard of, its end posted", plainRex, func(e *rexEnv) { e.ends("claude-1") }, 404, "unknown session claude-1"},
		{"only linked", plainRex, func(e *rexEnv) { e.linked("claude-1") }, 404, "unknown session claude-1"},
		{"removed", plainRex, func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.removed(removeChange, "claude-1")
		}, 404, "unknown session claude-1"},
		{"removed, then posting a state", plainRex, func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.removed(removeChange, "claude-1")
			e.requireOK(e.state("claude-1", busyShop))
		}, 404, "unknown session claude-1"},
		{"removed and ended", plainRex, func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.removed(removeChange, "claude-1")
			e.ends("claude-1")
		}, 404, "unknown session claude-1"},
		{"replaced", replaced, func(*rexEnv) {}, 409, "session claude-1 was replaced"},
		{"replaced, its end posted", replaced, func(e *rexEnv) { e.ends("claude-1") }, 409, "session claude-1 was replaced"},
		{"ended with a thread", plainRex, func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.ends("claude-1")
		}, 409, "session claude-1 has ended"},
		{"ended with no thread", plainRex, func(e *rexEnv) {
			e.requireOK(e.state("claude-1", busyShop))
			e.ends("claude-1")
		}, 409, "session claude-1 has ended"},
		{"its tab closed by docket", func(t *testing.T) *rexEnv {
			t.Helper()
			e := closableEnv(t)
			e.requireOK(e.state("claude-1", idleState))
			return e
		}, func(e *rexEnv) { e.requireOK(e.close("p1:3", "claude-1")) }, 409, "session claude-1 has ended"},
		{"ended, then linked to a tab, with nothing said since", plainRex, func(e *rexEnv) {
			e.requireOK(e.state("claude-1", busyShop))
			e.ends("claude-1")
			e.linked("claude-1")
		}, 409, "session claude-1 has ended"},
		{"its tab closed, then linked to another, with nothing said since", func(t *testing.T) *rexEnv {
			t.Helper()
			e := closableEnv(t)
			e.requireOK(e.state("claude-1", idleState))
			return e
		}, func(e *rexEnv) {
			e.requireOK(e.close("p1:3", "claude-1"))
			e.linkedAs("p1:4", "claude-1")
		}, 409, "session claude-1 has ended"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.start(t)
			tt.given(e)
			lines := e.logged()

			got := e.message("claude-1", "Continue")

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_takes_a_message_again_once_an_ended_session_posts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		post func(e *rexEnv)
	}{
		{"a state", func(e *rexEnv) { e.requireOK(e.state("s1", busyShop)) }},
		{"an ask", func(e *rexEnv) { e.asks("s1", "Which port?") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			e.ends("s1")
			tt.post(e)

			got := e.message("s1", "Continue")

			e.requireJSON(`{}`, got, 200)
		})
	}
}

func TestServer_a_resumed_session_claims_the_message_from_before_its_end_and_takes_none_until_it_posts(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s1", busyShop))
	e.messaged("s1", "Continue")
	e.ends("s1")

	claimed := e.claim("s1")
	refused := e.message("s1", "And the docs")

	e.requireJSON(`{"batch":"b1","text":"Continue","kind":"message"}`, claimed, 200)
	e.requireRefused(refused, 409, "session s1 has ended")
}

func TestServer_claims_give_messages_and_answers_one_at_a_time_in_the_order_sent(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	e.messaged("s1", "First")
	e.requireOK(e.send("s1"))
	e.messaged("s1", "Second")
	lines := len(e.lines())

	first, second, third, fourth := e.claim("s1"), e.claim("s1"), e.claim("s1"), e.claim("s1")

	e.requireJSON(`{"batch":"b1","text":"First","kind":"message"}`, first, 200)
	e.requireJSON(`{"batch":"b2","text":`+mustJSONString(answers1)+`}`, second, 200)
	e.requireJSON(`{"batch":"b3","text":"Second","kind":"message"}`, third, 200)
	require.Equal(t, reply{status: 204}, fourth, "nothing left to claim")
	require.Equal(t, []loggedLine{
		{"s1", "batch.claimed", map[string]any{"batch": "b1", "format": "kind", "kind": "message"}},
		{"s1", "batch.claimed", map[string]any{"batch": "b2"}},
		{"s1", "batch.claimed", map[string]any{"batch": "b3", "format": "kind", "kind": "message"}},
	}, e.newLines(lines), "a line for each claim, that of a message naming its kind")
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

			got := e.claimWith("s1", tt.body)
			again := e.claimWith("s1", tt.body)

			e.requireJSON(`{"batch":"b1","text":"Continue","kind":"message"}`, got, 200)
			e.requireRefused(again, 404, "unknown session s1")
		})
	}
}

func TestServer_an_undo_never_takes_a_message_back(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s1", busyShop))
	e.messaged("s1", "Continue")

	undone := e.undo()
	claimed := e.claim("s1")

	e.requireJSON(`{"error":"nothing to undo"}`, undone, 409)
	e.requireJSON(`{"batch":"b1","text":"Continue","kind":"message"}`, claimed, 200)
}

// messagesEnv is a server with s1, which has a thread, and s2, which has none
// and is busy, with two messages to s1 and one to s2.
func messagesEnv(t *testing.T) *rexEnv {
	t.Helper()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.requireOK(e.state("s2", busyShop))
	e.messaged("s1", "One")
	e.messaged("s1", "Two\nlines")
	e.messaged("s2", "Three")
	return e
}

func TestServer_the_board_shows_each_sessions_messages_not_claimed(t *testing.T) {
	t.Parallel()
	e := messagesEnv(t)

	whole, all := e.messagesAt("/api/board"), e.messagesAt(since(0))
	stateOnly := e.sessionsAt("/api/board")

	want := []map[string]any{
		messagesOf("s1", shownMessage("b1", "One"), shownMessage("b2", "Two\nlines")),
		messagesOf("s2", shownMessage("b3", "Three")),
	}
	require.Equal(t, want, whole, "the whole board")
	require.Equal(t, want, all, "every change")
	require.Len(t, stateOnly, 2, "both sessions")
	require.Equal(t, map[string]any{"session": "s2", "project": "/work/shop", "cards": []any{},
		"messages": []any{shownMessage("b3", "Three")}}, stateOnly[1], "a session with no thread, listed though not idle")
}

func TestServer_the_board_shows_the_change_id_a_message_was_sent_with(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after func(e *env) *env
	}{
		{"at once", func(e *env) *env { return e }},
		{"after a restart", func(e *env) *env { return e.restartDaily() }},
		{"after a restart on a new log file", func(e *env) *env {
			e.startNewFile()
			return e.restartDaily()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.requireOK(e.state("s1", busyShop))
			e.requireJSON(`{}`, e.exec(messageRequest("p1:2", "s1", "One")), 200)
			e.requireJSON(`{}`, e.exec(messageRequest("", "s1", "Two")), 200)
			e = tt.after(e)

			got := e.messagesAt("/api/board")

			require.Equal(t, []map[string]any{messagesOf("s1",
				map[string]any{"batch": "b1", "text": "One", "change": "p1:2"},
				shownMessage("b2", "Two"))}, got, "the messages of s1")
		})
	}
}

func TestServer_a_removed_session_takes_no_message_when_it_runs_again(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	writeSession(t, sessions, os.Getpid(), `"sessionId":"s1","cwd":"/w/shop"`)
	e := startRex(t, func(s *rexSetup) { s.sessions = sessions })
	e.requireOK(e.state("s1", idleState))
	e.messaged("s1", "Continue")
	e.ends("s1")
	e.requireJSON(`{}`, e.exec(namingRequest(removeChange, "s1", `{"cards":[]}`)), 200)
	e.requireOK(e.state("s1", idleState))

	running := e.running()
	posted := e.message("s1", "Again")

	require.Len(t, running, 1, "the line of s1")
	require.Nil(t, running[0]["takesMessages"], "takesMessages of s1")
	e.requireRefused(posted, 404, "unknown session s1")
}

// goneAndBack is a server that starts a new log file each day, on which s1,
// idle, was sent a message and ended, then had after run, left with the next new
// file in a line with the data left, and runs again and has posted that it is
// idle. It returns the folder of the session files too.
func goneAndBack(t *testing.T, after func(e *rexEnv), left map[string]any) (*rexEnv, string) {
	t.Helper()
	sessions := t.TempDir()
	e := startRex(t, dailyRex(sessions))
	e.requireOK(e.state("s1", idleState))
	e.messaged("s1", "Continue")
	e.ends("s1")
	after(e)
	e.leaves("s1", left)
	e.runsAgain(sessions, "s1")
	return e, sessions
}

// leftRemoved is the data of the session.left line of a removed session, and
// leftPlain that of any other.
var (
	leftRemoved = map[string]any{"format": "removed", "removed": true}
	leftPlain   = map[string]any{}
)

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

func dismissed(e *rexEnv) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(namingRequest(removeChange, "s1", `{"cards":[]}`)), 200)
}

func TestServer_a_removed_session_that_left_takes_no_message_when_it_runs_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// remove runs once s1 has ended, then once it runs again.
		remove func(e *rexEnv)
		then   func(e *rexEnv, sessions string)
	}{
		{"on the running server", dismissed, func(*rexEnv, string) {}},
		{"after a restart", dismissed, func(e *rexEnv, _ string) { e.restarted() }},
		{"removed with its thread", func(e *rexEnv) {
			e.asks("s1", "Which port?")
			e.removed(removeChange, "s1")
		}, func(*rexEnv, string) {}},
		{"after it left again with another new log file", dismissed, func(e *rexEnv, sessions string) {
			require.NoError(e.t, os.Remove(filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")), "setup: end the process of s1")
			e.leaves("s1", leftPlain)
			e.runsAgain(sessions, "s1")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, sessions := goneAndBack(t, tt.remove, leftRemoved)
			tt.then(e, sessions)

			running := e.running()
			posted := e.message("s1", "Again")

			require.Len(t, running, 1, "the line of s1")
			require.Nil(t, running[0]["takesMessages"], "takesMessages of s1")
			e.requireRefused(posted, 404, "unknown session s1")
		})
	}
}

func TestServer_a_session_that_left_takes_a_message_when_it_runs_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// after runs once s1 has ended, then once it runs again.
		after, then func(e *rexEnv)
		// left is the data of its session.left line.
		left map[string]any
	}{
		{"removed, once it posts a new ask", dismissed, func(e *rexEnv) { e.asks("s1", "Which port?") }, leftRemoved},
		{"not removed", func(e *rexEnv) { e.requireOK(e.claim("s1")) }, func(*rexEnv) {}, leftPlain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := goneAndBack(t, tt.after, tt.left)
			tt.then(e)

			running := e.running()
			posted := e.message("s1", "Again")

			require.Len(t, running, 1, "the line of s1")
			require.Equal(t, true, running[0]["takesMessages"], "takesMessages of s1")
			e.requireJSON(`{}`, posted, 200)
		})
	}
}

// asMainLeftIt turns what docket wrote for the log at path into what a docket
// wrote that had no format for session.left and no messages: such a line says
// nothing, and the state files, the copies too, are all of format 2 and keep
// nothing of a removed session that left and nothing of messages.
func asMainLeftIt(t *testing.T, path string) {
	t.Helper()
	marked := `"data":{"format":"removed","removed":true}`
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
	var file, state map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(readText(t, path)), &file), "setup: read %s", path)
	require.NoError(t, json.Unmarshal(file["state"], &state), "setup: read the state of %s", path)
	delete(state, field)
	if waiting, ok := state["Waiting"]; ok {
		var batches []map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(waiting, &batches), "setup: read the answers waiting in %s", path)
		for _, batch := range batches {
			delete(batch, "Kind")
			delete(batch, "Change")
		}
		state["Waiting"] = json.RawMessage(mustJSONString(batches))
	}
	file["format"] = json.RawMessage("2")
	file["state"] = json.RawMessage(mustJSONString(state))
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

	require.Empty(t, stderr.String(), "expected nothing to tell on the first later day")
	require.Greater(t, e.logged()[0].Seq, before, "expected a new log file")
	e.restarted()
	e.clock.advance(2 * aDayOn)
	e.startNewFile()
	require.Empty(t, stderr.String(), "expected nothing to tell after a restart")
	e.requireJSON(`{"batch":"b1","text":"c2: a\n"}`, e.claim("s2"), 200)
}

func TestServer_the_changes_list_a_session_when_a_message_of_it_is_added_claimed_or_dropped(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		act  func(e *rexEnv)
		want []map[string]any
	}{
		{"added", func(e *rexEnv) { e.messaged("s2", "Four") },
			[]map[string]any{messagesOf("s2", shownMessage("b3", "Three"), shownMessage("b4", "Four"))}},
		{"one of two claimed", func(e *rexEnv) { e.requireOK(e.claim("s1")) },
			[]map[string]any{messagesOf("s1", shownMessage("b2", "Two\nlines"))}},
		{"the last claimed", func(e *rexEnv) { e.requireOK(e.claim("s2")) },
			[]map[string]any{{"session": "s2"}}},
		{"dropped", dismissed, []map[string]any{{"session": "s1"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := messagesEnv(t)
			before := len(e.lines())
			tt.act(e)

			got := e.messagesAt(since(before))

			require.Equal(t, tt.want, got, "the changes since the act")
		})
	}
}

func TestServer_an_ended_session_with_no_threads_is_listed_while_it_has_a_message(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s1", idleState))
	e.messaged("s1", "Continue")
	e.ends("s1")

	kept := e.sessionsAt("/api/board")
	e.requireOK(e.claim("s1"))
	gone := e.sessionsAt("/api/board")

	require.Equal(t, []map[string]any{{"session": "s1", "project": "/work/shop", "cards": []any{},
		"messages": []any{shownMessage("b1", "Continue")}}}, kept, "listed while the message waits")
	require.Equal(t, []map[string]any{}, gone, "gone once it is claimed")
}

func TestServer_the_changes_list_an_idle_session_with_a_message_as_no_longer_idle_once_it_ends(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s1", idleState))
	e.messaged("s1", "Continue")
	before := len(e.lines())
	e.ends("s1")

	got := e.sessionsAt(since(before))

	require.Equal(t, []map[string]any{{"session": "s1", "project": "/work/shop", "cards": []any{},
		"messages": []any{shownMessage("b1", "Continue")}}}, got, "the changes since the end, with no idleSince")
}

func TestBoard_says_which_running_sessions_take_a_message(t *testing.T) {
	t.Parallel()
	plainRex := func(t *testing.T, sessions func(*rexSetup)) *rexEnv {
		t.Helper()
		return startRex(t, sessions)
	}
	stated := func(state string) func(e *rexEnv) {
		return func(e *rexEnv) { e.requireOK(e.state("claude-1", state)) }
	}
	tests := []struct {
		name  string
		start func(t *testing.T, sessions func(*rexSetup)) *rexEnv
		given func(e *rexEnv)
		// want is the line's takesMessages, nil for a line without it.
		want any
	}{
		{"idle", plainRex, stated(idleState), true},
		{"busy", plainRex, stated(busyShop), true},
		{"waiting", plainRex, stated(waitingState), true},
		{"asked, with no state", plainRex, func(e *rexEnv) { e.asks("claude-1", "Which port?") }, true},
		{"never heard", plainRex, func(*rexEnv) {}, nil},
		{"removed", plainRex, func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.removed(removeChange, "claude-1")
		}, nil},
		{"ended", plainRex, func(e *rexEnv) {
			e.requireOK(e.state("claude-1", busyShop))
			e.ends("claude-1")
		}, nil},
		{"replaced", func(t *testing.T, sessions func(*rexSetup)) *rexEnv {
			t.Helper()
			e, logDir := landedEnv(t, sessions)
			e.requireOK(e.state("claude-1", busyShop))
			e.replaced(logDir)
			return e
		}, func(*rexEnv) {}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			writeSession(t, sessions, os.Getpid(), `"sessionId":"claude-1","cwd":"/w/docket"`)
			e := tt.start(t, func(s *rexSetup) { s.sessions = sessions })
			tt.given(e)

			got := e.running()

			require.Len(t, got, 1, "the line of claude-1")
			require.Equal(t, tt.want, got[0]["takesMessages"], "takesMessages of claude-1")
		})
	}
}

func TestServer_a_remove_drops_the_sessions_messages(t *testing.T) {
	t.Parallel()
	const dismiss = `{"cards":[]}`
	asked := func(e *rexEnv) { e.asks("s1", "Which port?") }
	busy := func(e *rexEnv) { e.requireOK(e.state("s1", busyShop)) }
	none := func(*rexEnv) {}
	tests := []struct {
		name string
		// given runs before the message, after runs after it.
		given, after func(e *rexEnv)
		body         string
		listed       []map[string]any
		stacks       []stack
		claim, post  int
	}{
		{"naming no card, with an open thread", asked, none, dismiss,
			[]map[string]any{{"session": "s1"}}, []stack{{Session: "s1", Cards: []string{"c1:open"}}}, 204, 200},
		{"naming no card, with no open thread", busy, none, dismiss,
			[]map[string]any{}, []stack{}, 404, 404},
		{"naming no card, with neither thread nor state", busy, func(e *rexEnv) { e.ends("s1") }, dismiss,
			[]map[string]any{}, []stack{}, 404, 404},
		{"with no list", asked, none, "",
			[]map[string]any{}, []stack{}, 204, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			tt.given(e)
			e.messaged("s1", "Continue")
			tt.after(e)

			got := e.exec(namingRequest(removeChange, "s1", tt.body))
			listed, shown := e.messagesAt("/api/board"), e.stacks("/api/board")
			e.restarted()
			claimed := e.claim("s1")
			posted := e.message("s1", "Again")

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, tt.listed, listed, "the sessions listed, with no messages")
			require.Equal(t, tt.stacks, shown, "the threads left")
			require.Equal(t, tt.claim, claimed.status, "a claim gives no message, got %q", claimed.body)
			require.Equal(t, tt.post, posted.status, "a later message, got %q", posted.body)
		})
	}
}

func TestServer_an_answer_already_sent_is_claimed_after_a_remove_that_drops_the_message(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	e.messaged("s1", "Continue")
	e.requireOK(e.send("s1"))
	e.removed(removeChange, "s1")

	first, second := e.claim("s1"), e.claim("s1")

	e.requireJSON(`{"batch":"b2","text":`+mustJSONString(answers1)+`}`, first, 200)
	require.Equal(t, reply{status: 204}, second, "no message left")
}

func TestServer_a_log_of_older_lines_and_a_messaged_one_starts_and_gives_the_message_once(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, logText(1, "2026-03-10", []row{
		{"s1", "session.state", `{"status":"idle","project":"/work/shop"}`},
		askRow("c1"),
		{"p1", "card.answered", `{"card":"c1","answer":"8080"}`},
		{"p1", "session.sent", `{"session":"s1","batch":"b1"}`},
		{"s1", "batch.claimed", `{"batch":"b1"}`},
		{"p1", "session.messaged", `{"session":"s1","batch":"b2","text":"Stop"}`},
		{"s1", "batch.claimed", `{"batch":"b2","format":"kind","kind":"message"}`},
		{"p1", "session.messaged", `{"session":"s1","batch":"b3","text":"Continue"}`},
	}))
	e := start(t, path)

	first := e.claim("s1")
	e = e.restart()
	second := e.claim("s1")

	e.requireJSON(`{"batch":"b3","text":"Continue","kind":"message"}`, first, 200)
	require.Equal(t, reply{status: 204}, second, "expected nothing handed out again")
}

func TestServer_New_refuses_a_messaged_line_of_an_unknown_format_naming_the_line(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, logText(1, "2026-03-10", []row{
		{"s1", "session.state", `{"status":"idle","project":"/work/shop"}`},
		{"p1", "session.messaged", `{"change":"p1:1","format":"nope","session":"s1","batch":"b1","text":"Continue"}`},
	}))
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")

	_, err = server.New(l, &testClock{}, docketURL, filepath.Join(t.TempDir(), "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))

	require.ErrorContains(t, err, "line 2", "expected an error naming the line")
	require.ErrorContains(t, err, `unknown format "nope"`, "expected an error naming the format")
}

// The send's line is in the closed file, so the state file alone holds the
// answer.
func TestServer_an_answer_waiting_in_answers_of_format_2_is_claimed_before_a_message_sent_then(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "Port 8080"))
	e.requireOK(e.send("s1"))
	e.startNewFile()
	e.srv.Close()
	writeFile(t, filepath.Join(filepath.Dir(e.path), "projection", "answers.json"), fmt.Sprintf(
		`{"format":2,"seq":%d,"state":{"Last":1,"Waiting":[{"ID":"b1","Session":"s1","Text":"c1: Port 8080\n"}]}}`+"\n", e.logged()[0].Seq))
	e = startDaily(t, e.path, e.clock)

	posted := e.exec(messageRequest("", "s1", "Continue"))
	first, second := e.claim("s1"), e.claim("s1")

	e.requireJSON(`{}`, posted, 200)
	e.requireJSON(`{"batch":"b1","text":"c1: Port 8080\n"}`, first, 200)
	e.requireJSON(`{"batch":"b2","text":"Continue","kind":"message"}`, second, 200)
}

// The claim's line is one the state files have already taken when the restarted
// docket reads it.
func TestServer_the_changes_list_a_session_whose_message_was_claimed_before_a_restart(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.requireOK(e.state("s1", busyShop))
	e.requireJSON(`{}`, e.exec(messageRequest("", "s1", "Continue")), 200)
	e.requireOK(e.claim("s1"))
	e = e.restartDaily()

	got := e.messagesAt(since(2))

	require.Equal(t, []map[string]any{{"session": "s1"}}, got, "the changes since the message was shown")
}
