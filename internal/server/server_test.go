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
	h, err := server.New(server.Options{Log: fl, URL: docketURL})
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

const docketURL = "http://100.89.80.60:4747/"

type detail struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type ask struct {
	Question       string   `json:"question"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Why            string   `json:"why"`
	Details        []detail `json:"details"`
}

type call struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Source  string `json:"source"`
	Blocks  string `json:"blocks"`
	Asks    []ask  `json:"asks"`
}

const blocks = "the server story; the docs carry on"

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
	return call{Session: "s1", Project: "/work/shop", Source: "story-1", Blocks: blocks, Asks: asks}
}

func (c call) with(change func(*call)) call {
	change(&c)
	return c
}

func (e *env) postCall(c call) reply {
	e.t.Helper()
	body, err := json.Marshal(c)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do("POST", "/api/asks", "", string(body))
}

func (e *env) post(session, source, question string) reply {
	e.t.Helper()
	return e.postCall(okCall(okAsk(question)).with(func(c *call) { c.Session, c.Source = session, source }))
}

func (e *env) later(card string) reply {
	e.t.Helper()
	return e.do("POST", "/api/cards/"+card+"/later", "p1", "")
}

type logged struct {
	Seq     int             `json:"seq"`
	Session string          `json:"session"`
	Action  string          `json:"action"`
	Data    json.RawMessage `json:"data"`
}

func (e *env) logged() []logged {
	e.t.Helper()
	raw, err := os.ReadFile(e.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		e.t.Fatal(err)
	}
	var lines []logged
	for _, l := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var w logged
		if err := json.Unmarshal([]byte(l), &w); err != nil {
			e.t.Fatalf("expected a JSON line, got %q", l)
		}
		lines = append(lines, w)
	}
	return lines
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

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, posted, 200)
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
			wantRetry: func(e *env) string { return `{"ids":["c1"],"url":"` + docketURL + `"}` },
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
		`{"id":"c1","source":"story-1","blocks":"the server story; the docs carry on","question":"Which port?","options":["8080","9090"],`+
		`"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}],`+
		`"status":"answered","answer":"8080"}]}]}`,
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

	e.requireJSON(`{"ids":["c2"],"url":"`+docketURL+`"}`, posted, 200)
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

func TestServer_claiming_one_session_leaves_another_sessions_answered_card_answered(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s3", "story-4", "Which host?")
	e.answer("c1", "8080")
	e.answer("c2", "9090")
	e.send("s1")

	claimed := e.claim("s3")
	board := e.board()

	requireEqual(t, 204, claimed.status, "claiming s3, which was never sent, to return nothing")
	var got struct {
		Sessions []struct {
			Session string `json:"session"`
			Cards   []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(board.body), &got); err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, s := range got.Sessions {
		for _, c := range s.Cards {
			statuses[s.Session+"/"+c.ID] = c.Status
		}
	}
	requireEqual(t, map[string]string{"s1/c1": "sent", "s3/c2": "answered"}, statuses, "s1's card sent and s3's card still answered")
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
		{"later for an unknown card", posted, "POST", "/api/cards/c9/later", "p1", "", 404, "unknown card c9"},
		{"later for a card that is already sent", sentCard, "POST", "/api/cards/c1/later", "p1", "", 409, "card c1 already sent"},
		{"later without the page header", posted, "POST", "/api/cards/c1/later", "", "", 400, "missing Docket-Page header"},
		{"an empty answer", posted, "POST", "/api/cards/c1/answer", "p1", `{"answer":""}`, 400, "answer is empty"},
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
		{"an answer that is not JSON", "/api/cards/c1/answer", "p1", `{`},
		{"an ask that is not JSON", "/api/asks", "", `{`},
		{"an ask without a session", "/api/asks", "", `{"project":"/work/shop","source":"story-1","blocks":"b","asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`},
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

	_, err = server.New(server.Options{Log: l, URL: docketURL})

	if err == nil || !strings.HasPrefix(err.Error(), "cannot read log line 1: ") {
		t.Fatalf("expected error beginning %q, got %v", "cannot read log line 1: ", err)
	}
}

func TestServer_accepts_a_typed_answer_and_a_new_answer_on_a_later_card(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s1", "story-1", "Which host?")

	typed := e.answer("c1", "no, drop it")
	marked := e.later("c1")
	again := e.answer("c1", "7070")
	e.later("c2")
	b := e.board()

	e.requireJSON(`{}`, typed, 200)
	e.requireJSON(`{}`, marked, 200)
	e.requireJSON(`{}`, again, 200)
	var got struct {
		Sessions []struct {
			Cards []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
				Answer string `json:"answer"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(b.body), &got); err != nil {
		t.Fatalf("expected a JSON board, got %q", b.body)
	}
	type card struct{ ID, Status, Answer string }
	var cards []card
	for _, c := range got.Sessions[0].Cards {
		cards = append(cards, card{c.ID, c.Status, c.Answer})
	}
	requireEqual(t, []card{{"c1", "answered", "7070"}, {"c2", "later", ""}}, cards, "c1 answered with the typed text and c2 later")
}

func TestServer_posting_asks_logs_the_whole_call_and_later_logs_card_later(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	posted := e.postCall(okCall(okAsk("Which port?"), okAsk("Which host?")))
	marked := e.later("c2")

	e.requireJSON(`{"ids":["c1","c2"],"url":"`+docketURL+`"}`, posted, 200)
	e.requireJSON(`{}`, marked, 200)
	lines := e.logged()
	requireEqual(t, 2, len(lines), "two log lines")
	var gotPosted, wantPosted, gotLater any
	if err := json.Unmarshal(lines[0].Data, &gotPosted); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"project":"/work/shop","source":"story-1","blocks":"the server story; the docs carry on","asks":[`+
		`{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]},`+
		`{"id":"c2","question":"Which host?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}]}`), &wantPosted); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(lines[1].Data, &gotLater); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, "asks.posted", lines[0].Action, "the first line's action")
	requireEqual(t, "s1", lines[0].Session, "the first line's session")
	requireEqual(t, wantPosted, gotPosted, "the asks.posted data with blocks and every ask field")
	requireEqual(t, "card.later", lines[1].Action, "the second line's action")
	requireEqual(t, "p1", lines[1].Session, "the second line's session, the page")
	requireEqual(t, map[string]any{"card": "c2"}, gotLater, "the card.later data")
}

func TestServer_a_second_send_answers_409_and_logs_one_session_sent(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	e.send("s1")

	second := e.send("s1")

	e.requireJSON(`{"error":"nothing to send"}`, second, 409)
	var sentLines int
	for _, l := range e.logged() {
		if l.Action == "session.sent" {
			sentLines++
		}
	}
	requireEqual(t, 1, sentLines, "one session.sent line")
}

func TestServer_a_claimed_batch_is_not_handed_out_again_after_docket_restarts(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	e.send("s1")
	e.claim("s1")

	e = e.restart()
	got := e.claim("s1")

	requireEqual(t, reply{status: 204, body: ""}, got, "the claim after a restart to return nothing")
}

func TestServer_sending_takes_the_answered_cards_and_the_claim_names_the_rest(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s1", "story-1", "Which host?")
	e.post("s1", "story-2", "Rename the package?")
	e.answer("c1", "no, drop it")
	e.later("c2")

	sent := e.send("s1")
	claim := e.claim("s1")
	b := e.board()

	e.requireJSON(`{"batch":"b1"}`, sent, 200)
	text := "My answers to your asks, by card id:\n\nFrom story-1:\n- c1 (Which port?): no, drop it\n\n" +
		"Not answered yet, so assume nothing for them: c2 (Which host?); c3 (Rename the package?)\n"
	e.requireJSON(`{"batch":"b1","text":`+string(mustJSON(text))+`}`, claim, 200)
	var got struct {
		Sessions []struct {
			Cards []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"cards"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(b.body), &got); err != nil {
		t.Fatalf("expected a JSON board, got %q", b.body)
	}
	type card struct{ ID, Status string }
	var cards []card
	for _, c := range got.Sessions[0].Cards {
		cards = append(cards, card{c.ID, c.Status})
	}
	requireEqual(t, []card{{"c1", "sent"}, {"c2", "later"}, {"c3", "open"}}, cards, "only the answered card sent")
}

func TestServer_accepts_a_call_at_the_limits_of_options_and_details(t *testing.T) {
	t.Parallel()
	nine := []string{"o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8", "o9"}
	eight := []detail{{"d1", "b"}, {"d2", "b"}, {"d3", "b"}, {"d4", "b"}, {"d5", "b"}, {"d6", "b"}, {"d7", "b"}, {"d8", "b"}}
	e := fresh(t)

	got := e.postCall(okCall(okAsk("Q?").with(func(a *ask) { a.Options, a.Details = nine, eight })))

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, got, 200)
}

func TestServer_refuses_a_call_with_its_first_failure_only_and_adds_nothing(t *testing.T) {
	t.Parallel()
	ten := []string{"o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8", "o9", "o10"}
	nine := []detail{{"d", "b"}, {"d", "b"}, {"d", "b"}, {"d", "b"}, {"d", "b"}, {"d", "b"}, {"d", "b"}, {"d", "b"}, {"d", "b"}}
	const (
		needSource    = "An ask call needs a source and at least one ask."
		needBlocks    = "An ask call needs blocks: what waits on the answers and what carries on meanwhile."
		needQuestion1 = "Ask 1 needs a question and a recommendation."
		needQuestion2 = "Ask 2 needs a question and a recommendation."
		needOptions1  = "Ask 1 needs two to nine options: put the one you suggest first, the same choice as its recommendation."
		needWhy1      = "Ask 1 needs a why: two or three lines on why the recommendation beats the others."
		tooMany1      = "Ask 1 has more than eight details."
	)
	noQuestion := func(a *ask) { a.Question = "" }
	oneOption := func(a *ask) { a.Options = []string{"8080"} }
	noWhy := func(a *ask) { a.Why = "" }
	nineDetails := func(a *ask) { a.Details = nine }
	cases := []struct {
		name string
		call call
		want string
	}{
		{"no blocks", okCall(okAsk("Q1?")).with(func(c *call) { c.Blocks = "" }), needBlocks},
		{"ask 1 with no why", okCall(okAsk("Q1?").with(noWhy)), needWhy1},
		{"no source", okCall(okAsk("Q1?")).with(func(c *call) { c.Source = "" }), needSource},
		{"source and no asks", okCall(), needSource},
		{"ask 2 with no question", okCall(okAsk("Q1?"), okAsk("Q2?").with(noQuestion)), needQuestion2},
		{"ask 1 with no recommendation", okCall(okAsk("Q1?").with(func(a *ask) { a.Recommendation = "" })), needQuestion1},
		{"ask 1 with the one option 8080", okCall(okAsk("Q1?").with(oneOption)), needOptions1},
		{"ask 1 with ten options", okCall(okAsk("Q1?").with(func(a *ask) { a.Options = ten })), needOptions1},
		{"ask 1 with nine details", okCall(okAsk("Q1?").with(nineDetails)), tooMany1},
		{"no source and no blocks", okCall(okAsk("Q1?")).with(func(c *call) { c.Source, c.Blocks = "", "" }), needSource},
		{"no asks and no blocks", okCall().with(func(c *call) { c.Blocks = "" }), needSource},
		{"no blocks and ask 1 with no why", okCall(okAsk("Q1?").with(noWhy)).with(func(c *call) { c.Blocks = "" }), needBlocks},
		{"ask 1 with no why and ask 2 with no question", okCall(okAsk("Q1?").with(noWhy), okAsk("Q2?").with(noQuestion)), needWhy1},
		{"ask 1 with no question and one option", okCall(okAsk("Q1?").with(noQuestion).with(oneOption)), needQuestion1},
		{"ask 1 with one option and no why", okCall(okAsk("Q1?").with(oneOption).with(noWhy)), needOptions1},
		{"ask 1 with no why and nine details", okCall(okAsk("Q1?").with(noWhy).with(nineDetails)), needWhy1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.post("s1", "story-1", "Which port?")
			boardBefore := e.board()
			logBefore := e.logged()

			got := e.postCall(c.call)

			e.requireJSON(`{"error":`+string(mustJSON(c.want))+`}`, got, 400)
			requireEqual(t, boardBefore, e.board(), "no card added")
			requireEqual(t, logBefore, e.logged(), "nothing logged")
		})
	}
}

func TestServer_the_url_in_the_answer_to_an_ask_is_the_configured_one_not_the_host_header(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	body, err := json.Marshal(okCall(okAsk("Which port?")))
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest("POST", e.srv.URL+"/api/asks", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "other.example:9999"

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, reply{status: res.StatusCode, body: string(got)}, 200)
}
