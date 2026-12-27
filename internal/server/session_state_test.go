// Black-box budget: a waiting session flagged on the board with its last
// message is the happy path of the state boundary (POST
// /api/sessions/{session}/state), and a state whose log write fails is the
// unhappy one. What is logged and what is refused are one rule each. When the
// flag shows, the changes since a seq and what a restart keeps are tested in
// internal/board.

package server_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

const migrating = `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"I'll run the migration now.","project":"/work/shop"}`

const prompted = `{"status":"waiting","waitingFor":"permission prompt","project":"/work/shop"}`

func (e *env) state(session, body string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/state", "", body)
}

// stateLines is the number of session.state lines in the log.
func (e *env) stateLines() int {
	e.t.Helper()
	n := 0
	for _, l := range e.logged() {
		n += strings.Count(l.Action, "session.state")
	}
	return n
}

type flaggedSession struct {
	Session string            `json:"session"`
	Cards   []sinceCard       `json:"cards"`
	Waiting map[string]string `json:"waiting"`
}

// flagged is the sessions of a board reply of sessions with no lastMessage.
func (e *env) flagged(got boardReply) []flaggedSession {
	e.t.Helper()
	require.Equal(e.t, 200, got.status, "expected status 200 with a board, got body %q", got.body)
	var b struct {
		Sessions []flaggedSession `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board of waiting texts, got %q", got.body)
	return b.Sessions
}

type waitingDoc struct {
	WaitingFor string          `json:"waitingFor"`
	Message    string          `json:"message"`
	MessageDoc json.RawMessage `json:"messageDoc"`
}

// waiting is the flag of the board's only session.
func (e *env) waiting() waitingDoc {
	e.t.Helper()
	got := e.board()
	var b struct {
		Sessions []struct {
			Waiting *waitingDoc `json:"waiting"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board, got %d %q", got.status, shorten(got.body))
	require.Len(e.t, b.Sessions, 1, "expected a board of one session, got %d %q", got.status, shorten(got.body))
	require.NotNil(e.t, b.Sessions[0].Waiting, "expected the session to be waiting, got %d %q", got.status, shorten(got.body))
	return *b.Sessions[0].Waiting
}

func TestServer_a_waiting_session_is_flagged_on_the_board_with_its_last_message_as_markdown(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s2", "story-1", "Which disk?")

	posted := e.state("s1", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"# Plan\n\nI'll run the **migration** now.","project":"/work/shop"}`)
	got := e.do("GET", "/api/board", "", "")

	e.requireJSON(`{}`, posted, 200)
	e.requireJSON(`{"seq":3,"whole":true,"sessions":[`+
		`{"session":"s1","project":"/work/shop","cards":[`+shopCard("c1", "Which port?", "open", "")+`],`+
		`"waiting":{"waitingFor":"permission prompt","message":"# Plan\n\nI'll run the **migration** now.","messageDoc":[`+
		`{"kind":"heading","level":1,"inlines":[{"kind":"text","text":"Plan"}]},`+
		`{"kind":"paragraph","inlines":[{"kind":"text","text":"I'll run the "},{"kind":"strong","inlines":[{"kind":"text","text":"migration"}]},{"kind":"text","text":" now."}]}]}},`+
		`{"session":"s2","project":"/work/shop","cards":[`+shopCard("c2", "Which disk?", "open", "")+`]}],`+
		`"home":"","units":[],"running":[],"scheduler":{"on":false,"runs":[]},"reports":[],"prefixes":[],"feed":[]}`, got, 200)
}

func TestServer_a_state_that_cannot_be_logged_fails_and_is_logged_when_posted_again(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	e.log.fail = true

	failed := e.state("s1", prompted)
	shown := e.flagged(e.getBoard("", ""))
	e.log.fail = false
	again := e.state("s1", prompted)

	e.requireRefused(failed, 500, "disk full")
	require.Equal(t, []flaggedSession{{Session: "s1", Cards: []sinceCard{{"c1", "open"}}}}, shown, "expected s1 not flagged after the failed write")
	e.requireJSON(`{}`, again, 200)
	require.Equal(t, 1, e.stateLines(), "expected the state posted again to be logged")
}

func TestServer_logs_a_later_state_s_message_only_when_it_differs_from_the_one_held(t *testing.T) {
	t.Parallel()
	busy := strings.Replace(migrating, `"waiting"`, `"busy"`, 1)
	changed := strings.Replace(migrating, "migration", "tests", 1)
	tests := []struct {
		name  string
		first string
		next  string
		want  string
	}{
		{"an unchanged message is marked in its place", migrating, busy,
			`{"status":"busy","waitingFor":"permission prompt","sameMessage":true,"project":"/work/shop"}`},
		{"a changed message is logged", migrating, changed, changed},
		{"a dropped message leaves no mark", migrating, prompted, prompted},
		{"no message before or after leaves no mark", prompted, `{"status":"busy","project":"/work/shop"}`,
			`{"status":"busy","project":"/work/shop"}`},
		{"a sameMessage sent by the client is not logged", migrating,
			`{"status":"waiting","waitingFor":"permission prompt","sameMessage":true,"project":"/work/shop"}`, prompted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := fresh(t)
			e.state("s1", tt.first)

			got := e.state("s1", tt.next)

			e.requireJSON(`{}`, got, 200)
			lines := e.logged()
			require.Len(t, lines, 2, "expected a line for each state")
			require.Equal(t, decodeMap(t, tt.want), decodeMap(t, string(lines[1].Data)), "expected the second line's data")
		})
	}
}

func TestServer_logs_a_state_only_when_its_status_waitingFor_or_lastMessage_changes(t *testing.T) {
	t.Parallel()
	keep := func(e *env) *env { return e }
	busy := strings.Replace(migrating, `"waiting"`, `"busy"`, 1)
	markedBusy := func(e *env) *env {
		e.state("s1", busy)
		return e
	}
	off := func(session string) func(e *env) *env {
		return func(e *env) *env {
			e.requireJSON(`{}`, e.exec(docketOffRequest(session)), 200)
			return e
		}
	}
	tests := []struct {
		name    string
		between func(e *env) *env
		next    string
		want    int
	}{
		{"the same state", keep, migrating, 1},
		{"only another project", keep, strings.Replace(migrating, "/work/shop", "/work/docs", 1), 1},
		{"another status", keep, strings.Replace(migrating, `"waiting"`, `"busy"`, 1), 2},
		{"another waitingFor", keep, strings.Replace(migrating, "permission prompt", "input needed", 1), 2},
		{"another lastMessage", keep, strings.Replace(migrating, "migration", "tests", 1), 2},
		{"the same state after an unchanged message", markedBusy, busy, 2},
		{"the same state with a sameMessage sent by the client", keep, strings.Replace(migrating, `"project"`, `"sameMessage":true,"project"`, 1), 1},
		{"the same state after docket was turned off", off("s1"), migrating, 2},
		{"the same state posted twice after docket was turned off", func(e *env) *env {
			off("s1")(e).state("s1", migrating)
			return e
		}, migrating, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := fresh(t)
			e.state("s1", migrating)
			e = tt.between(e)

			got := e.state("s1", tt.next)

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, tt.want, e.stateLines(), "expected the session.state lines in the log")
		})
	}
}

// stateBody is a waiting state's body with the given fields.
func stateBody(project, waitingFor, lastMessage string) string {
	return mustJSONString(map[string]string{"status": "waiting", "waitingFor": waitingFor, "lastMessage": lastMessage, "project": project})
}

func TestServer_refuses_a_state_with_a_bad_session_status_project_or_waitingFor_and_logs_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		session string
		body    string
		want    string
	}{
		{"a status of another word", "s1", `{"status":"sleeping","project":"/work/shop"}`, `status "sleeping"`},
		{"a session of 129 characters", strings.Repeat("s", 129), prompted, "session must be 1 to 128"},
		{"a session with a space", "s%201", prompted, "session must be 1 to 128"},
		{"a session with a slash", "a%2Fb", prompted, "session must be 1 to 128"},
		{"an empty project", "s1", stateBody("", "permission prompt", "Done."), "project"},
		{"a project of 1001 bytes in 501 characters", "s1", stateBody(strings.Repeat("é", 500)+"p", "permission prompt", "Done."), "project is 1001 bytes"},
		{"a waitingFor of 201 bytes", "s1", stateBody("/work/shop", strings.Repeat("w", 201), "Done."), "waitingFor is 201 bytes"},
		{"a waitingFor with a line break", "s1", stateBody("/work/shop", "permission\nprompt", "Done."), "waitingFor must not contain control characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := fresh(t)

			got := e.state(tt.session, tt.body)

			e.requireRefused(got, 400, tt.want)
			require.Empty(t, e.logged(), "expected nothing logged")
		})
	}
}

func TestServer_logs_a_state_under_its_session_as_posted_up_to_its_limits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		session string
		body    string
	}{
		{"every key", "s1", migrating},
		{"no waitingFor and no lastMessage", "s1", `{"status":"busy","project":"/work/shop"}`},
		{"a session of 128 characters", strings.Repeat("s", 128), prompted},
		{"a project of 1000 bytes", "s1", stateBody(strings.Repeat("p", 1000), "permission prompt", "Done.")},
		{"a waitingFor of 200 bytes", "s1", stateBody("/work/shop", strings.Repeat("w", 200), "Done.")},
		{"a lastMessage of 100,000 characters over two lines", "s1", stateBody("/work/shop", "permission prompt", "a\n"+strings.Repeat("m", 99998))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := fresh(t)

			got := e.state(tt.session, tt.body)

			e.requireJSON(`{}`, got, 200)
			lines := e.logged()
			count := len(lines)
			require.Equal(t, 1, count, "expected one line in the log")
			require.Equal(t, tt.session, lines[0].Session, "expected the line's session")
			want, data := decodeMap(t, tt.body), decodeMap(t, string(lines[0].Data))
			same := reflect.DeepEqual(want, data)
			require.True(t, same, "expected the line's data to be the %d bytes posted, got %d bytes: want %.200v, got %.200v; %s", len(tt.body), len(lines[0].Data), want, data, testsetup.FirstDifference(want, data))
		})
	}
}

func TestServer_refuses_a_state_that_is_not_application_json_with_415_and_logs_nothing(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.exec(request{method: "POST", path: "/api/sessions/s1/state", headers: map[string]string{"Content-Type": "text/plain"}, body: prompted})

	e.requireRefused(got, 415, "application/json")
	require.Empty(t, e.logged(), "expected nothing logged")
}
