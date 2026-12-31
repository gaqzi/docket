// Asks: posting them, their limits, restart, undo and withdrawing.
//
// Black-box budget: the happy path is the loop with its log lines, the unhappy
// path is a claim whose log write fails (the batch must not be lost). Restart,
// ids, session independence, error texts and invalid input are one rule each.
// What an answer, an undo, a send, a claim and a withdrawal do to a thread is
// tested without a server, in internal/thread and internal/things.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/server"
)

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
	text, err := json.Marshal(answers1)
	require.NoError(t, err, "expected the answers to marshal")
	e.requireJSON(`{"batch":"b1","text":`+string(text)+`}`, first, 200)
	require.Equal(t, reply{status: 204, body: ""}, second, "expected the second claim to return nothing")

	got := e.wireLines()
	want := []wireLine{
		{Seq: 1, Session: "s1", Action: "asks.posted"},
		{Seq: 2, Session: "p1", Action: "card.answered"},
		{Seq: 3, Session: "p1", Action: "session.sent"},
		{Seq: 4, Session: "s1", Action: "batch.claimed"},
	}
	require.Equal(t, want, got, "expected four lines, seq 1 to 4, with action and session")
}

func TestServer_an_action_that_cannot_be_logged_fails_and_changes_nothing(t *testing.T) {
	text, err := json.Marshal(answers1)
	require.NoError(t, err, "expected the answers to marshal")
	tests := []struct {
		name      string
		setup     func(e *env)
		act       func(e *env) reply
		wantRetry string
	}{
		{
			name:      "posting asks",
			setup:     func(*env) {},
			act:       func(e *env) reply { return e.post("s1", "story-1", "Which port?") },
			wantRetry: `{"ids":["c1"],"url":"` + docketURL + `"}`,
		},
		{
			name:      "answering a card",
			setup:     func(e *env) { e.post("s1", "story-1", "Which port?") },
			act:       func(e *env) reply { return e.answer("c1", "8080") },
			wantRetry: `{}`,
		},
		{
			name: "sending a session",
			setup: func(e *env) {
				e.post("s1", "story-1", "Which port?")
				e.answer("c1", "8080")
			},
			act:       func(e *env) reply { return e.send("s1") },
			wantRetry: `{"batch":"b1"}`,
		},
		{
			name: "claiming a batch",
			setup: func(e *env) {
				e.post("s1", "story-1", "Which port?")
				e.answer("c1", "8080")
				e.send("s1")
			},
			act:       func(e *env) reply { return e.claim("s1") },
			wantRetry: `{"batch":"b1","text":` + string(text) + `}`,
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

			require.Equal(t, 500, failed.status, "expected a failed log write to be a 500")
			require.True(t, strings.HasPrefix(e.errorText(failed, 500), "cannot write the log: "), "expected error beginning %q, got %q", "cannot write the log: ", failed.body)
			require.Equal(t, before, after, "expected the board unchanged by the failed action")
			e.requireJSON(tt.wantRetry, retried, 200)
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
		`{"id":"c1","source":"story-1","briefing":"the server story; the docs carry on","briefingDoc":`+para(briefing)+`,"kind":"story","question":"Which port?","options":["8080","9090"],`+
		`"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":`+para("It is free on every machine.")+`,"details":[{"title":"Today","body":"We log everything at info.","bodyDoc":`+para("We log everything at info.")+`}],`+
		`"status":"answered","answer":"8080"}]}],"home":"","units":[],"running":[],"scheduler":{"on":false,"runs":[],"slots":`+mustJSONString(unsetSlots())+`},"reports":[],"prefixes":[],"feed":[],"undo":"c1"}`,
		e.board(), 200)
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
		{"answering an unknown card", posted, "POST", "/api/threads/c9/answer", "p1", `{"answer":"8080"}`, 404, "unknown thread c9"},
		{"claiming for an unknown session", posted, "POST", "/api/sessions/s9/claim", "", "", 404, "unknown session s9"},
		{"answering a card that is already sent", sentCard, "POST", "/api/threads/c1/answer", "p1", `{"answer":"9090"}`, 409, "thread c1 already sent"},
		{"answering without the page header", posted, "POST", "/api/threads/c1/answer", "", `{"answer":"8080"}`, 400, "missing Docket-Page header"},
		{"later without the page header", posted, "POST", "/api/threads/c1/park", "", "", 400, "missing Docket-Page header"},
		{"an empty answer", posted, "POST", "/api/threads/c1/answer", "p1", `{"answer":""}`, 400, "answer is empty"},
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
		{"an answer that is not JSON", "/api/threads/c1/answer", "p1", `{`},
		{"an ask that is not JSON", "/api/asks", "", `{`},
		{"an ask without a session", "/api/asks", "", `{"project":"/work/shop","source":"story-1","kind":"story","briefing":"b","asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.post("s1", "story-1", "Which port?")
			before := e.board()

			got := e.do("POST", c.path, c.page, c.body)

			require.NotEmpty(t, e.errorText(got, 400), "expected 400 with an error text, got %q", got.body)
			require.Equal(t, before, e.board(), "expected the board unchanged by the refused input")
		})
	}
}

func TestServer_New_refuses_a_log_line_it_cannot_apply(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	line := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"card.exploded","data":{}}` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(line), 0o600), "expected the log to be written")
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")

	_, err = server.New(l, &testClock{}, docketURL, filepath.Join(t.TempDir(), "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))

	require.Error(t, err, "expected error beginning %q", "cannot read log line 1: ")
	require.True(t, strings.HasPrefix(err.Error(), "cannot read log line 1: "), "expected error beginning %q, got %v", "cannot read log line 1: ", err)
}

func TestServer_posting_asks_logs_the_whole_call_and_later_logs_card_later(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	posted := e.postCall(okCall(okAsk("Which port?"), okAsk("Which host?")))
	marked := e.later("c2")

	e.requireJSON(`{"ids":["c1","c2"],"url":"`+docketURL+`"}`, posted, 200)
	e.requireJSON(`{}`, marked, 200)
	lines := e.logged()
	require.Len(t, lines, 2, "expected two log lines")
	var gotPosted, wantPosted, gotLater any
	require.NoError(t, json.Unmarshal(lines[0].Data, &gotPosted, logjson.Reading), "expected the asks.posted data to be JSON")
	require.NoError(t, json.Unmarshal([]byte(`{"format":"kind","project":"/work/shop","source":"story-1","kind":"story","briefing":"the server story; the docs carry on","asks":[`+
		`{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]},`+
		`{"id":"c2","question":"Which host?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We log everything at info."}]}]}`), &wantPosted), "expected the wanted data to be JSON")
	require.NoError(t, json.Unmarshal(lines[1].Data, &gotLater, logjson.Reading), "expected the card.later data to be JSON")
	require.Equal(t, "asks.posted", lines[0].Action, "expected the first line's action")
	require.Equal(t, "s1", lines[0].Session, "expected the first line's session")
	require.Equal(t, wantPosted, gotPosted, "expected the asks.posted data with briefing and every ask field")
	require.Equal(t, "card.later", lines[1].Action, "expected the second line's action")
	require.Equal(t, "p1", lines[1].Session, "expected the second line's session, the page")
	require.Equal(t, map[string]any{"card": "c2"}, gotLater, "expected the card.later data")
}

func TestServer_accepts_a_call_at_the_limits_of_options_and_details(t *testing.T) {
	t.Parallel()
	nine := []string{"o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8", "o9"}
	eight := []detail{{"d1", "b", ""}, {"d2", "b", ""}, {"d3", "b", ""}, {"d4", "b", ""}, {"d5", "b", ""}, {"d6", "b", ""}, {"d7", "b", ""}, {"d8", "b", ""}}
	e := fresh(t)

	got := e.postCall(okCall(okAsk("Q?").with(func(a *ask) { a.Options, a.Details = nine, eight })))

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, got, 200)
}

func TestServer_refuses_a_call_with_its_first_failure_only_and_adds_nothing(t *testing.T) {
	t.Parallel()
	ten := []string{"o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8", "o9", "o10"}
	nine := []detail{{"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}, {"d", "b", ""}}
	const (
		needSource    = "A call that opens threads needs a source and at least one thread, and each thread must ask the owner something: a question with options."
		needBriefing  = "A call that opens threads needs a briefing: where the work stands and what waits on the answers."
		needQuestion1 = "Entry 1 in asks: a thread must ask something, so it needs a question and a recommendation."
		needQuestion2 = "Entry 2 in asks: a thread must ask something, so it needs a question and a recommendation."
		needOptions1  = "Entry 1 in asks: a thread needs two to nine options that could settle its question; put the one you suggest first, the same choice as its recommendation."
		needWhy1      = "Entry 1 in asks: a thread needs a why, two or three lines on why the recommendation beats the others."
		badOption1    = "Entry 1 in asks: the thread has a detail for an option it does not list."
		badOption2    = "Entry 2 in asks: the thread has a detail for an option it does not list."
		tooMany1      = "Entry 1 in asks: the thread has more than eight details."
		needKind      = "A call that opens threads needs a kind: security, bug, review, story, or a short tag of your own."
	)
	kindOf := func(kind any) call {
		return okCall(okAsk("Q1?")).with(func(c *call) { c.Kind = kind })
	}
	noQuestion := func(a *ask) { a.Question = "" }
	oneOption := func(a *ask) { a.Options = []string{"8080"} }
	noWhy := func(a *ask) { a.Why = "" }
	nineDetails := func(a *ask) { a.Details = nine }
	otherOption := func(option string) func(*ask) {
		return func(a *ask) {
			a.Details = []detail{{"Today", "We log everything at info.", ""}, {"Why", "Because.", option}}
		}
	}
	cases := []struct {
		name string
		call call
		want string
	}{
		{"ask 1 with a detail for an option it does not list", okCall(okAsk("Q1?").with(otherOption("7070"))), badOption1},
		{"ask 1 with a detail whose option differs from a listed one in case", okCall(okAsk("Q1?").with(func(a *ask) { a.Options = []string{"Alpha", "Beta"} }).with(otherOption("alpha"))), badOption1},
		{"ask 1 with a detail whose option is its option with a space after it", okCall(okAsk("Q1?").with(otherOption("8080 "))), badOption1},
		{"ask 2 with a detail for an option it does not list, though ask 1 lists it", okCall(okAsk("Q1?").with(func(a *ask) { a.Options = []string{"7070", "8080"} }).with(otherOption("7070")), okAsk("Q2?").with(otherOption("7070"))), badOption2},
		{"no briefing", okCall(okAsk("Q1?")).with(func(c *call) { c.Briefing = "" }), needBriefing},
		{"only blocks", okCall(okAsk("Q1?")).with(func(c *call) { c.Briefing, c.Blocks = "", "the server story" }), needBriefing},
		{"ask 1 with no why", okCall(okAsk("Q1?").with(noWhy)), needWhy1},
		{"no source", okCall(okAsk("Q1?")).with(func(c *call) { c.Source = "" }), needSource},
		{"source and no asks", okCall(), needSource},
		{"an empty project", okCall(okAsk("Q1?")).with(func(c *call) { c.Project = "" }), "project is empty"},
		{"ask 2 with no question", okCall(okAsk("Q1?"), okAsk("Q2?").with(noQuestion)), needQuestion2},
		{"ask 1 with no recommendation", okCall(okAsk("Q1?").with(func(a *ask) { a.Recommendation = "" })), needQuestion1},
		{"ask 1 with the one option 8080", okCall(okAsk("Q1?").with(oneOption)), needOptions1},
		{"ask 1 with ten options", okCall(okAsk("Q1?").with(func(a *ask) { a.Options = ten })), needOptions1},
		{"ask 1 with nine details", okCall(okAsk("Q1?").with(nineDetails)), tooMany1},
		{"no source and no briefing", okCall(okAsk("Q1?")).with(func(c *call) { c.Source, c.Briefing = "", "" }), needSource},
		{"no asks and no briefing", okCall().with(func(c *call) { c.Briefing = "" }), needSource},
		{"no briefing and ask 1 with no why", okCall(okAsk("Q1?").with(noWhy)).with(func(c *call) { c.Briefing = "" }), needBriefing},
		{"ask 1 with no why and ask 2 with no question", okCall(okAsk("Q1?").with(noWhy), okAsk("Q2?").with(noQuestion)), needWhy1},
		{"ask 1 with no question and one option", okCall(okAsk("Q1?").with(noQuestion).with(oneOption)), needQuestion1},
		{"ask 1 with one option and no why", okCall(okAsk("Q1?").with(oneOption).with(noWhy)), needOptions1},
		{"ask 1 with no why and nine details", okCall(okAsk("Q1?").with(noWhy).with(nineDetails)), needWhy1},
		{"no kind", kindOf(nil), needKind},
		{"an empty kind", kindOf(""), needKind},
		{"a kind of only spaces", kindOf("   "), needKind},
		{"a kind of only a no-break space", kindOf("\u00a0"), needKind},
		{"a kind with a line break", kindOf("a\nb"), "kind must not contain control characters such as line breaks or tabs."},
		{"a kind of 41 bytes", kindOf(strings.Repeat("x", 41)), "kind is 41 bytes; the limit is 40."},
		{"a topic with a line break", okCall(okAsk("Q1?")).with(func(c *call) { c.Topic = "a\nb" }), "topic must not contain control characters such as line breaks or tabs."},
		{"a topic of 201 characters", okCall(okAsk("Q1?")).with(func(c *call) { c.Topic = strings.Repeat("x", 201) }), "topic is 201 bytes; the limit is 200."},
		{"no source and no kind", kindOf(nil).with(func(c *call) { c.Source = "" }), needSource},
		{"no briefing and no kind", kindOf(nil).with(func(c *call) { c.Briefing = "" }), needBriefing},
		{"a briefing of 20001 bytes and a kind of 41", kindOf(strings.Repeat("x", 41)).with(func(c *call) { c.Briefing = strings.Repeat("x", 20001) }), "briefing is 20001 bytes; the limit is 20000."},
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
			require.Equal(t, boardBefore, e.board(), "expected no card added")
			require.Equal(t, logBefore, e.logged(), "expected nothing logged")
		})
	}
}

func TestServer_the_url_in_the_answer_to_an_ask_is_the_configured_one_not_the_host_header(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	body, err := json.Marshal(okCall(okAsk("Which port?")))
	require.NoError(t, err, "expected the call to marshal")

	got := e.exec(request{method: "POST", path: "/api/asks", host: "localhost:" + e.port(), headers: map[string]string{"Content-Type": "application/json"}, body: string(body)})

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, got, 200)
}

// Undo: POST /api/undo takes back the last pick, as a card.undone line.

func (e *env) undo() reply {
	e.t.Helper()
	return e.do("POST", "/api/undo", "p1", "")
}

func TestServer_undo_restores_the_last_pick_names_the_card_and_logs_card_undone_under_the_page(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	e.later("c1")
	before := len(e.logged())

	got := e.do("POST", "/api/undo", "p9", "")

	e.requireJSON(`{"card":"c1"}`, got, 200)
	e.requireJSON(withUndo(boardOf(4, shopCard("c1", "Which port?", "answered", "8080")), "c1"), e.board(), 200)
	logs := e.logged()
	require.Len(t, logs, before+1, "expected one line added by the undo")
	last := logs[len(logs)-1]
	var data map[string]string
	require.NoError(t, json.Unmarshal(last.Data, &data, logjson.Reading), "expected JSON data, got %q", last.Data)
	type line struct {
		Seq     int
		Session string
		Action  string
		Data    map[string]string
	}
	require.Equal(t, line{4, "p9", "card.undone", map[string]string{"card": "c1"}}, line{last.Seq, last.Session, last.Action, data}, "expected the line the undo logged")
}

func TestServer_undo_with_nothing_to_undo_answers_409_and_logs_nothing(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	boardBefore, logBefore := e.board(), e.logged()

	got := e.undo()

	e.requireRefused(got, 409, "nothing to undo")
	e.requireUnchanged(boardBefore, logBefore)
}

func TestServer_undo_without_a_page_id_answers_400_and_logs_nothing(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	boardBefore, logBefore := e.board(), e.logged()

	got := e.do("POST", "/api/undo", "", "")

	e.requireRefused(got, 400, "Docket-Page")
	e.requireUnchanged(boardBefore, logBefore)
}

// Withdraw: POST /api/sessions/{session}/withdraw takes a session's own cards
// off the docket, as one cards.withdrawn line.

func (e *env) withdraw(session, cards string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/withdraw", "", `{"cards":`+cards+`}`)
}

func TestServer_a_withdrawal_answers_the_cards_in_the_order_given(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s1", "story-1", "Which host?")

	got := e.withdraw("s1", `["c2","c1"]`)

	e.requireJSON(`{"withdrawn":["c2","c1"]}`, got, 200)
}

func TestServer_refuses_a_withdrawal_with_its_status_and_text_and_changes_nothing(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "9090")
	e.send("s1")
	boardBefore, logBefore := e.board(), e.logged()

	got := e.withdraw("s1", `["c1"]`)

	e.requireRefused(got, 409, "thread c1 was already answered: b")
	e.requireUnchanged(boardBefore, logBefore)
}

func TestServer_a_withdrawal_that_cannot_be_logged_fails_and_changes_nothing(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	boardBefore, logBefore := e.board(), e.logged()
	e.log.fail = true

	got := e.withdraw("s1", `["c1"]`)

	require.Equal(t, 500, got.status, "expected the status of a withdrawal that could not be logged")
	e.log.fail = false
	e.requireUnchanged(boardBefore, logBefore)
}
