// Black-box budget: a poll that finds nothing new (304) is the happy path of
// the board's conditional GET and a poll after an answer (200, new tag) is the
// unhappy one. The unconditional request, the If-None-Match forms and the
// shape of the tag are one rule each. The tags of ?since= polls, and the tag
// of a server on a cut log, are in board_since_test.go.

package server_test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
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
	return e.getBoard("", match)
}

// getBoard is GET /api/snapshot with the query, "" or "?...", and match, when not
// empty, as If-None-Match.
func (e *env) getBoard(query, match string) boardReply {
	e.t.Helper()
	req, err := http.NewRequest("GET", e.srv.URL+"/api/snapshot"+query, nil)
	require.NoError(e.t, err, "expected the board request to be made")
	if match != "" {
		req.Header.Set("If-None-Match", match)
	}
	res, err := e.srv.Client().Do(req)
	require.NoError(e.t, err, "expected GET /api/snapshot%s to be answered", query)
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(e.t, err, "expected the board's body to be read")
	return boardReply{status: res.StatusCode, body: string(b), etag: res.Header.Get("ETag"), cacheControl: res.Header.Get("Cache-Control"), contentType: res.Header.Get("Content-Type")}
}

func withPortAsked(t *testing.T) *env {
	t.Helper()
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	return e
}

func TestServer_a_poll_with_the_current_tag_gets_304_with_no_body_and_the_tag(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	first := e.boardIfNoneMatch("")

	got := e.boardIfNoneMatch(first.etag)

	require.Equal(t, boardReply{status: 304, body: "", etag: first.etag, cacheControl: "no-store", contentType: ""}, got, "expected a 304 with an empty body repeating the ETag")
}

func TestServer_a_poll_after_an_answer_gets_the_new_board_and_a_different_tag(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	first := e.boardIfNoneMatch("")
	e.answer("c1", "8080")

	got := e.boardIfNoneMatch(first.etag)

	require.Equal(t, 200, got.status, "expected 200 for a board that changed")
	require.Contains(t, got.body, `"answer":"8080"`, "expected c1 answered 8080 in the new board")
	require.NotEmpty(t, got.etag, "expected a new ETag, got none after %q", first.etag)
	require.NotEqual(t, first.etag, got.etag, "expected a new ETag")
}

func TestServer_a_request_without_a_tag_gets_the_whole_board_with_a_tag_and_no_store(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)

	got := e.boardIfNoneMatch("")

	require.Equal(t, 200, got.status, "expected 200 for a request with no If-None-Match")
	require.Contains(t, got.body, "Which port?", "expected c1 in the board")
	require.Equal(t, "no-store", got.cacheControl, "expected Cache-Control no-store")
	require.Equal(t, "application/json", got.contentType, "expected Content-Type application/json")
	require.NotEmpty(t, got.etag, "expected an ETag to be set")
}

func TestServer_the_board_tag_is_16_quoted_hex_digits_ending_in_the_hash_of_the_empty_changes_reply(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)

	load := e.boardIfNoneMatch("")
	empty := e.getBoard("?since=1", "")

	require.Regexp(t, `^"[0-9a-f]{16}"$`, load.etag, "expected a strong quoted tag of 16 hex digits")
	sum := sha256.Sum256([]byte(empty.body))
	loadTag, emptyTag := load.etag, empty.etag
	require.Equal(t, fmt.Sprintf(`%x"`, sum[:4]), load.etag[9:], "expected the last 8 digits to be the hash of the reply with no cards, "+empty.body)
	require.Equal(t, loadTag, emptyTag, "expected one tag for the load and the empty changes reply at its seq")
}

func TestServer_the_board_tag_at_seq_0_begins_with_eight_zeros(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.boardIfNoneMatch("")

	require.Contains(t, got.etag, `"00000000`, "expected a tag naming no log line")
}

func TestServer_the_board_tag_is_the_same_after_a_restart_on_the_same_log(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	first := e.boardIfNoneMatch("")

	second := e.restart().boardIfNoneMatch("")
	firstTag, secondTag := first.etag, second.etag

	require.Equal(t, firstTag, secondTag, "expected the same tag for the same log")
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

			require.Equal(t, tt.want, got.status, "expected the status for If-None-Match "+tt.match)
		})
	}
}

func TestServer_answers_500_with_the_error_for_a_board_it_cannot_encode(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	// The time of the run is in the year 10000 in UTC, which JSON cannot write.
	writeFile(t, path, `{"seq":1,"at":"9999-12-31T23:00:00-02:00","session":"scheduler","action":"scheduler.started","data":{"epic":"dk-1","project":"/work/shop","token":"dk-1","window":"window:w1"}}`+"\n")
	e := start(t, path)

	got := e.do("GET", "/api/snapshot", "", "")

	require.Equal(t, 500, got.status, "expected the board refused, got %s", got.body)
	require.Contains(t, decodeMap(t, got.body)["error"], "cannot encode the tag of the board", "expected the error told as {\"error\": …}")
}
