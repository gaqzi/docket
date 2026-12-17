// Black-box budget: the happy path is the loop with its log lines, the unhappy
// path is a claim whose log write fails (the batch must not be lost). Restart,
// ids, session independence, error texts and invalid input are one rule each.

package server_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/server"
)

func requireEqual(t *testing.T, want, got any, msg string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected %s\nwant %#v\ngot  %#v", msg, want, got)
	}
}

// failingLog is a real log whose writes can be switched to fail.
type failingLog struct {
	*log.Log
	fail bool
}

func (f *failingLog) Append(session, action string, data any) (log.Line, error) {
	if f.fail {
		return log.Line{}, errors.New("disk full")
	}
	return f.Log.Append(session, action, data)
}

type env struct {
	t    *testing.T
	path string
	log  *failingLog
	srv  *httptest.Server
}

func start(t *testing.T, path string) *env {
	t.Helper()
	l, err := log.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	fl := &failingLog{Log: l}
	h, err := server.New(server.Options{Log: fl})
	if err != nil {
		t.Fatalf("expected the server to start: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &env{t: t, path: path, log: fl, srv: srv}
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

func (e *env) do(method, path, page, body string) reply {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	if page != "" {
		req.Header.Set("Docket-Page", page)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return reply{status: res.StatusCode, body: string(b)}
}

func (e *env) requireJSON(want string, got reply, status int) {
	e.t.Helper()
	if got.status != status {
		e.t.Fatalf("expected status %d, got %d with body %s", status, got.status, got.body)
	}
	var w, g any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		e.t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(got.body), &g); err != nil {
		e.t.Fatalf("expected a JSON body, got %q", got.body)
	}
	requireEqual(e.t, w, g, "the JSON body")
}

func (e *env) host() string { return strings.TrimPrefix(e.srv.URL, "http://") }

func (e *env) post(session, source, question string) reply {
	e.t.Helper()
	body := `{"session":"` + session + `","project":"/work/shop","source":"` + source +
		`","asks":[{"question":"` + question + `","options":["8080","9090"]}]}`
	return e.do("POST", "/api/asks", "", body)
}

func (e *env) answer(card, answer string) reply {
	e.t.Helper()
	return e.do("POST", "/api/cards/"+card+"/answer", "p1", `{"answer":"`+answer+`"}`)
}

func (e *env) send(session string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/send", "p1", "")
}

func (e *env) claim(session string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/claim", "", "")
}

func (e *env) board() reply { return e.do("GET", "/api/board", "", "") }

const answers1 = "My answers to your asks, by card id:\n\nFrom story-1:\n- c1 (Which port?): 8080\n"

func TestServer_an_ask_comes_back_to_its_session_once_and_every_action_is_a_log_line(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	posted := e.post("s1", "story-1", "Which port?")
	answered := e.answer("c1", "8080")
	sent := e.send("s1")
	first := e.claim("s1")
	second := e.claim("s1")

	e.requireJSON(`{"ids":["c1"],"url":"http://`+e.host()+`/"}`, posted, 200)
	e.requireJSON(`{}`, answered, 200)
	e.requireJSON(`{"batch":"b1"}`, sent, 200)
	text, _ := json.Marshal(answers1)
	e.requireJSON(`{"batch":"b1","text":`+string(text)+`}`, first, 200)
	requireEqual(t, reply{status: 204, body: ""}, second, "the second claim to return nothing")

	type wireLine struct {
		Seq     int    `json:"seq"`
		At      string `json:"at"`
		Session string `json:"session"`
		Action  string `json:"action"`
	}
	raw, err := os.ReadFile(e.path)
	if err != nil {
		t.Fatal(err)
	}
	var got []wireLine
	for _, l := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var w wireLine
		if err := json.Unmarshal([]byte(l), &w); err != nil {
			t.Fatalf("expected a JSON line, got %q", l)
		}
		at, err := time.Parse(time.RFC3339, w.At)
		if err != nil || !strings.HasSuffix(w.At, "Z") || at.Location() != time.UTC {
			t.Fatalf("expected at in RFC 3339 UTC, got %q", w.At)
		}
		w.At = ""
		got = append(got, w)
	}
	want := []wireLine{
		{Seq: 1, Session: "s1", Action: "asks.posted"},
		{Seq: 2, Session: "p1", Action: "card.answered"},
		{Seq: 3, Session: "p1", Action: "session.sent"},
		{Seq: 4, Session: "s1", Action: "batch.claimed"},
	}
	requireEqual(t, want, got, "four lines, seq 1 to 4, with action and session")
}

func TestServer_an_action_that_cannot_be_logged_fails_and_changes_nothing(t *testing.T) {
	text, _ := json.Marshal(answers1)
	tests := []struct {
		name      string
		setup     func(e *env)
		act       func(e *env) reply
		wantRetry func(e *env) string
	}{
		{
			name:      "posting asks",
			setup:     func(e *env) {},
			act:       func(e *env) reply { return e.post("s1", "story-1", "Which port?") },
			wantRetry: func(e *env) string { return `{"ids":["c1"],"url":"http://` + e.host() + `/"}` },
		},
		{
			name:      "answering a card",
			setup:     func(e *env) { e.post("s1", "story-1", "Which port?") },
			act:       func(e *env) reply { return e.answer("c1", "8080") },
			wantRetry: func(e *env) string { return `{}` },
		},
		{
			name: "sending a session",
			setup: func(e *env) {
				e.post("s1", "story-1", "Which port?")
				e.answer("c1", "8080")
			},
			act:       func(e *env) reply { return e.send("s1") },
			wantRetry: func(e *env) string { return `{"batch":"b1"}` },
		},
		{
			name: "claiming a batch",
			setup: func(e *env) {
				e.post("s1", "story-1", "Which port?")
				e.answer("c1", "8080")
				e.send("s1")
			},
			act:       func(e *env) reply { return e.claim("s1") },
			wantRetry: func(e *env) string { return `{"batch":"b1","text":` + string(text) + `}` },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			tt.setup(e)
			before := e.board()
			e.log.fail = true

			failed := tt.act(e)
			e.log.fail = false
			after := e.board()
			retried := tt.act(e)

			requireEqual(t, 500, failed.status, "a failed log write to be a 500")
			var errBody struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(failed.body), &errBody); err != nil || !strings.HasPrefix(errBody.Error, "cannot write the log: ") {
				t.Fatalf("expected error beginning %q, got %q", "cannot write the log: ", failed.body)
			}
			requireEqual(t, before, after, "the board unchanged by the failed action")
			e.requireJSON(tt.wantRetry(e), retried, 200)
		})
	}
}

func TestServer_a_restarted_server_shows_what_its_log_holds(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")

	e = e.restart()

	e.requireJSON(`{"seq":2,"sessions":[{"session":"s1","project":"/work/shop","cards":[`+
		`{"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"status":"answered","answer":"8080"}]}]}`,
		e.board(), 200)
}

func TestServer_ids_continue_after_a_restart(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	e.send("s1")
	e.claim("s1")

	e = e.restart()
	posted := e.post("s1", "story-2", "Which host?")
	e.answer("c2", "8080")
	sent := e.send("s1")

	e.requireJSON(`{"ids":["c2"],"url":"http://`+e.host()+`/"}`, posted, 200)
	e.requireJSON(`{"batch":"b2"}`, sent, 200)
}

func TestServer_a_session_only_ever_claims_its_own_batch(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s2", "story-9", "Which host?")
	e.answer("c1", "8080")
	e.answer("c2", "9090")
	e.send("s1")
	e.send("s2")

	s2 := e.claim("s2")
	s2again := e.claim("s2")
	s1 := e.claim("s1")

	t2, _ := json.Marshal("My answers to your asks, by card id:\n\nFrom story-9:\n- c2 (Which host?): 9090\n")
	e.requireJSON(`{"batch":"b2","text":`+string(t2)+`}`, s2, 200)
	requireEqual(t, 204, s2again.status, "the second claim by s2 to return nothing")
	e.requireJSON(`{"batch":"b1","text":`+string(mustJSON(answers1))+`}`, s1, 200)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func TestServer_answers_an_error_with_its_status_and_text(t *testing.T) {
	t.Parallel()
	type step func(*env)
	posted := step(func(e *env) { e.post("s1", "story-1", "Which port?") })
	sentCard := step(func(e *env) {
		e.post("s1", "story-1", "Which port?")
		e.answer("c1", "8080")
		e.send("s1")
	})
	cases := []struct {
		name       string
		setup      step
		method     string
		path       string
		page       string
		body       string
		wantStatus int
		wantError  string
	}{
		{"answering an unknown card", posted, "POST", "/api/cards/c9/answer", "p1", `{"answer":"8080"}`, 404, "unknown card c9"},
		{"sending for an unknown session", posted, "POST", "/api/sessions/s9/send", "p1", "", 404, "unknown session s9"},
		{"claiming for an unknown session", posted, "POST", "/api/sessions/s9/claim", "", "", 404, "unknown session s9"},
		{"answering a card that is already sent", sentCard, "POST", "/api/cards/c1/answer", "p1", `{"answer":"9090"}`, 409, "card c1 already sent"},
		{"sending with nothing answered", posted, "POST", "/api/sessions/s1/send", "p1", "", 409, "nothing to send"},
		{"answering without the page header", posted, "POST", "/api/cards/c1/answer", "", `{"answer":"8080"}`, 400, "missing Docket-Page header"},
		{"sending without the page header", posted, "POST", "/api/sessions/s1/send", "", "", 400, "missing Docket-Page header"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			c.setup(e)

			got := e.do(c.method, c.path, c.page, c.body)

			e.requireJSON(`{"error":"`+c.wantError+`"}`, got, c.wantStatus)
		})
	}
}

func TestServer_refuses_invalid_input_with_400_and_an_error(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		path string
		page string
		body string
	}{
		{"an answer that is not an option", "/api/cards/c1/answer", "p1", `{"answer":"7070"}`},
		{"an answer that is not JSON", "/api/cards/c1/answer", "p1", `{`},
		{"an ask that is not JSON", "/api/asks", "", `{`},
		{"an ask without a session", "/api/asks", "", `{"project":"/work/shop","source":"story-1","asks":[{"question":"Q?","options":["a"]}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.post("s1", "story-1", "Which port?")
			before := e.board()

			got := e.do("POST", c.path, c.page, c.body)

			var errBody struct {
				Error string `json:"error"`
			}
			if got.status != 400 || json.Unmarshal([]byte(got.body), &errBody) != nil || errBody.Error == "" {
				t.Fatalf("expected 400 with an error text, got %d %q", got.status, got.body)
			}
			requireEqual(t, before, e.board(), "the board unchanged by the refused input")
		})
	}
}

func TestServer_New_refuses_a_log_line_it_cannot_apply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	line := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"card.exploded","data":{}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := log.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	_, err = server.New(server.Options{Log: l})

	if err == nil || !strings.HasPrefix(err.Error(), "cannot read log line 1: ") {
		t.Fatalf("expected error beginning %q, got %v", "cannot read log line 1: ", err)
	}
}
