// Black-box budget: a page's first load of a full board is the happy path of
// the board's changes boundary (GET /api/board and ?since=), and a page whose
// seq and tag come from a log the server no longer holds is the unhappy one.
// What each since value answers, which cards each action marks as changed, the
// tag of a changes reply and the units and prefixes are one rule each. The
// shape of the tag is in board_etag_test.go.

package server_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type sinceCard struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type sinceSession struct {
	Session string      `json:"session"`
	Cards   []sinceCard `json:"cards"`
}

// sinceBoard is the part of a board reply that says which cards it carries;
// Whole is nil when the reply has no "whole".
type sinceBoard struct {
	Whole    any            `json:"whole"`
	Seq      int            `json:"seq"`
	Sessions []sinceSession `json:"sessions"`
}

func (e *env) shape(got boardReply) sinceBoard {
	e.t.Helper()
	require.Equal(e.t, 200, got.status, "expected status 200 with a board, got %q", got.body)
	var b sinceBoard
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board, got %q", got.body)
	return b
}

func session(id string, cards ...sinceCard) sinceSession {
	return sinceSession{Session: id, Cards: append([]sinceCard{}, cards...)}
}

// buildFullBoard posts board F: 14 sessions of 26 cards each, of which every
// session sends 13 and withdraws 12, and sessions f12 and f13 withdraw their
// last too. The last card of sessions f0 to f11 stays open.
func buildFullBoard(e *env) {
	e.t.Helper()
	ok := func(what string, got reply) {
		e.t.Helper()
		require.Equal(e.t, 200, got.status, "expected %s to succeed, got %s", what, got.body)
	}
	for s := range 14 {
		var asks []ask
		for i := range 26 {
			asks = append(asks, okAsk(fmt.Sprintf("Which port for service %d-%d?", s, i)))
		}
		session := fmt.Sprintf("f%d", s)
		ok("posting for "+session, e.postCall(okCall(asks...).with(func(c *call) { c.Session = session })))
		first := s*26 + 1
		for n := first; n < first+13; n++ {
			ok("answering", e.answer(fmt.Sprintf("c%d", n), "8080"))
		}
		ok("sending for "+session, e.send(session))
		last := first + 25
		if s >= 12 {
			last++
		}
		var withdrawn []string
		for n := first + 13; n < last; n++ {
			withdrawn = append(withdrawn, fmt.Sprintf(`"c%d"`, n))
		}
		ok("withdrawing for "+session, e.withdraw(session, "["+strings.Join(withdrawn, ",")+"]"))
	}
}

func TestServer_the_first_load_of_a_full_board_holds_only_the_shown_cards(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	buildFullBoard(e)

	got := e.shape(e.getBoard("", ""))

	open := func(id string) sinceCard { return sinceCard{ID: id, Status: "open"} }
	want := sinceBoard{Whole: true, Seq: 224, Sessions: []sinceSession{
		session("f0", open("c26")), session("f1", open("c52")), session("f2", open("c78")),
		session("f3", open("c104")), session("f4", open("c130")), session("f5", open("c156")),
		session("f6", open("c182")), session("f7", open("c208")), session("f8", open("c234")),
		session("f9", open("c260")), session("f10", open("c286")), session("f11", open("c312")),
		session("f12"), session("f13"),
	}}
	require.Equal(t, want, got, "expected the 12 shown cards of board F, none sent or withdrawn, marked whole")
}

// cutLog stops the server and starts one on the first keep lines of its log.
func (e *env) cutLog(keep int) *env {
	e.t.Helper()
	e.srv.Close()
	raw, err := os.ReadFile(e.path)
	require.NoError(e.t, err, "expected the log to be readable")
	lines := strings.SplitAfter(string(raw), "\n")
	require.NoError(e.t, os.WriteFile(e.path, []byte(strings.Join(lines[:keep], "")), 0o600), "expected the log to be cut")
	return start(e.t, e.path)
}

// answeredPage is a server at seq 2, c1 posted and answered, and the tag of the
// board a page loaded from it.
func answeredPage(t *testing.T) (*env, string) {
	t.Helper()
	e := withPortAsked(t)
	e.answer("c1", "8080")
	return e, e.getBoard("", "").etag
}

func TestServer_a_page_ahead_of_a_cut_log_gets_the_whole_board(t *testing.T) {
	t.Parallel()
	open := func(id string) sinceCard { return sinceCard{ID: id, Status: "open"} }
	host := func(e *env) { e.post("s1", "story-1", "Which host?") }
	tests := []struct {
		name  string
		keep  int
		after func(e *env)
		want  sinceBoard
	}{
		{"cut one line before, nothing posted since", 1, func(*env) {},
			sinceBoard{Whole: true, Seq: 1, Sessions: []sinceSession{session("s1", open("c1"))}}},
		{"cut one line before, then an ask brings the server to the page's seq", 1, host,
			sinceBoard{Whole: true, Seq: 2, Sessions: []sinceSession{session("s1", open("c1"), open("c2"))}}},
		{"cut one line before, then two asks bring the server past the page's seq", 1,
			func(e *env) { host(e); e.post("s1", "story-1", "Which disk?") },
			sinceBoard{Whole: true, Seq: 3, Sessions: []sinceSession{session("s1", open("c1"), open("c2"), open("c3"))}}},
		{"cut to nothing, then an ask", 0, host,
			sinceBoard{Whole: true, Seq: 1, Sessions: []sinceSession{session("s1", open("c1"))}}},
		{"cut to nothing, then three asks", 0,
			func(e *env) {
				host(e)
				e.post("s1", "story-1", "Which disk?")
				e.post("s1", "story-1", "Which name?")
			},
			sinceBoard{Whole: true, Seq: 3, Sessions: []sinceSession{session("s1", open("c1"), open("c2"), open("c3"))}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, tag := answeredPage(t)
			e = e.cutLog(tt.keep)
			tt.after(e)

			got := e.shape(e.getBoard("?since=2", tag))

			require.Equal(t, tt.want, got, "expected the whole board for a page at seq 2 of the log before the cut")
		})
	}
}

func TestServer_a_page_of_a_server_restarted_on_the_same_log_with_nothing_new_gets_304(t *testing.T) {
	t.Parallel()
	e, tag := answeredPage(t)
	e = e.restart()

	got := e.getBoard("?since=2", tag)

	require.Equal(t, boardReply{status: 304, body: "", etag: tag, cacheControl: "no-store", contentType: ""}, got, "expected a 304 repeating the tag from before the restart")
}

func TestServer_a_page_of_a_server_restarted_on_the_same_log_gets_the_changes(t *testing.T) {
	t.Parallel()
	e, tag := answeredPage(t)
	e = e.restart()
	e.post("s1", "story-1", "Which host?")

	got := e.shape(e.getBoard("?since=2", tag))

	want := sinceBoard{Seq: 3, Sessions: []sinceSession{session("s1", sinceCard{"c2", "open"})}}
	require.Equal(t, want, got, "expected only the card posted after the restart, not marked whole")
}

func TestServer_a_changes_reply_after_an_answer_carries_that_card_alone(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	e.post("s1", "story-1", "Which host?")
	e.post("s2", "story-1", "Which disk?")
	e.answer("c1", "8080")

	got := e.getBoard("?since=3", "")

	e.requireJSON(`{"seq":4,"sessions":[{"session":"s1","project":"/work/shop","cards":[`+
		shopCard("c1", "Which port?", "answered", "8080")+`]}],"home":"","units":[],"running":[],"scheduler":{"on":false,"runs":[]},"reports":[],"prefixes":[],"feed":[],"undo":"c1"}`,
		reply{status: got.status, body: got.body}, 200)
}

func TestServer_a_changes_reply_carries_the_cards_changed_after_the_seq_with_their_status(t *testing.T) {
	t.Parallel()
	answerC1 := func(e *env) { e.answer("c1", "8080") }
	sendC1 := func(e *env) { answerC1(e); e.send("s1") }
	tests := []struct {
		name   string
		before func(e *env)
		act    func(e *env)
		want   []sinceSession
	}{
		{"a card set aside", func(*env) {}, func(e *env) { e.later("c2") },
			[]sinceSession{session("s1", sinceCard{"c2", "later"})}},
		{"a pick taken back", answerC1, func(e *env) { e.undo() },
			[]sinceSession{session("s1", sinceCard{"c1", "open"})}},
		{"a card newly sent", answerC1, func(e *env) { e.send("s1") },
			[]sinceSession{session("s1", sinceCard{"c1", "sent"})}},
		{"a card newly withdrawn", func(*env) {}, func(e *env) { e.withdraw("s1", `["c2"]`) },
			[]sinceSession{session("s1", sinceCard{"c2", "withdrawn"})}},
		{"an ask in a session on the board", func(*env) {}, func(e *env) { e.post("s1", "story-1", "Which name?") },
			[]sinceSession{session("s1", sinceCard{"c4", "open"})}},
		{"an ask in a new session", func(*env) {}, func(e *env) { e.post("s3", "story-1", "Which name?") },
			[]sinceSession{session("s3", sinceCard{"c4", "open"})}},
		{"cards of two sessions, in the board's order", func(*env) {}, func(e *env) { e.answer("c3", "8080"); answerC1(e) },
			[]sinceSession{session("s1", sinceCard{"c1", "answered"}), session("s2", sinceCard{"c3", "answered"})}},
		{"a batch claimed, which changes no card", sendC1, func(e *env) { e.claim("s1") },
			[]sinceSession{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)
			e.post("s1", "story-1", "Which port?")
			e.post("s1", "story-1", "Which host?")
			e.post("s2", "story-1", "Which disk?")
			tt.before(e)
			since := len(e.logged())
			tt.act(e)

			got := e.shape(e.getBoard(fmt.Sprintf("?since=%d", since), ""))

			want := sinceBoard{Seq: len(e.logged()), Sessions: tt.want}
			require.Equal(t, want, got, "expected the cards changed since the seq, not marked whole")
		})
	}
}

func TestServer_a_restarted_server_still_knows_which_cards_changed_after_a_seq(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	e.post("s1", "story-1", "Which host?")
	e.answer("c1", "8080")
	e = e.restart()

	got := e.shape(e.getBoard("?since=2", ""))

	want := sinceBoard{Seq: 3, Sessions: []sinceSession{session("s1", sinceCard{"c1", "answered"})}}
	require.Equal(t, want, got, "expected c1 alone, answered before the restart and after seq 2")
}

// sentPage is a server at seq 4 with c1 sent and c2 open.
func sentPage(t *testing.T) *env {
	t.Helper()
	e := withPortAsked(t)
	e.post("s1", "story-1", "Which host?")
	e.answer("c1", "8080")
	e.send("s1")
	return e
}

func TestServer_a_since_up_to_the_servers_seq_gets_changes_and_one_above_it_the_whole_board(t *testing.T) {
	t.Parallel()
	whole := sinceBoard{Whole: true, Seq: 4, Sessions: []sinceSession{session("s1", sinceCard{"c2", "open"})}}
	tests := []struct {
		name  string
		query string
		want  sinceBoard
	}{
		{"no since", "", whole},
		{"zero", "?since=0", sinceBoard{Seq: 4, Sessions: []sinceSession{session("s1", sinceCard{"c1", "sent"}, sinceCard{"c2", "open"})}}},
		{"one below the server's seq", "?since=3", sinceBoard{Seq: 4, Sessions: []sinceSession{session("s1", sinceCard{"c1", "sent"})}}},
		{"the server's seq, with no tag", "?since=4", sinceBoard{Seq: 4, Sessions: []sinceSession{}}},
		{"one above the server's seq", "?since=5", whole},
		{"five above the server's seq", "?since=9", whole},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := sentPage(t)

			got := e.shape(e.getBoard(tt.query, ""))

			require.Equal(t, tt.want, got, "expected the board for GET /api/board"+tt.query)
		})
	}
}

func TestServer_a_since_that_is_not_a_non_negative_integer_gets_400(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query string
	}{
		{"a word", "?since=abc"},
		{"a negative number", "?since=-1"},
		{"empty", "?since="},
		{"a fraction", "?since=1.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := withPortAsked(t)

			got := e.getBoard(tt.query, "")

			e.requireRefused(reply{status: got.status, body: got.body}, 400, "")
		})
	}
}

func TestServer_the_first_changes_poll_after_a_load_with_nothing_new_gets_304(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	load := e.getBoard("", "")

	got := e.getBoard("?since=1", load.etag)

	require.Equal(t, boardReply{status: 304, body: "", etag: load.etag, cacheControl: "no-store", contentType: ""}, got, "expected a 304 repeating the load's tag")
}

func TestServer_a_changes_poll_with_the_tag_of_the_last_changes_reply_gets_304(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	load := e.getBoard("", "")
	e.answer("c1", "8080")
	changes := e.getBoard("?since=1", load.etag)

	got := e.getBoard("?since=2", changes.etag)

	require.Equal(t, boardReply{status: 304, body: "", etag: changes.etag, cacheControl: "no-store", contentType: ""}, got, "expected a 304 repeating the changes reply's tag")
}

func TestServer_a_changes_poll_with_the_tag_of_an_earlier_seq_gets_the_changes_under_a_new_tag(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	load := e.getBoard("", "")
	e.answer("c1", "8080")
	e.post("s1", "story-1", "Which host?")

	got := e.getBoard("?since=1", load.etag)

	want := sinceBoard{Seq: 3, Sessions: []sinceSession{session("s1", sinceCard{"c1", "answered"}, sinceCard{"c2", "open"})}}
	require.Equal(t, want, e.shape(got), "expected both changes, not marked whole")
	require.NotEqual(t, load.etag, got.etag, "expected a new tag, not the load's")
}

func TestServer_a_changes_poll_matches_on_star_or_on_its_tag_in_a_list_and_a_tag_from_another_log_gets_the_whole_board(t *testing.T) {
	t.Parallel()
	e := sentPage(t)
	tag := e.getBoard("", "").etag

	tests := []struct {
		name  string
		match string
		want  int
	}{
		{"star", "*", 304},
		{"the tag among others in a list", `"0000000000000000", ` + tag + `, "ffffffffffffffff"`, 304},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := e.getBoard("?since=4", tt.match)

			require.Equal(t, tt.want, got.status, "expected the status for If-None-Match "+tt.match)
		})
	}
	t.Run("only a tag from another log", func(t *testing.T) {
		got := e.shape(e.getBoard("?since=4", `"0123456789abcdef"`))

		want := sinceBoard{Whole: true, Seq: 4, Sessions: []sinceSession{session("s1", sinceCard{"c2", "open"})}}
		require.Equal(t, want, got, "expected the whole board")
	})
}

func TestServer_a_prefix_learned_without_a_new_seq_reaches_a_changes_poll(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	b.ask("s1", b.root+"/projects/shop")
	load := b.getBoard("", "")
	b.project("shop", "sh")
	b.awaitPrefixes("sh")

	got := b.getBoard("?since=1", load.etag)

	b.requireJSON(`{"seq":1,"sessions":[],"home":"","units":[],"running":[],"scheduler":{"on":false,"runs":[]},"reports":[],"prefixes":["sh"],"feed":[]}`, reply{status: got.status, body: got.body}, 200)
}

func TestServer_a_changes_reply_carries_the_units_when_no_card_changed(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, cwd+"/.claude/worktrees/dk-9-x/.dispatch/dk-9-x/work-status/dk-9",
		"version: 1\nunit: dk-9\nstanding: working\nproject: /p/docket\ntitle: Style guide\nstep: review round 2\n"+liveRecord)
	b := startBead(t, sessions)
	b.board()

	got := b.getBoard(fmt.Sprintf("?since=%d", len(b.logged())), "")

	type changes struct {
		Whole    any            `json:"whole"`
		Seq      int            `json:"seq"`
		Sessions []sinceSession `json:"sessions"`
		Units    []boardUnit    `json:"units"`
	}
	var body changes
	require.NoError(t, json.Unmarshal([]byte(got.body), &body), "expected a JSON board, got %d %q", got.status, got.body)
	want := changes{Seq: 1, Sessions: []sinceSession{},
		Units: []boardUnit{{Unit: "dk-9", Project: "docket", Title: "Style guide", Standing: "working", Step: "review round 2"}}}
	require.Equal(t, want, body, "expected the one unit and no card, not marked whole")
}
