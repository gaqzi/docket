// A remove that logged no line is known by no projection, so only the server
// can keep its change id once a new log file has started. This is the one case
// that shows it does; what is kept for an id is a rule of internal/change.

package server_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// answer is all a request is answered with but the time it was answered at.
type answer struct {
	status int
	body   string
	header http.Header
}

// answered sends r and returns its answer, without the Date header.
func (e *rexEnv) answered(r request) answer {
	e.t.Helper()
	res, err := e.srv.Client().Do(e.newRequest(r, strings.NewReader(r.body)))
	require.NoError(e.t, err, "expected %s %s to be answered", r.method, r.path)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(e.t, err, "expected the reply of %s to be read", r.path)
	res.Header.Del("Date")
	return answer{status: res.StatusCode, body: string(body), header: res.Header}
}

func TestServer_a_remove_that_logged_no_line_is_answered_the_same_after_a_new_file(t *testing.T) {
	t.Parallel()
	e := startRex(t, dailyRex(""))
	e.asks("s1", "Which port?")
	e.removed(removeChange, "s1")
	e.trigger()
	done := e.answered(removeRequest("p2:1", "s1"))
	require.Equal(t, []string{"2"}, done.header.Values("Docket-Seq"), "setup: expected the remove answered as done by line 2")
	e.startNewFile()
	e.asks("s1", "Which key?")
	lines := e.logged()

	got := e.answered(removeRequest("p2:1", "s1"))

	require.Equal(t, done, got, "expected the first answer again")
	require.Equal(t, lines, e.logged(), "expected nothing logged")
	require.Equal(t, []stack{{Session: "s1", Cards: []string{"c2:open"}}}, e.stacks("/api/snapshot"), "expected s1 still shown with its new card")
}
