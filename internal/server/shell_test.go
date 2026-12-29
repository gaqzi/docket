// The page's shell and the page id the server mints for it.

package server_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServer_the_shell_passes_the_report_query_value_to_the_page(t *testing.T) {
	e := fresh(t)

	withReport := e.do("GET", "/?report=r1", "", "")
	without := e.do("GET", "/", "", "")

	require.Contains(t, withReport.body, `"r1"`, "expected the shell to carry the report id")
	require.NotContains(t, without.body, "r1", "expected the shell to carry no report id without the query")
}

// pageFlag is the page ID the shell hands to the Elm app.
var pageFlag = regexp.MustCompile(`flags: \{page: "([0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12})", report: `)

func (e *env) shellPage() string {
	e.t.Helper()
	m := pageFlag.FindStringSubmatch(e.do("GET", "/", "", "").body)
	require.NotNil(e.t, m, "expected the shell to carry a UUIDv4 page id in its flags")
	return m[1]
}

func TestServer_the_shell_carries_a_page_id_minted_by_the_server_and_no_randomUUID_call(t *testing.T) {
	e := fresh(t)

	body := e.do("GET", "/", "", "").body

	require.Equal(t, []bool{true, false}, []bool{pageFlag.MatchString(body), strings.Contains(body, "randomUUID")}, "expected a server-minted page id and no randomUUID")
}

func TestServer_the_shell_mints_a_different_page_id_for_every_load(t *testing.T) {
	e := fresh(t)

	first, second := e.shellPage(), e.shellPage()

	require.NotEqual(t, first, second, "expected two loads to get different page ids")
}

func TestServer_the_shell_is_not_cacheable(t *testing.T) {
	e := fresh(t)

	res, err := e.srv.Client().Get(e.srv.URL + "/")
	require.NoError(t, err, "expected the shell to be answered")
	defer func() { _ = res.Body.Close() }()

	require.Equal(t, "no-store", res.Header.Get("Cache-Control"), "expected the shell's Cache-Control")
}

func TestServer_logs_a_write_from_the_page_under_the_page_id_the_shell_minted(t *testing.T) {
	e := fresh(t)
	e.post("s1", "story-1", "Which port?")
	page := e.shellPage()

	e.do("POST", "/api/threads/c1/park", page, "")

	logs := e.logged()
	require.Equal(t, page, logs[len(logs)-1].Session, "expected the session of the page's write")
}
