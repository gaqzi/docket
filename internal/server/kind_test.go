// The kind of an ask call: how it is logged and shown. The calls refused for
// their kind are rows of
// TestServer_refuses_a_call_with_its_first_failure_only_and_adds_nothing. What
// a log of older and newer lines gives is in internal/thread/current_test.go;
// the other kind cases, and which asks.posted lines the board refuses, are in
// internal/things/board_test.go.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/server"
)

// cardFields is the id and the named field of each card on the board, in its
// order; the field is nil on a card that carries none.
func (e *env) cardFields(name string) [][2]any {
	e.t.Helper()
	var board struct {
		Sessions []struct {
			Cards []map[string]any `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(e.board().body), &board), "expected a JSON board")
	var fields [][2]any
	for _, s := range board.Sessions {
		for _, c := range s.Cards {
			fields = append(fields, [2]any{c["id"], c[name]})
		}
	}
	return fields
}

func TestServer_an_ask_call_s_kind_is_logged_and_shown_on_each_card_as_written(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		kind string
	}{
		{"a tag with spaces around it", " spike "},
		{"a tag of 40 bytes", strings.Repeat("x", 40)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			posted := e.postCall(okCall(okAsk("Which port?"), okAsk("Which host?")).with(func(x *call) { x.Kind = c.kind }))

			e.requireJSON(`{"ids":["c1","c2"],"url":"`+docketURL+`"}`, posted, 200)
			data := decodeMap(t, string(e.logged()[0].Data))
			require.Equal(t, [2]any{"kind", c.kind}, [2]any{data["format"], data["kind"]}, "expected the format and kind of the asks.posted line")
			require.Equal(t, [][2]any{{"c1", c.kind}, {"c2", c.kind}}, e.cardFields("kind"), "expected each card of the call with its kind")
		})
	}
}

// kindLine is an asks.posted line of one card; fields are the members of its
// data that say its format and kind.
func kindLine(seq, card, fields string) string {
	return askLine(seq, card, fields, "")
}

// askLine is kindLine with extra members on its ask.
func askLine(seq, card, fields, extra string) string {
	return `{"seq":` + seq + `,"at":"2026-12-17T10:00:00Z","session":"s1","action":"asks.posted","data":{` + fields + `,"project":"/work/shop","source":"story-1","briefing":"b","asks":[` +
		`{"id":"` + card + `","question":"q","options":["8080","9090"],"recommendation":"r","why":"w","details":[]` + extra + `}]}}` + "\n"
}

// refusedStart is the error of a server started on a log of the lines.
func refusedStart(t *testing.T, lines string) error {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	writeFile(t, path, lines)
	l, err := log.Open(path, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	_, err = server.New(l, &testClock{}, docketURL, filepath.Join(dir, "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))
	return err
}
