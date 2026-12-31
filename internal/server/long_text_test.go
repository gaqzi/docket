// Long texts: the trees served for their markdown, a lexer that hangs and a
// very long briefing.

package server_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

func TestServer_serves_the_tree_of_each_longer_text_and_ignores_one_the_session_sends(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	raw := `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"one\ntwo","briefingDoc":[{"kind":"code","text":"forged"}],` +
		`"asks":[{"question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"# Plan","whyDoc":[{"kind":"code","text":"forged"}],` +
		`"details":[{"title":"Today","body":"a\nb","bodyDoc":[{"kind":"code","text":"forged"}]}]}]}`

	posted := e.do("POST", "/api/asks", "", raw)

	e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, posted, 200)
	e.requireJSON(boardWith(1, map[string]any{
		"sessions": jsontext.Value(`[{"session":"s1","project":"/work/shop","cards":[` +
			`{"id":"c1","source":"story-1","briefing":"one\ntwo","briefingDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"},{"kind":"break"},{"kind":"text","text":"two"}]}],` +
			`"kind":"story","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080",` +
			`"why":"# Plan","whyDoc":[{"kind":"heading","level":1,"inlines":[{"kind":"text","text":"Plan"}]}],"details":[` +
			`{"title":"Today","body":"a\nb","bodyDoc":[{"kind":"paragraph","inlines":[{"kind":"text","text":"a"},{"kind":"break"},{"kind":"text","text":"b"}]}]}],` +
			`"status":"open","answer":""}]}]`),
	}),
		e.board(), 200)
}

// Rendering is bounded and happens before the log line is appended: a text
// that cannot be rendered promptly must never reach the log, and replay
// renders through the same bounded path.

const promptly = 10 * time.Second

// startPromptly starts a server over the log at path, or fails the test when
// New has not returned within limit, or when the server has not closed within
// limit at the end. It never waits for a stuck server, so a hang fails the test
// instead of hanging it.
func startPromptly(t *testing.T, path string, limit time.Duration) *env {
	t.Helper()
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "expected the log to open")
	fl := &failingLog{Log: l}
	reports := filepath.Join(filepath.Dir(path), "reports")
	srv := newServerClosedByTest(t)
	type started struct {
		h   *server.Server
		err error
	}
	done := make(chan started, 1)
	var group sync.WaitGroup
	group.Go(func() {
		h, err := server.New(fl, &testClock{}, docketURL, reports, pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}))
		done <- started{h, err}
	})
	select {
	case s := <-done:
		group.Wait()
		require.NoError(t, s.err, "expected the server to start")
		srv.Config.Handler = s.h
		t.Cleanup(s.h.Close)
	case <-time.After(limit):
		require.FailNow(t, fmt.Sprintf("expected the server to start within %v on the log, but it was still replaying it", limit))
	}
	startServer(srv)
	t.Cleanup(func() { closePromptly(t, srv, limit) })
	return &env{t: t, path: path, reports: reports, log: fl, srv: srv}
}

// closePromptly closes the server, or fails the test when it has not closed
// within limit. It never waits for a stuck server.
func closePromptly(t *testing.T, srv *httptest.Server, limit time.Duration) {
	t.Helper()
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		srv.Close()
		close(done)
	})
	select {
	case <-done:
		group.Wait()
	case <-time.After(limit):
		require.FailNow(t, fmt.Sprintf("expected the server to close within %v, but it was not closed", limit))
	}
}

// restartPromptly stops the server and starts one on the same log.
func (e *env) restartPromptly(limit time.Duration) *env {
	e.t.Helper()
	closePromptly(e.t, e.srv, limit)
	return startPromptly(e.t, e.path, limit)
}

type docCard struct {
	BriefingDoc any `json:"briefingDoc"`
	WhyDoc      []struct {
		Kind   string `json:"kind"`
		Tokens []struct {
			Text string `json:"text"`
		} `json:"tokens"`
	} `json:"whyDoc"`
}

func (e *env) cards(got reply) []docCard {
	e.t.Helper()
	require.Equal(e.t, 200, got.status, "expected GET /api/snapshot to answer 200, body "+shorten(got.body))
	var b struct {
		Sessions []struct {
			Cards []docCard `json:"cards"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board")
	var all []docCard
	for _, s := range b.Sessions {
		all = append(all, s.Cards...)
	}
	return all
}

func shorten(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// A lexer that panics is covered by TestLex in the highlight package, not here.
func TestServer_a_code_fence_whose_lexer_hangs_or_panics_is_answered_shown_and_survives_a_restart(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		code  string
		fence string
	}{
		{"jsonata loops", "$ ~> |Account.Order|{\"x\": 1}|", "jsonata"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := startPromptly(t, filepath.Join(t.TempDir(), "log.jsonl"), promptly)
			why := "```" + c.fence + "\n" + c.code + "\n```"

			posted := e.within(promptly, "the post", func() (reply, error) {
				return e.tryPostCall(okCall(okAsk("Q?").with(func(a *ask) { a.Why = why })))
			})

			e.requireJSON(`{"ids":["c1"],"url":"`+docketURL+`"}`, posted, 200)
			require.Equal(t, c.code, joinedCode(e.cards(e.within(promptly, "the board", e.tryBoard))), "expected the card's code tokens to join to the code")
			again := e.restartPromptly(promptly)
			require.Equal(t, c.code, joinedCode(again.cards(again.within(promptly, "the board", again.tryBoard))), "expected the card's code tokens to join to the code after a restart")
		})
	}
}

func joinedCode(cards []docCard) string {
	var joined strings.Builder
	for _, tok := range cards[0].WhyDoc[0].Tokens {
		joined.WriteString(tok.Text)
	}
	return joined.String()
}

func TestServer_starts_on_a_log_holding_a_300000_byte_briefing_and_shows_it_as_plain_text(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	huge := strings.Repeat("[a](http://example.com/x) ", 12000)
	data := mustJSONString(map[string]any{"project": "/work/shop", "source": "story-1", "briefing": huge, "asks": []any{map[string]any{
		"id": "c1", "question": "Q?", "options": []string{"8080", "9090"}, "recommendation": "Use 8080", "why": "w", "details": []any{}}}})
	writeFile(t, path, fmt.Sprintf(`{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"asks.posted","data":%s}`+"\n", data))

	e := startPromptly(t, path, 5*time.Second)

	cards := e.cards(e.within(5*time.Second, "the board", e.tryBoard))
	doc := mustJSONString(cards[0].BriefingDoc)
	count := len(cards)
	require.Equal(t, 1, count, "expected the card on the board")
	require.True(t, strings.HasPrefix(doc, `[{"inlines":[{"kind":"text"`), "expected the briefing to be a paragraph of text, got "+shorten(doc))
	linkless := !strings.Contains(doc, `"kind":"link"`)
	require.True(t, linkless, "expected the briefing to hold no link, as it is over the render bound; got links in a tree of %d bytes", len(doc))
}
