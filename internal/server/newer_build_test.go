// How an open page learns of a newer build: the id of the page files in the
// shell and on each board reply, the files it is made from, and page files a
// reload fetches anew. Also the same id on each reply with a page file, by which
// the service worker tells that what it downloaded is all of one build. That
// other content gives another id is in
// internal/server/internal/pageshell/pageshell_test.go; a restart with another
// stylesheet, and the offer to reload, are in e2e/page/newer-version.spec.ts.

package server_test

import (
	"net/http"
	"regexp"
	"testing"

	"docket/internal/server/internal/pageshell"

	"github.com/stretchr/testify/require"
)

// pageBuildFlag is the id of the page files that the shell hands to the Elm app.
var pageBuildFlag = regexp.MustCompile(`flags: \{[^}]*\bpageBuild: "([^"\\]+)"`)

func pageBuildIn(t *testing.T, shell string) string {
	t.Helper()
	m := pageBuildFlag.FindStringSubmatch(shell)
	require.NotNil(t, m, "expected the shell to carry a page build id string in its flags")
	return m[1]
}

type polled struct {
	status    int
	pageBuild string
}

// poll is GET /api/snapshot with match, when not empty, as If-None-Match.
func (e *env) poll(match string) (polled, string) {
	e.t.Helper()
	req, err := http.NewRequest("GET", e.srv.URL+"/api/snapshot", nil)
	require.NoError(e.t, err, "expected a request for the board")
	if match != "" {
		req.Header.Set("If-None-Match", match)
	}
	res, err := e.srv.Client().Do(req)
	require.NoError(e.t, err, "expected a reply to GET /api/snapshot")
	defer func() { _ = res.Body.Close() }()
	return polled{status: res.StatusCode, pageBuild: res.Header.Get("Docket-Page-Build")}, res.Header.Get("ETag")
}

func TestServer_a_200_and_a_304_board_reply_carry_the_page_build_id_of_the_shell(t *testing.T) {
	t.Parallel()
	e := withPortAsked(t)
	id := pageBuildIn(t, e.do("GET", "/", "", "").body)

	whole, tag := e.poll("")
	unchanged, _ := e.poll(tag)

	require.Equal(t, []polled{{200, id}, {304, id}}, []polled{whole, unchanged}, "expected the shell's page build id in Docket-Page-Build of both replies")
}

func TestServer_the_page_build_id_of_the_shell_is_made_from_the_served_page_files(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	app, _ := e.get("/app.js")
	style, _ := e.get("/style.css")

	got := pageBuildIn(t, e.do("GET", "/", "", "").body)

	want := pageshell.BuildID(pageshell.Template, pageshell.BoardHead, []byte(app.body), []byte(style.body))
	require.Equal(t, want, got, "expected the id of the shell template, the board head, app.js and style.css")
}

func TestServer_a_reload_revalidates_the_page_files(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	tests := []struct {
		name, path string
	}{
		{"the app", "/app.js"},
		{"the stylesheet", "/style.css"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, header := e.get(tt.path)

			require.Equal(t, []any{200, "no-cache"}, []any{got.status, header.Get("Cache-Control")}, "expected status and Cache-Control of "+tt.path)
		})
	}
}

func TestServer_a_reply_with_a_page_file_carries_the_page_build_id_of_the_shell(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	id := pageBuildIn(t, e.do("GET", "/", "", "").body)
	tests := []struct {
		name, path string
	}{
		{"the board page", "/"},
		{"the work page", "/work"},
		{"the backlog page", "/backlog"},
		{"the app", "/app.js"},
		{"the stylesheet", "/style.css"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, header := e.get(tt.path)

			require.Equal(t, []any{200, id}, []any{got.status, header.Get("Docket-Page-Build")}, "expected status and Docket-Page-Build of "+tt.path)
		})
	}
}
