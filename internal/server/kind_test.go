// The kind of an ask call: how it is logged and shown, and which asks.posted
// lines the server starts on. The calls refused for their kind are rows of
// TestServer_refuses_a_call_with_its_first_failure_only_and_adds_nothing.

package server_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/server"
)

// cardKinds is the id and kind of each card on the board, in its order; the
// kind is nil on a card that carries none.
func (e *env) cardKinds() [][2]any {
	e.t.Helper()
	var board struct {
		Sessions []struct {
			Cards []map[string]any `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(e.board().body), &board), "expected a JSON board")
	var kinds [][2]any
	for _, s := range board.Sessions {
		for _, c := range s.Cards {
			kinds = append(kinds, [2]any{c["id"], c["kind"]})
		}
	}
	return kinds
}

func TestServer_an_ask_call_s_kind_is_logged_and_shown_on_each_card_as_written(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		kind string
	}{
		{"security", "security"},
		{"bug", "bug"},
		{"review", "review"},
		{"story", "story"},
		{"a tag of the session's own", "dependency"},
		{"a tag with a capital", "Spike"},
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
			require.Equal(t, [][2]any{{"c1", c.kind}, {"c2", c.kind}}, e.cardKinds(), "expected each card of the call with its kind")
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

func TestServer_starts_on_a_log_of_asks_from_before_and_after_kinds(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, postedLine+kindLine("2", "c3", `"format":"kind","kind":"bug"`))

	e := start(t, path)

	require.Equal(t, [][2]any{{"c1", ""}, {"c2", ""}, {"c3", "bug"}}, e.cardKinds(), "expected no kind on the older cards and bug on the new one")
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

func TestServer_New_refuses_an_asks_posted_line_of_an_unknown_format_naming_the_line_and_value(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		format string
	}{
		{"a format of a later docket", `"kind-v9"`},
		{"a null format", `null`},
		{"the format of a page's change", `"change"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines := postedLine + answeredLine("2", `{"card":"c1","answer":"yes"}`) +
				kindLine("3", "c3", `"format":`+c.format+`,"kind":"bug"`)

			err := refusedStart(t, lines)

			requireErrorPrefix(t, err, "cannot read log line 3:")
			require.ErrorContains(t, err, "unknown asks.posted format "+c.format, "expected the error to name the unknown format %s", c.format)
		})
	}
}

func TestServer_New_refuses_an_asks_posted_line_that_lacks_what_its_format_says_naming_the_line(t *testing.T) {
	t.Parallel()
	const follows = `,"follows":"c1"`
	cases := []struct {
		name    string
		fields  string
		extra   string
		missing string
	}{
		{"the kind format with no kind", `"format":"kind"`, "", "no kind"},
		{"the kind-change format with no kind", `"format":"kind-change","change":"k1"`, "", "no kind"},
		{"the kind-change format with no change", `"format":"kind-change","kind":"bug"`, "", "no change"},
		{"the kind-follows format with no kind", `"format":"kind-follows"`, follows, "no kind"},
		{"the kind-change-follows format with no kind", `"format":"kind-change-follows","change":"k1"`, follows, "no kind"},
		{"the kind-change-follows format with no change", `"format":"kind-change-follows","kind":"bug"`, follows, "no change"},
		{"the kind-follows format with no ask that follows", `"format":"kind-follows","kind":"bug"`, "", "no follows"},
		{"the kind-change-follows format with no ask that follows", `"format":"kind-change-follows","kind":"bug","change":"k1"`, "", "no follows"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines := postedLine + kindLine("2", "c3", `"format":"kind","kind":"bug"`) + askLine("3", "c4", c.fields, c.extra)

			err := refusedStart(t, lines)

			requireErrorPrefix(t, err, "cannot read log line 3:")
			require.ErrorContains(t, err, c.missing, "expected the error to say %q", c.missing)
		})
	}
}
