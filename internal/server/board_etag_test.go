// Black-box budget: a poll that finds nothing new (304) is the happy path of
// the board's conditional GET and a poll after an answer (200, new tag) is the
// unhappy one. The unconditional request, the If-None-Match forms and the
// shape of the tag are one rule each.

package server_test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

type boardReply struct {
	status       int
	body         string
	etag         string
	cacheControl string
	contentType  string
}

func (e *env) boardIfNoneMatch(match string) boardReply {
	e.t.Helper()
	req, err := http.NewRequest("GET", e.srv.URL+"/api/board", nil)
	if err != nil {
		e.t.Fatal(err)
	}
	if match != "" {
		req.Header.Set("If-None-Match", match)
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
	return boardReply{status: res.StatusCode, body: string(b), etag: res.Header.Get("ETag"), cacheControl: res.Header.Get("Cache-Control"), contentType: res.Header.Get("Content-Type")}
}

func withPortAsked(t *testing.T) *env {
	t.Helper()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	return e
}

func requireContains(t *testing.T, body, want, msg string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Fatalf("expected %s: %q not in %q", msg, want, body)
	}
}

func TestServer_a_poll_with_the_current_tag_gets_304_with_no_body_and_the_tag(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	first := e.boardIfNoneMatch("")

	got := e.boardIfNoneMatch(first.etag)

	requireEqual(t, boardReply{status: 304, body: "", etag: first.etag, cacheControl: "no-store", contentType: ""}, got, "a 304 with an empty body repeating the ETag")
}

func TestServer_a_poll_after_an_answer_gets_the_new_board_and_a_different_tag(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	first := e.boardIfNoneMatch("")
	e.answer("c1", "8080")

	got := e.boardIfNoneMatch(first.etag)

	requireEqual(t, 200, got.status, "200 for a board that changed")
	requireContains(t, got.body, `"answer":"8080"`, "c1 answered 8080 in the new board")
	if got.etag == "" || got.etag == first.etag {
		t.Fatalf("expected a new ETag, got %q after %q", got.etag, first.etag)
	}
}

func TestServer_a_request_without_a_tag_gets_the_whole_board_with_a_tag_and_no_store(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)

	got := e.boardIfNoneMatch("")

	requireEqual(t, 200, got.status, "200 for a request with no If-None-Match")
	requireContains(t, got.body, "Which port?", "c1 in the board")
	requireEqual(t, "no-store", got.cacheControl, "Cache-Control no-store")
	requireEqual(t, "application/json", got.contentType, "Content-Type application/json")
	if got.etag == "" {
		t.Fatal("expected an ETag to be set")
	}
}

func TestServer_the_board_tag_is_a_strong_quoted_hash_of_the_body_and_equal_for_the_same_board(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)

	first := e.boardIfNoneMatch("")
	second := e.boardIfNoneMatch("")

	requireEqual(t, fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(first.body)))[:17]+`"`, first.etag, "the first 16 hex digits of the body's SHA-256, quoted")
	requireEqual(t, first.etag, second.etag, "the same tag for the same board")
	if !regexp.MustCompile(`^"[0-9a-f]{16}"$`).MatchString(first.etag) {
		t.Fatalf("expected a strong quoted tag of 16 hex digits, got %q", first.etag)
	}
}

func TestServer_a_poll_matches_on_star_or_on_any_tag_of_a_list_and_not_on_another_tag(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	tag := e.boardIfNoneMatch("").etag

	tests := []struct {
		name  string
		match string
		want  int
	}{
		{"star", "*", 304},
		{"the tag among others in a list", `"0000000000000000", ` + tag + `, "ffffffffffffffff"`, 304},
		{"another tag only", `"0000000000000000"`, 200},
		{"a list without the tag", `"0000000000000000", "ffffffffffffffff"`, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := e.boardIfNoneMatch(tt.match)

			requireEqual(t, tt.want, got.status, "the status for If-None-Match "+tt.match)
		})
	}
}
