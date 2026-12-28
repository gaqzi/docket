// A session's asks sent again with the same Docket-Change id, after their first
// reply was lost, are queued and notified once. A resent withdraw, asks resent
// after a restart, the log's format, copies arriving at once and refused ids are
// rows of the tables in change_test.go, and the asks.posted lines the board
// refuses are in internal/things/board_test.go.

package server_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// asksRequest is a session's POST of the call.
func asksRequest(c call) request {
	return request{method: "POST", path: "/api/asks", headers: map[string]string{"Content-Type": "application/json"}, body: mustJSONString(c)}
}

// withdrawRequest is session s1's POST of the withdraw body.
func withdrawRequest(body string) request {
	return request{method: "POST", path: "/api/sessions/s1/withdraw", headers: map[string]string{"Content-Type": "application/json"}, body: body}
}

func TestServer_asks_resent_after_their_reply_was_lost_are_queued_and_notified_once(t *testing.T) {
	t.Parallel()
	e, p := notifying(t)
	phone := p.device(t, "phone")
	e.turnOn("p1:1", phone)
	asks := changed("k1", asksRequest(okCall(okAsk("Which port?"))))
	e.given(asks) // the session never sees this reply

	resent := e.exec(asks)

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, resent, 200)
	require.Equal(t, map[string]string{"c1": "open"}, e.statuses(), "expected one card on the board")
	require.Len(t, e.lines("asks.posted"), 1, "expected one asks.posted line")
	p.messages(t, phone)
}

func TestServer_starts_on_a_log_of_asks_and_withdrawals_from_before_and_after_their_change_ids(t *testing.T) {
	t.Parallel()
	withdrawnLine := func(seq, data string) string {
		return `{"seq":` + seq + `,"at":"2026-12-17T10:00:00Z","session":"s1","action":"cards.withdrawn","data":` + data + `}` + "\n"
	}
	asksLine := func(seq, first, second, fields string) string {
		return `{"seq":` + seq + `,"at":"2026-12-17T10:00:00Z","session":"s1","action":"asks.posted","data":{` + fields + `,"kind":"bug","project":"/work/shop","source":"story-1","briefing":"b","asks":[` +
			`{"id":"` + first + `","question":"q","options":["8080","9090"],"recommendation":"r","why":"w","details":[]},` +
			`{"id":"` + second + `","question":"q","options":["8080","9090"],"recommendation":"r","why":"w","details":[]}]}}` + "\n"
	}
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, asksLine("1", "c1", "c2", `"format":"kind"`)+
		asksLine("2", "c3", "c4", `"format":"kind-change","change":"k1"`)+
		withdrawnLine("3", `{"cards":["c1"]}`)+
		withdrawnLine("4", `{"cards":["c3"],"change":"k2","format":"change"}`))

	e := start(t, path)

	require.Equal(t, map[string]string{"c1": "withdrawn", "c2": "open", "c3": "withdrawn", "c4": "open"}, e.statuses(), "expected c2 and c4 open, c1 and c3 withdrawn")
}
